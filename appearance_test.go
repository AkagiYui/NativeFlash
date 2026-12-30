package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/AkagiYui/NativeFlash/internal/flash"
)

func TestAppearance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "NativeFlash", "appearance")
	var selected mygo.ThemeSource
	apply := func(theme mygo.ThemeSource) { selected = theme }
	a := newApp()
	a.initAppearance(path, apply)
	if selected != mygo.ThemeLight {
		t.Fatalf("initial theme %q", selected)
	}
	img, disk := sampleImage(), sampleDisk()
	progress := flash.Progress{Phase: "正在写入", Done: 300, Total: 500}
	a.image.Set(img)
	a.disk.Set(disk)
	a.busy.Set("write")
	a.progress.Set(progress)
	tt := ui.NewTester(a.view, 852, 448)
	for _, tc := range []struct {
		button string
		want   mygo.ThemeSource
	}{
		{"切换到暗色", mygo.ThemeDark},
		{"切换到亮色", mygo.ThemeLight},
	} {
		if err := tt.Click(tc.button); err != nil {
			t.Fatal(err)
		}
		if selected != tc.want {
			t.Fatalf("clicked %s, got %q", tc.button, selected)
		}
		tt.SetDark(selected == mygo.ThemeDark)
		tt.Advance(time.Second)
		if dark := tt.Image().RGBAAt(5, 100).R < 128; dark != (selected == mygo.ThemeDark) {
			t.Fatalf("background didn't change to %s", selected)
		}
		if a.image.Peek() != img || a.disk.Peek().ID != disk.ID || a.busy.Peek() != "write" || a.progress.Peek() != progress || a.cancelDialog.Peek() {
			t.Fatal("switching theme changed the active write")
		}
		selected = ""
		newApp().initAppearance(path, apply)
		if selected != tc.want {
			t.Fatalf("reopened with %q, want %q", selected, tc.want)
		}
	}
	if err := os.WriteFile(path, []byte("unknown"), 0600); err != nil {
		t.Fatal(err)
	}
	if loadAppearance(path) != mygo.ThemeLight {
		t.Fatal("invalid preference should fall back to light")
	}
}
