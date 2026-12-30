package flash

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// A fixed query only. No image path, removable device name, or user input is
// passed to PowerShell. AccessPaths includes volumes without drive letters.
const queryDisks = `
$ErrorActionPreference='Stop'
$ProgressPreference='SilentlyContinue'
[Console]::OutputEncoding=[System.Text.UTF8Encoding]::new($false)
$items = @(foreach($d in (Get-Disk)) {
 $bus = [int]($d.CimInstanceProperties["BusType"].Value)
 if ($bus -notin @(7,12) -or $d.IsBoot -or $d.IsSystem -or $d.IsOffline -or $d.IsReadOnly -or $d.IsClustered) {continue}
 $volumes = @()
 if ($d.NumberOfPartitions -gt 0) {
   $parts = @(Get-Partition -DiskNumber $d.Number)
   if ($parts.Count -ne $d.NumberOfPartitions) {continue}
   if (@($parts | Where-Object {$_.IsBoot -or $_.IsSystem}).Count -gt 0) {continue}
   $complete = $true
   foreach ($part in $parts) {
     $paths = @($part.AccessPaths | Where-Object {$_})
     $ids = @($paths | Where-Object {$_.StartsWith('\\?\Volume{',[System.StringComparison]::OrdinalIgnoreCase)})
     if (($paths.Count -gt 0 -or ($part.DriveLetter -match '^[A-Za-z]$')) -and $ids.Count -ne 1) {$complete = $false}
     $volumes += $ids
   }
   if (-not $complete) {continue}
 }
 [pscustomobject]@{
 Number=$d.Number; Size=$d.Size; LogicalSectorSize=$d.LogicalSectorSize; BusType=$bus
 IsBoot=$d.IsBoot; IsSystem=$d.IsSystem; IsOffline=$d.IsOffline; IsReadOnly=$d.IsReadOnly; IsClustered=$d.IsClustered
 FriendlyName=$d.FriendlyName; SerialNumber=$d.SerialNumber; UniqueId=$d.UniqueId; Path=$d.Path; Volumes=$volumes
 }
})
ConvertTo-Json -InputObject $items -Depth 4 -Compress
`

func windowsInventory(ctx context.Context) ([]winDisk, error) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		return nil, errors.New("请右键 NativeFlash，选择「以管理员身份运行」")
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	exe := filepath.Join(sys, "WindowsPowerShell", "v1.0", "powershell.exe")
	cmd := exec.CommandContext(ctx, exe, "-NoLogo", "-NonInteractive", "-NoProfile", "-Command", queryDisks)
	cmd.Dir = sys
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(os.Environ(), "PSModulePath="+filepath.Join(sys, "WindowsPowerShell", "v1.0", "Modules"))
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("无法通过 Windows 存储服务查询磁盘：%w", err)
	}
	var items []winDisk
	if err = json.Unmarshal(data, &items); err != nil {
		return nil, fmt.Errorf("Windows 磁盘列表解析失败：%w", err)
	}
	return items, nil
}

const (
	storageQueryProperty = 0x2d1400
	storageGetNumberEx   = 0x2d1084
	storageCheckVerify2  = 0x2d0800
	diskGeometry         = 0x70000
	diskLength           = 0x7405c
	diskWritable         = 0x70024
	volumeDiskExtents    = 0x560000
	lockVolume           = 0x90018
	dismountVolume       = 0x90020
)

func ioctl(h windows.Handle, code uint32, size int) ([]byte, error) {
	var in, out *byte
	var request [12]byte // StorageDeviceProperty, PropertyStandardQuery
	var n, requestSize uint32
	if code == storageQueryProperty {
		in = &request[0]
		requestSize = uint32(len(request))
	}
	data := make([]byte, size)
	if size > 0 {
		out = &data[0]
	}
	err := windows.DeviceIoControl(h, code, in, requestSize, out, uint32(size), &n, nil)
	if err != nil {
		return nil, fmt.Errorf("DeviceIoControl %#x: %w", code, err)
	}
	if int(n) > size {
		return nil, errChanged
	}
	return data[:n], nil
}

func winOpen(path string, access, flags uint32) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(p, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, flags, 0)
}
func inspect(h windows.Handle, m winDisk) (Disk, error) {
	desc, err := ioctl(h, storageQueryProperty, 4096)
	if err != nil {
		return Disk{}, err
	}
	number, err := ioctl(h, storageGetNumberEx, 40)
	if err != nil {
		return Disk{}, err
	}
	geo, err := ioctl(h, diskGeometry, 24)
	if err != nil {
		return Disk{}, err
	}
	length, err := ioctl(h, diskLength, 8)
	if err != nil {
		return Disk{}, err
	}
	change, err := ioctl(h, storageCheckVerify2, 4)
	if err != nil {
		return Disk{}, err
	}
	if _, err = ioctl(h, diskWritable, 0); err != nil {
		return Disk{}, err
	}
	return m.match(desc, number, geo, length, change)
}
func physical(m winDisk) string { return `\\.\` + m.id() }

func List() ([]Disk, error) {
	items, err := windowsInventory(context.Background())
	if err != nil {
		return nil, err
	}
	var list []Disk
	for _, m := range items {
		if !m.eligible() {
			continue
		}
		h, e := winOpen(physical(m), windows.GENERIC_READ, 0)
		if e != nil {
			continue
		}
		d, e := inspect(h, m)
		windows.CloseHandle(h)
		if e == nil {
			list = append(list, d)
		}
	}
	return list, nil
}

func openTarget(ctx context.Context, d Disk, notify Notify) (*target, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	items, err := windowsInventory(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range items {
		if m.eligible() && m.id() == d.ID {
			return lockTarget(ctx, d, m, notify)
		}
	}
	return nil, errChanged
}

func lockTarget(ctx context.Context, d Disk, m winDisk, notify Notify) (*target, error) {
	const access = windows.GENERIC_READ | windows.GENERIC_WRITE
	h, err := winOpen(physical(m), access, windows.FILE_FLAG_NO_BUFFERING|windows.FILE_FLAG_WRITE_THROUGH)
	if err != nil {
		return nil, fmt.Errorf("无法打开目标磁盘：%w", err)
	}
	var locks []windows.Handle
	t := &target{File: os.NewFile(uintptr(h), physical(m)), release: func() error {
		var e error
		for _, v := range locks {
			e = errors.Join(e, windows.CloseHandle(v))
		}
		return e
	}}
	ok := false
	defer func() {
		if !ok {
			t.Close()
		}
	}()
	check := func() error {
		if e := ctx.Err(); e != nil {
			return e
		}
		now, e := inspect(h, m)
		if e != nil {
			return e
		}
		if now != d {
			return errChanged
		}
		return nil
	}
	if err = check(); err != nil {
		return nil, err
	}
	notify(Progress{Phase: "锁定目标卷"})
	for _, path := range m.Volumes {
		if !volumePath.MatchString(path) {
			return nil, errChanged
		}
		v, e := winOpen(strings.TrimSuffix(path, `\`), access, 0)
		if e != nil {
			return nil, fmt.Errorf("无法打开目标卷：%w", e)
		}
		locks = append(locks, v)
		extent, e := ioctl(v, volumeDiskExtents, 32)
		if e != nil || len(extent) < 32 || binary.LittleEndian.Uint32(extent) != 1 || binary.LittleEndian.Uint32(extent[8:]) != *m.Number {
			return nil, errChanged
		}
		if err = check(); err != nil {
			return nil, err
		}
		if _, e = ioctl(v, lockVolume, 0); e != nil {
			return nil, fmt.Errorf("无法锁定目标卷，请关闭正在使用它的程序：%w", e)
		}
	}
	notify(Progress{Phase: "卸载目标卷"})
	for _, v := range locks {
		if err = check(); err != nil {
			return nil, err
		}
		if _, err = ioctl(v, dismountVolume, 0); err != nil {
			return nil, fmt.Errorf("无法卸载目标卷：%w", err)
		}
	}
	if err = check(); err != nil {
		return nil, err
	}
	ok = true
	return t, nil
}
func finish(d Disk, notify Notify) string {
	return "校验通过，请使用 Windows 安全删除硬件。"
}
