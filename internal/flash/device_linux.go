//go:build linux && (amd64 || arm64)

package flash

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

const (
	service   = "org.freedesktop.UDisks2"
	root      = dbus.ObjectPath("/org/freedesktop/UDisks2")
	blk       = service + ".Block"
	fsys      = service + ".Filesystem"
	partition = service + ".Partition"
)

type objects map[dbus.ObjectPath]map[string]map[string]dbus.Variant
type linuxTarget struct {
	Disk
	path   dbus.ObjectPath
	number uint64
	mounts []dbus.ObjectPath
}

var usbName = regexp.MustCompile(`^sd[a-z]+$`)
var sdName = regexp.MustCompile(`^mmcblk[0-9]+$`)

func systemBus() (*dbus.Conn, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("无法连接系统 D-Bus，请检查 UDisks2 服务：%w", err)
	}
	if !conn.SupportsUnixFDs() {
		conn.Close()
		return nil, errors.New("系统总线无法传递设备句柄")
	}
	return conn, nil
}

func inventory(ctx context.Context, conn *dbus.Conn) ([]linuxTarget, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var all objects
	err := conn.Object(service, root).CallWithContext(ctx, "org.freedesktop.DBus.ObjectManager.GetManagedObjects", 0).Store(&all)
	if err != nil {
		return nil, fmt.Errorf("无法读取 UDisks2 设备列表：%w", err)
	}
	var list []linuxTarget
	for path := range all {
		if d, ok := linuxCandidate(all, path, "/sys/class/block"); ok {
			list = append(list, d)
		}
	}
	return list, nil
}

func linuxCandidate(all objects, path dbus.ObjectPath, sys string) (linuxTarget, bool) {
	var empty linuxTarget
	b := all[path][blk]
	device, _ := b["Device"].Value().([]byte)
	node := strings.TrimSuffix(string(device), "\x00")
	id := filepath.Base(node)
	if node != "/dev/"+id || (!usbName.MatchString(id) && !sdName.MatchString(id)) || all[path][partition] != nil ||
		b["ReadOnly"].Value() != false || b["HintSystem"].Value() != false || b["HintIgnore"].Value() != false {
		return empty, false
	}
	drive, _ := b["Drive"].Value().(dbus.ObjectPath)
	props := all[drive][service+".Drive"]
	if props["MediaAvailable"].Value() != true || props["Optical"].Value() != false {
		return empty, false
	}
	field := func(name string) string {
		data, _ := os.ReadFile(filepath.Join(sys, id, name))
		return strings.TrimSpace(string(data))
	}
	if field("ro") != "0" {
		return empty, false
	}
	var bus string
	switch {
	case usbName.MatchString(id) && props["ConnectionBus"].Value() == "usb" && field("removable") == "1":
		bus = "USB"
	case sdName.MatchString(id) && field("device/type") == "SD":
		bus = "SD"
	default:
		return empty, false
	}
	seq, _ := strconv.ParseUint(field("diskseq"), 10, 64)
	block, _ := strconv.ParseInt(field("queue/logical_block_size"), 10, 64)
	size, _ := b["Size"].Value().(uint64)
	num, _ := b["DeviceNumber"].Value().(uint64)
	model, _ := props["Model"].Value().(string)
	if strings.TrimSpace(model) == "" {
		model = bus + " Media"
	}
	d := Disk{id, strings.TrimSpace(model), bus, int64(size), block, seq}
	if seq == 0 || num == 0 || field("dev") != fmt.Sprintf("%d:%d", unix.Major(num), unix.Minor(num)) || d.Fit(block) != nil {
		return empty, false
	}
	target := linuxTarget{Disk: d, path: path, number: num}
	for child, ifaces := range all {
		if child != path && ifaces[partition]["Table"].Value() != path {
			continue
		}
		if ifaces[service+".Swapspace"]["Active"].Value() == true {
			return empty, false
		}
		if fs := ifaces[fsys]; fs != nil {
			dirs, ok := fs["MountPoints"].Value().([][]byte)
			if !ok {
				return empty, false
			}
			if len(dirs) > 0 {
				if len(dirs) != 1 {
					return empty, false
				}
				dir := strings.TrimSuffix(string(dirs[0]), "\x00")
				if !mediaMount(dir) {
					return empty, false
				}
				target.mounts = append(target.mounts, child)
			}
		}
	}
	return target, true
}

func mediaMount(m string) bool {
	if filepath.Clean(m) != m {
		return false
	}
	return strings.HasPrefix(m, "/media/") || strings.HasPrefix(m, "/run/media/") || strings.HasPrefix(m, "/mnt/")
}

func List() ([]Disk, error) {
	conn, err := systemBus()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	targets, err := inventory(context.Background(), conn)
	var result []Disk
	for _, d := range targets {
		result = append(result, d.Disk)
	}
	return result, err
}
func findTarget(ctx context.Context, c *dbus.Conn, d Disk) (linuxTarget, error) {
	list, err := inventory(ctx, c)
	if err != nil {
		return linuxTarget{}, err
	}
	for _, t := range list {
		if t.Disk == d {
			return t, nil
		}
	}
	return linuxTarget{}, errChanged
}

func openTarget(ctx context.Context, d Disk, notify Notify) (*target, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := systemBus()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 4*time.Minute)
	defer cancel()
	t, err := findTarget(ctx, conn, d)
	if err != nil {
		return nil, err
	}
	if len(t.mounts) > 0 {
		notify(Progress{Phase: "卸载目标卷"})
	}
	for _, path := range t.mounts {
		now, e := findTarget(ctx, conn, d)
		if e != nil {
			return nil, e
		}
		found := false
		for _, mounted := range now.mounts {
			if mounted == path {
				found = true
			}
		}
		if !found {
			return nil, errChanged
		}
		// No force flag. A busy filesystem must veto the operation.
		if e = conn.Object(service, path).CallWithContext(ctx, fsys+".Unmount", 0, map[string]dbus.Variant{}).Err; e != nil {
			return nil, fmt.Errorf("无法卸载目标卷，请关闭占用它的程序：%w", e)
		}
	}
	t, err = findTarget(ctx, conn, d)
	if err != nil {
		return nil, err
	}
	if len(t.mounts) != 0 {
		return nil, errors.New("仍有挂载的分区，请先卸载")
	}
	notify(Progress{Phase: "等待系统授权"})
	flags := int32(unix.O_EXCL | unix.O_CLOEXEC | unix.O_DIRECT)
	var fd dbus.UnixFD
	err = conn.Object(service, t.path).CallWithContext(ctx, blk+".OpenDevice", 0, "rw", map[string]dbus.Variant{"flags": dbus.MakeVariant(flags)}).Store(&fd)
	if err != nil {
		return nil, fmt.Errorf("UDisks2 无法独占打开目标，请检查授权和设备占用：%w", err)
	}
	unix.CloseOnExec(int(fd))
	f := os.NewFile(uintptr(fd), d.Path())
	if err = checkLinuxFD(int(fd), t); err == nil {
		var now linuxTarget
		now, err = findTarget(ctx, conn, d)
		if err == nil && (now.number != t.number || len(now.mounts) != 0) {
			err = errChanged
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return &target{File: f}, nil
}

// Check the returned handle, not just the name used before the user authorized it.
// On these 64-bit targets IoctlGetInt has space for the two uint64 ioctls.
func checkLinuxFD(fd int, t linuxTarget) error {
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFBLK || st.Rdev != t.number {
		return errChanged
	}
	mode, err := unix.FcntlInt(uintptr(fd), unix.F_GETFL, 0)
	if err != nil || mode&unix.O_ACCMODE != unix.O_RDWR || mode&unix.O_DIRECT == 0 {
		return errors.New("未取得直接读写权限")
	}
	for op, want := range map[uint]uint64{unix.BLKGETDISKSEQ: t.Entry, unix.BLKGETSIZE64: uint64(t.Size), unix.BLKSSZGET: uint64(t.Block), unix.BLKROGET: 0} {
		value, e := unix.IoctlGetInt(fd, op)
		if e != nil || uint64(value) != want {
			return errChanged
		}
	}
	return nil
}

func finish(d Disk, notify Notify) string {
	// A USB reader can have multiple slots. Do not power down the whole reader.
	return "校验通过，请在系统中安全移除设备。"
}
