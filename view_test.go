package main

import (
	"github.com/egoist/mygo/ui"
	"image/png"
	"github.com/AkagiYui/NativeFlash/internal/flash"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func sampleDisk() flash.Disk {
	return flash.Disk{ID: "disk7", Name: "SD Card Reader", Bus: "USB", Size: 32000000000, Entry: 907, Block: 512}
}
func sampleImage() *flash.Image {
	return &flash.Image{Name: "sample-os.img.gz", Size: 2164260864, Digest: "064e86e2be9771dd342e47066ca777f2f2323a742c682ac9b3dc2ed09e259660"}
}
func TestView(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 852, 448)
	if !tt.HasText("选择镜像") || !tt.HasText("选择目标") {
		t.Fatal(tt.Texts())
	}
	tt.Click("开始烧录")
	if a.confirm.Peek() {
		t.Fatal("unexpected write")
	}
	if err := tt.Click("使用说明"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("知道了"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	a.image.Set(sampleImage())
	a.devices.Set(&devices{list: []flash.Disk{sampleDisk()}})
	a.picker.Set(true)
	tt.Advance(time.Second)
	if err := tt.Click("disk7"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("开始烧录"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !a.confirm.Peek() || a.busy.Peek() != "" || !tt.HasText("清空并写入") {
		t.Fatal("confirmation missing", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if a.confirm.Peek() || a.busy.Peek() != "" {
		t.Fatal("cancel failed")
	}
	tt.Advance(time.Second)
	if err := tt.Click("重新开始"); err != nil {
		t.Fatal(err)
	}
	if a.disk.Peek().ID != "" || a.image.Peek() != nil {
		t.Fatal("reset failed")
	}
}
func TestRender(t *testing.T) {
	path := os.Getenv("FLASH_PREVIEW")
	if path == "" {
		t.Skip("set FLASH_PREVIEW to an output directory")
	}
	for _, kind := range []string{"home", "check", "picker", "running", "verify", "finished", "prepare", "waiting", "selected", "probe", "denied"} {
		a := newApp()
		if kind != "home" {
			a.image.Set(sampleImage())
			a.disk.Set(sampleDisk())
		}
		if kind == "probe" {
			a.probeConfirm.Set(true)
		}
		if kind == "denied" {
			a.report(flash.ErrPrivacy)
		}
		if kind == "check" {
			a.confirm.Set(true)
		}
		if kind == "picker" {
			a.devices.Set(&devices{list: []flash.Disk{sampleDisk()}})
			a.picker.Set(true)
		}
		switch kind {
		case "running", "verify", "finished", "prepare", "waiting":
			a.busy.Set("write")
			start := time.Unix(100, 0)
			n := sampleImage().Size
			m := meter{started: start}
			sample := func(phase string, seconds, done, total int64) {
				now := start.Add(time.Duration(seconds) * time.Second)
				m.observe(flash.Progress{Phase: phase, Done: done, Total: total}, now)
				a.progress.Set(m.last)
				a.times.Set(m.snapshot(now))
			}
			sample("正在写入", 4, 0, n)
			sample("正在写入", 27, 822000000, n)
			if kind == "verify" || kind == "finished" {
				sample("同步数据", 64, n, n)
				sample("回读校验", 65, 0, n)
				sample("回读校验", 82, 1462000000, n)
			}
			if kind == "finished" {
				sample("回读校验", 90, n, n)
				sample("正在弹出", 91, 0, 0)
				a.busy.Set("")
				a.summary.Set("校验通过，设备已弹出，可以安全拔出。")
			}
			if kind == "waiting" {
				sample("等待系统授权", 4, 0, 0)
			}
			if kind == "prepare" {
				a.busy.Set("prepare")
				a.image.Set(nil)
				a.disk.Set(flash.Disk{})
				sample("准备镜像", 0, 0, 460000000)
				sample("准备镜像", 3, 168000000, 460000000)
			}
		}
		view := a.view
		if os.Getenv("FLASH_PREVIEW_DARK") == "1" {
			view = func() { ui.Current().SetTheme(ui.DarkTheme()); a.view() }
		}
		im := ui.Render(view, 852, 448, 1)
		f, e := os.Create(filepath.Join(path, kind+".png"))
		if e != nil {
			t.Fatal(e)
		}
		if e = png.Encode(f, im); e != nil {
			t.Fatal(e)
		}
		f.Close()
	}
}

func TestProbeDialog(t *testing.T) {
	a := newApp()
	a.disk.Set(sampleDisk())
	tt := ui.NewTester(a.view, 852, 448)
	if err := tt.Click("测试授权"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("仅测试授权") || a.confirm.Peek() || a.busy.Peek() != "" || a.image.Peek() != nil {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.probeConfirm.Peek() || a.busy.Peek() != "" {
		t.Fatal("test started without approval")
	}
	a.report(flash.ErrPrivacy)
	tt.Advance(time.Second)
	if !tt.HasText("打开储存空间设置") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if a.privacy.Peek() || a.errText.Peek() != "" {
		t.Fatal("privacy hint did not close")
	}
}
