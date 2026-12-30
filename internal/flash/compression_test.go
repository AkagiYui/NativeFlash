package flash

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestCompressedImages(t *testing.T) {
	// XZ fixtures generated independently with liblzma: 512 and 513 'A' bytes.
	decode := func(s string) []byte {
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	x := decode("/Td6WFoAAATm1rRGAgAhARYAAAB0L+Wj4AH/AAhdACDv+76yW7AAAIoKaFwcBMcZAAEkgAQAAAA4tOxhscRn+wIAAAAABFla")
	odd := decode("/Td6WFoAAATm1rRGAgAhARYAAAB0L+Wj4AIAAAhdACDv+767H6wAAOKchhDI52UCAAEkgQQAAACInYxcscRn+wIAAAAABFla")
	raw := bytes.Repeat([]byte("A"), 512)
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderCRC(true))
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	z := enc.EncodeAll(raw, nil)
	for _, c := range []struct {
		ext       string
		good, bad []byte
	}{
		{"XZ", x, odd}, {"zst", z, enc.EncodeAll(append(raw, 'A'), nil)}, {"Zstd", z, enc.EncodeAll(append(raw, 'A'), nil)},
	} {
		t.Run(c.ext, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "系统.img."+c.ext)
			check := func(data []byte, size int) {
				t.Helper()
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				img, err := Prepare(context.Background(), path, noop)
				if size == 0 {
					if err == nil {
						img.Close()
						t.Fatalf("accepted invalid %s (%d bytes)", c.ext, len(data))
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				defer img.Close()
				expected := sha256.Sum256(bytes.Repeat(raw, size/512))
				if img.Size != int64(size) || img.Digest != fmt.Sprintf("%x", expected) {
					t.Fatalf("mismatched %d %s", img.Size, img.Digest)
				}
				testCopy(t, img)
			}
			check(c.good, 512)
			check(bytes.Repeat(c.good, 2), 1024)
			check(c.bad, 0)
			check(c.good[:len(c.good)-1], 0)
			corrupt := bytes.Clone(c.good)
			corrupt[len(corrupt)-3] ^= 1
			check(corrupt, 0)
			check(raw, 0)
			path = filepath.Join(t.TempDir(), "archive.TAR."+c.ext)
			check(c.good, 0)
		})
	}
}
