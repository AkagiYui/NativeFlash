package flash

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
	"unsafe"
)

// A target owns the device handle and, on Windows, the volume locks.
// Keep those locks through flush and verification, including error paths.
type target struct {
	*os.File
	release func() error
}

func (t *target) Close() error {
	if t.File == nil {
		return nil
	}
	err := t.File.Close()
	t.File = nil
	if t.release != nil {
		err = errors.Join(err, t.release())
	}
	return err
}

// Direct I/O requires the address, offset and length to be sector aligned.
func alignedBlock() []byte {
	const alignment = 65536
	const size = 4 << 20
	buf := make([]byte, size+alignment-1)
	offset := -uintptr(unsafe.Pointer(&buf[0])) & (alignment - 1)
	return buf[offset : offset+size]
}

func transfer(ctx context.Context, src, dst *os.File, n int64, digest string, notify Notify, flush func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	st, err := src.Stat()
	if err != nil || n <= 0 || st.Size() != n {
		return errors.New("镜像快照大小已改变")
	}
	if _, err = src.Seek(0, io.SeekStart); err != nil {
		return err
	}
	notify(Progress{"正在写入", 0, n, ""})
	if err = writeBlocks(ctx, src, dst, n, notify); err != nil {
		return errors.Join(err, flush())
	}
	notify(Progress{"同步数据", n, n, ""})
	if e := flush(); e != nil {
		return fmt.Errorf("同步失败，请勿立即移除设备。%w", e)
	}
	return verify(ctx, dst, n, digest, notify)
}
func verify(ctx context.Context, dev *os.File, n int64, digest string, notify Notify) error {
	if _, e := dev.Seek(0, io.SeekStart); e != nil {
		return fmt.Errorf("无法回读设备 %w", e)
	}
	notify(Progress{"回读校验", 0, n, ""})
	hash := sha256.New()
	buf := alignedBlock()
	var last time.Time
	for pos := int64(0); pos < n; {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		l := min(n-pos, int64(len(buf)))
		if _, e := io.ReadFull(dev, buf[:l]); e != nil {
			return fmt.Errorf("校验时读取失败 %w", e)
		}
		hash.Write(buf[:l])
		pos += l
		if time.Since(last) > 170*time.Millisecond || pos == n {
			notify(Progress{"回读校验", pos, n, ""})
			last = time.Now()
		}
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != digest {
		return errors.New("回读的 SHA-256 与镜像不一致，请更换读卡器或重新烧录")
	}
	return nil
}

func Start(ctx context.Context, img *Image, d Disk, notify Notify) (string, error) {
	if img == nil || img.File == nil {
		return "", errors.New("没有镜像")
	}
	if e := d.Fit(img.Size); e != nil {
		return "", e
	}

	raw, e := openTarget(ctx, d, notify)
	if e != nil {
		return "", e
	}
	defer raw.Close()
	e = transfer(ctx, img.File, raw.File, img.Size, img.Digest, notify, func() error { return flushDevice(raw.File) })
	if e != nil {
		return "", e
	}
	if e = raw.Close(); e != nil {
		return "", e
	}

	return finish(d, notify), nil
}

// Probe follows the same device-opening path, but takes no image, does
// no I/O through the descriptor, and cannot transition into a write.
func Probe(ctx context.Context, d Disk, notify Notify) error {
	f, err := openTarget(ctx, d, notify)
	if err != nil {
		return err
	}
	return f.Close()
}
