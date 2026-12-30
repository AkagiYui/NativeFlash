package flash

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func TestChooseDisk(t *testing.T) {
	yes, no := true, false
	sample := info{DeviceIdentifier: "disk7", DeviceNode: "/dev/disk7", BusProtocol: "USB", MediaName: "Reader", Internal: &no, WholeDisk: true, WritableMedia: true, RemovableMedia: true, TotalSize: 8000000000, DeviceBlockSize: 512}
	d, ok := candidate("disk7", sample, 8757)
	if !ok || d.Fit(512) != nil || d.Fit(d.Size+512) == nil || d.Fit(531) == nil {
		t.Fatal(d)
	}
	other, _ := candidate("disk7", sample, 8758)
	if d.Key() == other.Key() {
		t.Fatal("device swapped")
	}
	for _, change := range []func(*info){
		func(i *info) { i.Internal = &yes }, func(i *info) { i.Internal = nil }, func(i *info) { i.WholeDisk = false }, func(i *info) { i.RemovableMedia = false }, func(i *info) { i.WritableMedia = false }, func(i *info) { i.BusProtocol = "Apple Fabric" }, func(i *info) { i.OSInternalMedia = true }, func(i *info) { i.VirtualOrPhysical = "Virtual" }, func(i *info) { i.DeviceIdentifier = "disk7s1" }, func(i *info) { i.DeviceNode = "/dev/disk0" },
	} {
		i := sample
		change(&i)
		if _, ok := candidate("disk7", i, 1); ok {
			t.Fatal("unsafe disk", i)
		}
	}
	sample.Internal = &yes
	sample.BusProtocol = "Secure Digital"
	if _, ok := candidate("disk7", sample, 1); !ok {
		t.Fatal("built-in SD reader")
	}
	if _, ok := candidate("disk7", sample, 0); ok {
		t.Fatal("missing identity")
	}
}
func TestAuthErrors(t *testing.T) {
	for _, m := range []string{"Operation not permitted", "Permission denied"} {
		if !errors.Is(authError(m, unix.EPERM), ErrPrivacy) {
			t.Fatal(m)
		}
	}
	for _, m := range []string{"Resource busy", "Read-only file system", "AuthorizationCopyRights failed -60006"} {
		e := authError(m, unix.EPERM)
		if errors.Is(e, ErrPrivacy) || !strings.Contains(e.Error(), "未写入") {
			t.Fatal(e)
		}
	}
	if deviceFlags&(unix.O_CREAT|unix.O_TRUNC|unix.O_APPEND) != 0 || deviceFlags&unix.O_EXCL == 0 || deviceFlags&unix.O_NOFOLLOW_ANY == 0 {
		t.Fatal("unsafe authopen flags")
	}
}
func TestAuthOpenTemp(t *testing.T) {
	if os.Getenv("NATIVEFLASH_TEST_AUTHOPEN") != "1" {
		t.Skip("test system authopen with a disposable file only")
	}
	path := filepath.Join(t.TempDir(), "sample ' with spaces")
	data := bytes.Repeat([]byte{0x47}, 4096)
	if e := os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	before, e := os.Stat(path)
	if e != nil {
		t.Fatal(e)
	}
	f, e := authorizedFD(context.Background(), path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	after, e := f.Stat()
	if e != nil || !os.SameFile(before, after) || after.Size() != int64(len(data)) {
		t.Fatal("descriptor mismatch or truncated")
	}
	buf := make([]byte, len(data))
	if _, e = f.ReadAt(buf, 0); e != nil || !bytes.Equal(buf, data) {
		t.Fatal("contents changed")
	}
	if _, e = f.WriteAt([]byte("ok"), 0); e != nil {
		t.Fatal(e)
	}
	if b, e := os.ReadFile(path); e != nil || string(b[:2]) != "ok" {
		t.Fatal("unusable read/write handle")
	}
}

func init() { openTestTarget = authorizedFD }
