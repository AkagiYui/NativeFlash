package flash

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Create a private file with no sharing. Duplicate a read-only handle before
// writing, so closing the last handle also removes the snapshot on Windows.
func snapshot() (*os.File, *os.File, int64, error) {
	dir := os.TempDir()
	path := filepath.Join(dir, fmt.Sprintf("nativeflash-%s.raw", rand.Text()))
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, nil, 0, err
	}
	dp, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, nil, 0, err
	}
	var available uint64
	if err = windows.GetDiskFreeSpaceEx(dp, &available, nil, nil); err != nil {
		return nil, nil, 0, err
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.DELETE, 0, nil, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_TEMPORARY|windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
	if err != nil {
		return nil, nil, 0, err
	}
	var read windows.Handle
	proc := windows.CurrentProcess()
	if err = windows.DuplicateHandle(proc, h, proc, &read, windows.FILE_GENERIC_READ, false, 0); err != nil {
		windows.CloseHandle(h)
		return nil, nil, 0, err
	}
	return os.NewFile(uintptr(h), path), os.NewFile(uintptr(read), path), int64(available), nil
}
