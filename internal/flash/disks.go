package flash

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
)

var ErrPrivacy = errors.New("macOS 拒绝访问可移动存储设备")
var errChanged = errors.New("目标设备已移除或身份发生变化，请重新选择")

type Disk struct {
	ID, Name, Bus string
	Size, Block   int64
	Entry         uint64
}

func (d Disk) Key() string { b, _ := json.Marshal(d); return fmt.Sprintf("%x", sha256.Sum256(b)) }
func (d Disk) Fit(n int64) error {
	if n <= 0 || n > d.Size {
		return errors.New("镜像展开后超过目标容量")
	}
	if d.Block < 512 || d.Block > 65536 || d.Block&(d.Block-1) != 0 || n%d.Block != 0 {
		return errors.New("镜像大小与设备扇区不匹配")
	}
	return nil
}

func Lookup(key string) (Disk, error) {
	disks, err := List()
	if err != nil {
		return Disk{}, err
	}
	for _, d := range disks {
		if d.Key() == key {
			return d, nil
		}
	}
	return Disk{}, errChanged
}

func (d Disk) Path() string {
	if runtime.GOOS == "windows" {
		return d.ID
	}
	return "/dev/" + d.ID
}
