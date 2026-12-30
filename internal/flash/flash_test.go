package flash

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

var openTestTarget func(context.Context, string) (*os.File, error)

func noop(Progress) {}
func TestRegularFileRoundtrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "sample ' $(ignore).img.gz")
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	z.Write(bytes.Repeat([]byte{33, 41, 51, 98}, 3*1024*1024+128))
	z.Close()
	os.WriteFile(p, b.Bytes(), 0600)
	ctx := context.Background()
	img, e := Prepare(ctx, p, noop)
	if e != nil {
		t.Fatal(e)
	}
	defer img.Close()
	if img.Size != 12<<20+512 {
		t.Fatal(img.Size)
	}
	testCopy(t, img)
	os.WriteFile(p, b.Bytes()[:b.Len()-2], 0600)
	if _, e := Prepare(ctx, p, noop); e == nil {
		t.Fatal("truncated gzip accepted")
	}
	os.WriteFile(p, b.Bytes(), 0600)
	dead, cancel := context.WithCancel(ctx)
	cancel()
	if _, e := Prepare(dead, p, noop); e == nil {
		t.Fatal("cancel ignored")
	}
}
func testCopy(t *testing.T, img *Image) {
	t.Helper()
	temp := t.TempDir()
	// Work exclusively on a newly created regular file. Never open a disk.
	dest, e := os.CreateTemp(temp, "test-target-")
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	if openTestTarget != nil && os.Getenv("NATIVEFLASH_TEST_AUTHOPEN") == "1" {
		path := dest.Name()
		if err := dest.Close(); err != nil {
			t.Fatal(err)
		}
		dest, e = openTestTarget(ctx, path)
		if e != nil {
			t.Fatal(e)
		}
	}
	defer dest.Close()
	var events []Progress
	collect := func(p Progress) { events = append(events, p) }
	if e := transfer(ctx, img.File, dest, img.Size, img.Digest, collect, dest.Sync); e != nil {
		t.Fatal(e)
	}
	want := []Progress{{"正在写入", 0, img.Size, ""}, {"同步数据", img.Size, img.Size, ""}, {"回读校验", 0, img.Size, ""}}
	var prev Progress
	phase := 0
	for _, p := range events {
		if p.Phase != prev.Phase {
			if phase >= len(want) || p != want[phase] {
				t.Fatalf("unexpected transition %d: %+v", phase, p)
			}
			phase++
		} else if p.Done < prev.Done || p.Total != img.Size || p.Done > img.Size {
			t.Fatalf("bad progress %+v -> %+v", prev, p)
		}
		prev = p
	}
	if phase != len(want) || prev.Done != img.Size {
		t.Fatalf("incomplete progress: %+v", prev)
	}
	t.Logf("%s %d bytes SHA-256 %s", img.Name, img.Size, img.Digest)
	st, _ := dest.Stat()
	if st.Size() != img.Size {
		t.Fatal("short copy")
	}
	var first [1]byte
	dest.ReadAt(first[:], 0)
	first[0] ^= 0xff
	dest.WriteAt(first[:], 0)
	if e := verify(ctx, dest, img.Size, img.Digest, noop); e == nil {
		t.Fatal("corruption undetected")
	}
}
func TestSystemImage(t *testing.T) {
	path := os.Getenv("NATIVEFLASH_TEST_IMAGE")
	if path == "" {
		t.Skip("optional actual image")
	}
	img, e := Prepare(context.Background(), path, noop)
	if e != nil {
		t.Fatal(e)
	}
	defer img.Close()
	testCopy(t, img)
}
func TestStopBeforeOpen(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !errors.Is(Probe(ctx, Disk{}, noop), context.Canceled) {
		t.Fatal("probe failed to stop")
	}
}
func TestList(t *testing.T) {
	if os.Getenv("NATIVEFLASH_TEST_LIST") != "1" {
		t.Skip("optional list")
	}
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d eligible devices", len(list))
}
