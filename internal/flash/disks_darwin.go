package flash

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"howett.net/plist"
)

const diskutil = "/usr/sbin/diskutil"

var diskID = regexp.MustCompile("^disk[1-9][0-9]*$")

type info struct {
	DeviceIdentifier, DeviceNode, BusProtocol, MediaName, VirtualOrPhysical string
	WholeDisk, WritableMedia, RemovableMedia, OSInternalMedia               bool
	Internal                                                                *bool
	TotalSize, DeviceBlockSize                                              int64
}
type media struct {
	BSD               string `plist:"BSD Name"`
	IORegistryEntryID uint64
}

func candidate(id string, i info, entry uint64) (Disk, bool) {
	bad := Disk{}
	if !diskID.MatchString(id) || i.DeviceIdentifier != id || i.DeviceNode != "/dev/"+id || entry == 0 || !i.WholeDisk || i.Internal == nil || !i.WritableMedia || !i.RemovableMedia || i.OSInternalMedia || i.TotalSize <= 0 || i.DeviceBlockSize < 512 || strings.EqualFold(i.VirtualOrPhysical, "Virtual") {
		return bad, false
	}
	switch strings.ToLower(i.BusProtocol) {
	case "usb":
		if *i.Internal {
			return bad, false
		}
	case "secure digital", "sd", "sd card reader": // built-in SD slots can report Internal=true
	default:
		return bad, false
	}
	name := strings.TrimSpace(i.MediaName)
	if name == "" {
		name = i.BusProtocol + " Media"
	}
	return Disk{id, name, i.BusProtocol, i.TotalSize, i.DeviceBlockSize, entry}, true
}
func plistRun(dst any, bin string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, bin, args...).Output()
	if err != nil {
		return fmt.Errorf("读取设备信息失败，请重新连接读卡器再刷新 (%s)", bin)
	}
	_, err = plist.Unmarshal(data, dst)
	return err
}

// Intersect whole physical disks with removable media, pinned by IOKit object ID.
func List() ([]Disk, error) {
	var list struct{ WholeDisks []string }
	if err := plistRun(&list, diskutil, "list", "-plist", "physical"); err != nil {
		return nil, err
	}
	var all []media
	if err := plistRun(&all, "/usr/sbin/ioreg", "-r", "-c", "IOMedia", "-a", "-d", "1"); err != nil {
		return nil, err
	}
	ids := map[string]uint64{}
	for _, e := range all {
		ids[e.BSD] = e.IORegistryEntryID
	}
	out := []Disk{}
	for _, id := range list.WholeDisks {
		if !diskID.MatchString(id) || ids[id] == 0 {
			continue
		}
		var i info
		if err := plistRun(&i, diskutil, "info", "-plist", id); err != nil {
			continue
		}
		if d, ok := candidate(id, i, ids[id]); ok {
			out = append(out, d)
		}
	}
	return out, nil
}
func control(action, id string) error {
	if !diskID.MatchString(id) || (action != "unmountDisk" && action != "eject") {
		return errors.New("无效的磁盘操作")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, diskutil, action, id).Run(); err != nil {
		return fmt.Errorf("无法卸载或弹出 %s，请关闭正在使用它的窗口后重试", id)
	}
	return nil
}
