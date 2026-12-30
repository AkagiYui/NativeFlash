package flash

import (
	"context"
	"fmt"
	"io"
	"time"
)

// Only report completed writes. A short write is a device error, not a
// request to retry the remainder at a potentially unaligned offset.
func streamBlocks(ctx context.Context, src io.Reader, dst io.Writer, n int64, notify Notify) error {
	buf := alignedBlock()
	var last time.Time
	for pos := int64(0); pos < n; {
		if err := ctx.Err(); err != nil {
			return err
		}
		chunk := buf[:min(int64(len(buf)), n-pos)]
		if _, err := io.ReadFull(src, chunk); err != nil {
			return fmt.Errorf("镜像读取失败：%w", err)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		written, err := dst.Write(chunk)
		if err == nil && written != len(chunk) {
			err = io.ErrShortWrite
		}
		if err != nil {
			return fmt.Errorf("写入中断，请重新烧录：%w", err)
		}
		pos += int64(written)
		if pos == n || time.Since(last) >= 170*time.Millisecond {
			notify(Progress{"正在写入", pos, n, ""})
			last = time.Now()
		}
	}
	return nil
}
