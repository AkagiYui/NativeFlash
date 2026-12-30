package flash

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// dd gets two already-open handles. No of= path, shell string or seek offsets.
func writeBlocks(ctx context.Context, src, dst *os.File, n int64, notify Notify) error {
	var stderr bytes.Buffer
	c := exec.CommandContext(ctx, "/bin/dd", "bs=4m")
	c.Stdin = src
	c.Stdout = dst
	c.Stderr = &stderr
	c.Env = []string{"LC_ALL=C"}

	if e := c.Start(); e != nil {
		return e
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	tick := time.NewTicker(220 * time.Millisecond)
	defer tick.Stop()
loop:
	for {
		select {
		case e := <-done:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if e != nil {
				return fmt.Errorf("写入中断，请重新烧录。%s", strings.TrimSpace(stderr.String()))
			}
			break loop
		case <-tick.C:
			// dd can have one 4 MiB input block in flight. Do not count
			// it as written until dd reads again or exits successfully.
			if pos, err := src.Seek(0, io.SeekCurrent); err == nil {
				notify(Progress{"正在写入", max(0, pos-(4<<20)), n, ""})
			}
		}
	}
	if pos, e := src.Seek(0, io.SeekCurrent); e != nil || pos != n {
		return errors.New("写入字节数不完整，请重新烧录")
	}
	return nil
}

func finish(d Disk, notify Notify) string {
	key := d.Key()
	notify(Progress{Phase: "正在弹出"})
	if _, e := Lookup(key); e != nil {
		return "校验通过，未能确认设备状态。请在访达中检查并手动弹出。"
	}
	if e := control("eject", d.ID); e != nil {
		return "校验通过，自动弹出失败。请在访达中手动弹出。"
	}
	return "校验通过，设备已弹出，可以安全拔出。"
}

func flushDevice(raw *os.File) error {
	// Darwin <sys/disk.h> DKIOCSYNCHRONIZECACHE = _IO('d',22).
	if err := unix.IoctlSetInt(int(raw.Fd()), 0x20006416, 0); err != nil {
		return raw.Sync()
	}
	return nil
}
