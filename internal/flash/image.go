package flash

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
	"github.com/xi2/xz"
)

type Image struct {
	Name   string
	File   *os.File
	Size   int64
	Digest string
}
type Progress struct {
	Phase       string
	Done, Total int64
	Note        string
}
type Notify func(Progress)

func (i *Image) Close() {
	if i != nil && i.File != nil {
		i.File.Close()
	}
}
func Size(n int64) string {
	if n < 1_000_000 {
		return fmt.Sprintf("%.0f KB", float64(n)/1000)
	}
	if n < 1_000_000_000 {
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.2f GB", float64(n)/1e9)
}

// The native picker and the drop handler must accept the same formats.
func ImageExtensions() []string {
	return []string{"img", "iso", "raw", "bin", "gz", "xz", "zst", "zstd"}
}

func Prepare(ctx context.Context, path string, notify Notify) (*Image, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if !slices.Contains(ImageExtensions(), strings.TrimPrefix(ext, ".")) {
		return nil, errors.New("支持 IMG、ISO、RAW、BIN、GZ、XZ、ZST 和 ZSTD 镜像")
	}
	switch ext {
	case ".gz", ".xz", ".zst", ".zstd":
		if strings.EqualFold(filepath.Ext(path[:len(path)-len(ext)]), ".tar") {
			return nil, errors.New("这是压缩的 TAR 归档，请先提取其中的磁盘镜像")
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	stat, e := os.Stat(path)
	if e != nil || !stat.Mode().IsRegular() || stat.Size() == 0 {
		return nil, errors.New("请选择可读取的非空镜像文件")
	}
	src, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer src.Close()
	var r io.Reader = src
	switch ext {
	case ".gz":
		z, e := gzip.NewReader(src)
		if e != nil {
			return nil, errors.New("无法解压，请检查 GZ 文件")
		}
		defer z.Close()
		r = z
	case ".xz":
		// Bound the dictionary even for headers declaring very large allocations.
		reader, err := xz.NewReader(src, 128<<20)
		if err != nil {
			return nil, fmt.Errorf("无法读取 XZ 镜像 (%w)", err)
		}
		r = reader
	case ".zst", ".zstd":
		decoder, err := zstd.NewReader(src, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(128<<20), zstd.WithDecoderLowmem(true))
		if err != nil {
			return nil, fmt.Errorf("无法读取 Zstd 镜像 (%w)", err)
		}
		defer decoder.Close()
		r = decoder
	}
	// Build a private, read-only snapshot BEFORE authorization. Unlink both on failure and success.
	tmp, ro, available, e := snapshot()
	if e != nil {
		return nil, e
	}
	defer tmp.Close()
	available -= 512 << 20
	ok := false
	defer func() {
		if !ok {
			ro.Close()
		}
	}()
	h := sha256.New()
	buf := make([]byte, 2<<20)
	var total int64
	notify(Progress{"准备镜像", 0, stat.Size(), ""})
	var last time.Time
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		n, readErr := r.Read(buf)
		if n > 0 {
			total += int64(n)
			if total > available {
				return nil, errors.New("临时空间不足，请预留展开后的镜像大小和 512 MiB 余量")
			}
			if _, e = tmp.Write(buf[:n]); e != nil {
				return nil, e
			}
			h.Write(buf[:n])
			if time.Since(last) > 120*time.Millisecond {
				pos, _ := src.Seek(0, io.SeekCurrent)
				notify(Progress{"准备镜像", pos, stat.Size(), ""})
				last = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if errors.Is(readErr, xz.ErrMemlimit) || errors.Is(readErr, zstd.ErrWindowSizeExceeded) || errors.Is(readErr, zstd.ErrDecoderSizeExceeded) {
			return nil, errors.New("镜像的压缩字典或窗口超过 128 MiB，请先用可信工具解压")
		}
		if readErr != nil {
			return nil, fmt.Errorf("镜像读取或解压失败，请检查文件 (%v)", readErr)
		}
	}
	if total == 0 || total%512 != 0 {
		return nil, errors.New("镜像为空或长度不是 512 字节的整数倍")
	}
	notify(Progress{"同步镜像", stat.Size(), stat.Size(), ""})
	if e = tmp.Sync(); e != nil {
		return nil, e
	}
	ok = true
	return &Image{filepath.Base(path), ro, total, fmt.Sprintf("%x", h.Sum(nil))}, nil
}
