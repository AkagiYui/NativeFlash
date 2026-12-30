//go:build darwin || linux

package flash

import (
	"os"

	"golang.org/x/sys/unix"
)

func snapshot() (*os.File, *os.File, int64, error) {
	tmp, e := os.CreateTemp("", "nativeflash-*.raw")
	if e != nil {
		return nil, nil, 0, e
	}
	ro, e := os.Open(tmp.Name())
	if rm := os.Remove(tmp.Name()); e == nil {
		e = rm
	}
	var fs unix.Statfs_t
	if e == nil {
		e = unix.Fstatfs(int(tmp.Fd()), &fs)
	}
	if e != nil {
		tmp.Close()
		if ro != nil {
			ro.Close()
		}
		return nil, nil, 0, e
	}
	return tmp, ro, int64(fs.Bavail) * int64(fs.Bsize), nil
}
