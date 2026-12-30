package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"log"
	"github.com/AkagiYui/NativeFlash/internal/flash"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

type app struct {
	changeTheme func(mygo.ThemeSource)

	clock meter
	times *ui.Signal[timing]

	win                                                                 *mygo.Window
	ui                                                                  *ui.Context
	image                                                               *ui.Signal[*flash.Image]
	disk                                                                *ui.Signal[flash.Disk]
	probeConfirm, probeOK, privacy, picker, confirm, help, cancelDialog *ui.Signal[bool]
	devices                                                             *ui.Signal[*devices]
	busy                                                                *ui.Signal[string]
	progress                                                            *ui.Signal[flash.Progress]
	errText, summary                                                    *ui.Signal[string]
	cancel                                                              context.CancelFunc
	generation                                                          int
}
type devices struct {
	list []flash.Disk
	err  string
}

func newApp() *app {
	return &app{changeTheme: mygo.Theme.SetSource, times: ui.NewSignal(timing{}), probeConfirm: ui.NewSignal(false), probeOK: ui.NewSignal(false), privacy: ui.NewSignal(false), image: ui.NewSignal[*flash.Image](nil), disk: ui.NewSignal(flash.Disk{}), picker: ui.NewSignal(false), confirm: ui.NewSignal(false), help: ui.NewSignal(false), cancelDialog: ui.NewSignal(false), busy: ui.NewSignal(""), progress: ui.NewSignal(flash.Progress{}), devices: ui.NewSignal[*devices](nil), errText: ui.NewSignal(""), summary: ui.NewSignal("")}
}
func main() {
	a := newApp()
	a.initAppearance(appearancePath(), mygo.Theme.SetSource)
	mygo.App.WhenReady(func() {
		opts := mygo.WindowOptions{Title: "NativeFlash", Width: 852, Height: 448, DisableResize: true, Content: ui.View(a.view)}
		if runtime.GOOS == "darwin" {
			opts.TitleBarStyle = mygo.TitleBarHiddenInset
		}
		a.win = mygo.NewWindow(opts)
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.busy.Peek() != "" {
				e.PreventDefault()
				a.stopPrompt()
			}
		})
		mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			if !e.SessionEnding && a.busy.Peek() != "" {
				e.PreventDefault()
				a.stopPrompt()
			}
		})
		a.win.OnClosed(func() { a.image.Peek().Close() })
	})
	if e := mygo.App.Run(); e != nil {
		log.Fatal(e)
	}
}
func (a *app) reset() {
	if a.busy.Peek() != "" {
		return
	}
	a.image.Peek().Close()
	a.image.Set(nil)
	a.disk.Set(flash.Disk{})
	a.summary.Set("")
	a.errText.Set("")
}
func (a *app) stopPrompt() {
	if a.busy.Peek() == "prepare" || a.busy.Peek() == "probe" {
		a.cancel()
		return
	}
	if a.busy.Peek() != "" {
		a.cancelDialog.Set(true)
	}
}
func (a *app) choose() {
	if a.busy.Peek() != "" {
		return
	}
	paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择磁盘镜像", Parent: a.win, ButtonLabel: "选择镜像", Filters: []mygo.FileFilter{{Name: "磁盘镜像", Extensions: flash.ImageExtensions()}}})
	if e != nil {
		a.errText.Set(e.Error())
		return
	}
	if len(paths) == 1 {
		a.prepare(paths[0])
	}
}
func (a *app) begin(stage string) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.progress.Set(flash.Progress{Phase: map[string]string{"prepare": "准备镜像", "write": "检查目标设备", "probe": "检查目标设备"}[stage]})
	now := time.Now()
	a.clock = meter{started: now}
	a.clock.observe(a.progress.Peek(), now)
	a.times.Set(a.clock.snapshot(now))
	a.busy.Set(stage)
	a.summary.Set("")
	a.errText.Set("")
	// Even when permissions, device I/O or cache flush block, keep elapsed
	// time running. Queued ticks from previous tasks must not change a new job.
	target := a.ui
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				target.Post(func() {
					if ctx.Err() == nil {
						a.times.Set(a.clock.snapshot(time.Now()))
					}
				})
			}
		}
	}()
	return ctx
}
func (a *app) end() {
	a.times.Set(a.clock.snapshot(time.Now()))
	a.cancel()
	a.cancel = nil
	a.busy.Set("")
	a.cancelDialog.Set(false)
}
func (a *app) notify(p flash.Progress) {
	at := time.Now()
	a.ui.Post(func() {
		a.clock.observe(p, at)
		a.progress.Set(a.clock.last)
		a.times.Set(a.clock.snapshot(at))
	})
}
func (a *app) prepare(path string) {
	if a.busy.Peek() != "" || a.picker.Peek() || a.confirm.Peek() || a.help.Peek() || a.probeConfirm.Peek() || a.probeOK.Peek() || a.errText.Peek() != "" {
		return
	}
	a.image.Peek().Close()
	a.image.Set(nil)
	ctx := a.begin("prepare")
	go func() {
		image, err := flash.Prepare(ctx, path, a.notify)
		a.ui.Post(func() {
			aborted := ctx.Err() != nil
			a.end()
			if aborted {
				image.Close()
				return
			}
			if err != nil {
				a.errText.Set(err.Error())
				return
			}
			a.image.Set(image)
			if d := a.disk.Peek(); d.ID != "" && d.Fit(image.Size) != nil {
				a.disk.Set(flash.Disk{})
			}
		})
	}()
}
func (a *app) refresh() {
	a.generation++
	g := a.generation
	a.devices.Set(nil)
	go func() {
		list, err := flash.List()
		data := &devices{list: list}
		if err != nil {
			data.err = err.Error()
		}
		a.ui.Post(func() {
			if g == a.generation {
				a.devices.Set(data)
			}
		})
	}()
}
func (a *app) start() {
	if !a.confirm.Peek() || a.busy.Peek() != "" {
		return
	}
	a.confirm.Set(false)
	img, d := a.image.Peek(), a.disk.Peek()
	if img == nil || d.ID == "" {
		return
	}
	ctx := a.begin("write")
	go func() {
		note, err := flash.Start(ctx, img, d, a.notify)
		a.ui.Post(func() {
			a.end()
			if err != nil {
				a.disk.Set(flash.Disk{})
				if errors.Is(err, context.Canceled) {
					a.errText.Set("已停止。如果已经开始写入，请重新烧录后再使用这张卡。")
				} else {
					a.report(err)
				}
				return
			}
			a.summary.Set(note)
		})
	}()
}
func short(s string, n int) string {
	clean := strings.Map(func(c rune) rune {
		if c < 32 || c >= 0x202a && c <= 0x202e || c >= 0x2066 && c <= 0x2069 {
			return -1
		}
		return c
	}, s)
	r := []rune(clean)
	if len(r) <= n {
		return clean
	}
	return string(r[:n/2]) + "…" + string(r[len(r)-(n/2-1):])
}
func diskDesc(d flash.Disk) string {
	return fmt.Sprintf("%s   ·   %s   ·   %s", d.Bus, flash.Size(d.Size), d.Path())
}

func (a *app) report(err error) {
	a.privacy.Set(errors.Is(err, flash.ErrPrivacy))
	a.errText.Set(err.Error())
}
func (a *app) openSettings() {
	go func() {
		if err := exec.Command("/usr/bin/open", "x-apple.systempreferences:com.apple.settings.Storage").Run(); err != nil {
			a.ui.Post(func() { a.errText.Set("请手动打开系统设置 → 通用 → 储存空间。") })
		}
	}()
}
func (a *app) probe() {
	if !a.probeConfirm.Peek() || a.busy.Peek() != "" {
		return
	}
	a.probeConfirm.Set(false)
	d := a.disk.Peek()
	if d.ID == "" {
		return
	}
	ctx := a.begin("probe")
	go func() {
		err := flash.Probe(ctx, d, a.notify)
		a.ui.Post(func() {
			aborted := ctx.Err() != nil
			a.end()
			if aborted {
				return
			}
			if err != nil {
				a.disk.Set(flash.Disk{})
				a.report(err)
				return
			}
			a.probeOK.Set(true)
		})
	}()
}
