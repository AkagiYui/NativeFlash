package flash

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Request access in the logged-in app's session before unmounting. Never
// traverse a partition, mount anything, or read the names of files on it.
func requestVolume(d Disk) error {
	var list struct {
		AllDisksAndPartitions []struct {
			DeviceIdentifier, MountPoint string
			Partitions                   []struct{ MountPoint string }
		}
	}
	if err := plistRun(&list, diskutil, "list", "-plist", "/dev/"+d.ID); err != nil {
		return err
	}
	if len(list.AllDisksAndPartitions) != 1 || list.AllDisksAndPartitions[0].DeviceIdentifier != d.ID {
		return errors.New("目标设备已变化，请重新选择")
	}
	disk := list.AllDisksAndPartitions[0]
	paths := []string{disk.MountPoint}
	for _, p := range disk.Partitions {
		paths = append(paths, p.MountPoint)
	}
	for _, p := range paths {
		if p == "" || filepath.Dir(p) != "/Volumes" || filepath.Clean(p) != p {
			continue
		}
		fd, err := unix.Open(p, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW_ANY|unix.O_CLOEXEC, 0)
		if errors.Is(err, unix.EPERM) {
			return fmt.Errorf("%w。尚未卸载或写入 %s。", ErrPrivacy, d.ID)
		}
		if err == nil {
			unix.Close(fd)
			break
		}
	}
	return nil
}

// authopen uses an anonymous socket pair to return a descriptor. No
// externally reachable socket, shell command, password or root app helper.
// -w would request truncation. Pass explicit flags with -o instead.
const deviceFlags = unix.O_RDWR | unix.O_EXCL | unix.O_NOFOLLOW_ANY

func authorizedFD(ctx context.Context, path string) (*os.File, error) {
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
	if err != nil {
		return nil, err
	}
	for _, fd := range pair {
		unix.CloseOnExec(fd)
	}
	rx := os.NewFile(uintptr(pair[0]), "receive")
	tx := os.NewFile(uintptr(pair[1]), "send")
	defer rx.Close()
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "/usr/libexec/authopen", "-stdoutpipe", "-o", strconv.Itoa(deviceFlags), path)
	cmd.Stdout = tx
	cmd.Stderr = &stderr
	cmd.Env = []string{"LC_ALL=C", "PATH=/usr/bin:/bin:/usr/sbin:/sbin"}
	// authopen sends one small control message, then exits. Check its
	// status before accepting any descriptor. Close discards pending rights.
	err = cmd.Run()
	tx.Close()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, authError(stderr.String(), err)
	}
	var data [16]byte
	aux := make([]byte, unix.CmsgSpace(4))
	_, n, flags, _, err := unix.Recvmsg(int(rx.Fd()), data[:], aux, 0)
	if err != nil {
		return nil, err
	}
	msgs, err := unix.ParseSocketControlMessage(aux[:n])
	if err != nil || len(msgs) != 1 {
		return nil, errors.New("系统未返回设备句柄")
	}
	fds, err := unix.ParseUnixRights(&msgs[0])
	if err != nil || len(fds) != 1 || flags&unix.MSG_CTRUNC != 0 {
		for _, fd := range fds {
			unix.Close(fd)
		}
		return nil, errors.New("系统返回的设备句柄无效")
	}
	unix.CloseOnExec(fds[0])
	f := os.NewFile(uintptr(fds[0]), path)
	mode, err := unix.FcntlInt(f.Fd(), unix.F_GETFL, 0)
	if err != nil || mode&unix.O_ACCMODE != unix.O_RDWR || mode&unix.O_APPEND != 0 {
		f.Close()
		return nil, errors.New("没有获得设备读写权限，未写入镜像")
	}
	return f, nil
}

func authError(detail string, cause error) error {
	msg := strings.TrimSpace(detail)
	switch {
	case strings.Contains(msg, "-60006"), strings.Contains(msg, "canceled"):
		return errors.New("已取消系统授权，未写入镜像")
	case strings.Contains(msg, "Operation not permitted"), strings.Contains(msg, "Permission denied"):
		return fmt.Errorf("%w。未写入镜像。%s", ErrPrivacy, msg)
	case strings.Contains(msg, "Resource busy"):
		return errors.New("设备被占用，未写入镜像。请关闭使用这张卡的窗口和程序后重新选择。")
	case strings.Contains(msg, "Read-only"):
		return errors.New("设备只读，未写入镜像。请检查读卡器的写保护开关。")
	}
	if msg == "" {
		msg = cause.Error()
	}
	return fmt.Errorf("系统未授权打开设备，未写入镜像。%s", msg)
}

func openTarget(ctx context.Context, d Disk, notify Notify) (*target, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	key := d.Key()
	if _, err := Lookup(key); err != nil {
		return nil, err
	}
	notify(Progress{Phase: "检查可移动卷权限"})
	if err := requestVolume(d); err != nil {
		return nil, err
	}
	if _, err := Lookup(key); err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	notify(Progress{Phase: "卸载卷宗"})
	if err := control("unmountDisk", d.ID); err != nil {
		return nil, err
	}
	if _, err := Lookup(key); err != nil {
		return nil, err
	}
	path := "/dev/r" + d.ID
	before, err := os.Lstat(path)
	if err != nil || before.Mode()&os.ModeCharDevice == 0 {
		return nil, errors.New("无法确认原始设备，已停止")
	}
	notify(Progress{Phase: "等待系统授权"})
	authCtx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	f, err := authorizedFD(authCtx, path)
	if err != nil {
		return nil, err
	}
	after, err := f.Stat()
	if err != nil || after.Mode()&os.ModeCharDevice == 0 || !os.SameFile(before, after) {
		f.Close()
		return nil, errors.New("授权返回的设备不匹配，已停止")
	}
	if _, err := Lookup(key); err != nil {
		f.Close()
		return nil, err
	}
	if ctx.Err() != nil {
		f.Close()
		return nil, ctx.Err()
	}
	return &target{File: f}, nil
}
