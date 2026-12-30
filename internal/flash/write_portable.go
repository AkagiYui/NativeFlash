//go:build linux || windows

package flash

import (
	"context"
	"os"
)

func writeBlocks(ctx context.Context, src, dst *os.File, n int64, notify Notify) error {
	return streamBlocks(ctx, src, dst, n, notify)
}

func flushDevice(raw *os.File) error { return raw.Sync() }
