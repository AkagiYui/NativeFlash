package flash

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"testing"
)

type shortWriter struct{}

func (shortWriter) Write(b []byte) (int, error) { return len(b) - 1, nil }

func TestPortableStream(t *testing.T) {
	data := bytes.Repeat([]byte("01234567"), (5<<17)+64)
	var dst bytes.Buffer
	n := int64(len(data))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := streamBlocks(ctx, bytes.NewReader(data), &dst, n, func(p Progress) { cancel() })
	if !errors.Is(err, context.Canceled) || dst.Len() != 4<<20 {
		t.Fatal("did not stop between aligned writes", err, dst.Len())
	}
	ctx = context.Background()
	dst.Reset()
	if err := streamBlocks(ctx, bytes.NewReader(data), &dst, n, noop); err != nil || !bytes.Equal(dst.Bytes(), data) {
		t.Fatal("roundtrip", err)
	}
	if err := streamBlocks(ctx, bytes.NewReader(data), shortWriter{}, 512, noop); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
	if err := streamBlocks(ctx, bytes.NewReader(data[:510]), io.Discard, 512, noop); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
}

func TestHeldLocksReleasedOnce(t *testing.T) {
	f, e := os.CreateTemp(t.TempDir(), "target")
	if e != nil {
		t.Fatal(e)
	}
	calls := 0
	d := target{File: f, release: func() error {
		calls++
		if _, e := f.Read(make([]byte, 1)); !errors.Is(e, os.ErrClosed) {
			t.Fatalf("released before close: %v", e)
		}
		return nil
	}}
	if d.Close() != nil || d.Close() != nil || calls != 1 {
		t.Fatal("release error", calls)
	}
}

func TestWindowsGate(t *testing.T) {
	var no bool
	i := uint32(2)
	m := winDisk{Number: &i, Size: 8 << 30, LogicalSectorSize: 512, BusType: 7, IsBoot: &no, IsSystem: &no, IsOffline: &no, IsReadOnly: &no, IsClustered: &no, Path: "reader"}
	desc, num, geo, length, count := make([]byte, 36), make([]byte, 40), make([]byte, 24), make([]byte, 8), make([]byte, 4)
	desc[10] = 1
	desc[28] = 7
	num[12] = 7
	num[16] = 2
	num[20] = 5
	geo[21] = 2
	binary.LittleEndian.PutUint64(length, uint64(m.Size))
	match := func() (Disk, error) { return m.match(desc, num, geo, length, count) }
	d, err := match()
	if err != nil || d.ID != "PhysicalDrive2" {
		t.Fatal(d, err)
	}
	count[0]++
	if d2, _ := match(); d.Key() == d2.Key() {
		t.Fatal("media swap undetected")
	}
	for _, field := range []**bool{&m.IsBoot, &m.IsSystem, &m.IsOffline, &m.IsReadOnly, &m.IsClustered} {
		yes := true
		*field = &yes
		if _, e := match(); e == nil {
			t.Fatal("unsafe drive")
		}
		*field = nil
		if _, e := match(); e == nil {
			t.Fatal("missing flag")
		}
		*field = &no
	}
	for _, p := range []*byte{&desc[10], &desc[28], &num[16], &num[20], &geo[21], &length[4]} {
		before := *p
		*p = 0
		if _, e := match(); e == nil {
			t.Fatal("bad handle metadata")
		}
		*p = before
	}
	if !volumePath.MatchString(`\\?\Volume{12aa34bb-1234-abcd-0011-abcdef123456}\`) || volumePath.MatchString(`\\.\PhysicalDrive2`) {
		t.Fatal("volume path validation")
	}
}
