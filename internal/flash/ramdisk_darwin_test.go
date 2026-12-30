package flash

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// No path argument. Only the ephemeral RAM disk created here is eligible.
// Production List/Lookup continue to exclude all virtual disks.
func TestDisposableRAMDisk(t *testing.T) {
	if os.Getenv("NATIVEFLASH_TEST_RAM") != "1" {
		t.Skip("optional disposable macOS RAM device")
	}
	var r struct {
		Entities []struct {
			Path string `plist:"dev-entry"`
		} `plist:"system-entities"`
	}
	if err := plistRun(&r, "/usr/bin/hdiutil", "attach", "-nomount", "-plist", "ram://32768"); err != nil {
		t.Fatal(err)
	}
	if len(r.Entities) != 1 {
		t.Fatal("unexpected RAM layout")
	}
	node := r.Entities[0].Path
	id := strings.TrimPrefix(node, "/dev/")
	if !diskID.MatchString(id) || node != "/dev/"+id {
		t.Fatal("unexpected node")
	}
	same := func() bool {
		var i info
		return plistRun(&i, diskutil, "info", "-plist", node) == nil && i.VirtualOrPhysical == "Virtual" && i.BusProtocol == "Disk Image" && i.TotalSize == 16<<20 && i.WholeDisk && i.DeviceNode == node && i.DeviceIdentifier == id
	}
	if !same() {
		t.Fatal("expected a new 16 MiB virtual disk")
	}
	defer func() {
		if !same() {
			t.Error("RAM device changed")
			return
		}
		if e := exec.Command(diskutil, "eject", node).Run(); e != nil {
			t.Error(e)
		}
	}()
	path := "/dev/r" + id
	st, e := os.Lstat(path)
	if e != nil || st.Mode()&os.ModeCharDevice == 0 {
		t.Fatal("missing raw RAM device")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	src := filepath.Join(t.TempDir(), "test.img")
	if e = os.WriteFile(src, bytes.Repeat([]byte{0x39}, (5<<20)+512), 0600); e != nil {
		t.Fatal(e)
	}
	img, e := Prepare(ctx, src, noop)
	if e != nil {
		t.Fatal(e)
	}
	defer img.Close()
	f, e := authorizedFD(ctx, path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	pinned, e := f.Stat()
	if e != nil || !os.SameFile(st, pinned) || !same() {
		t.Fatal("unexpected descriptor")
	}
	if e = transfer(ctx, img.File, f, img.Size, img.Digest, noop, func() error { return flushDevice(f) }); e != nil {
		t.Fatal(e)
	}
	t.Log("RAM disk authopen, dd, sync, SHA-256 OK", img.Size)
}
