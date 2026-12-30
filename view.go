package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/AkagiYui/NativeFlash/internal/flash"
	"runtime"
)

const appVersion = "0.3.0"

var (
	bg         = colors("#f8fafc", "#101722")
	panelColor = colors("#ffffff", "#1b2534")
	ink        = colors("#172438", "#f2f6fc")
	muted      = colors("#53657a", "#9eafc4")
	mint       = colors("#007b68", "#5be6c7")
	line       = colors("#dce4ec", "#283446")
	arrowColor = colors("#95a7ba", "#52637c")
	centered   = s.Of(s.Align(s.Center), s.Justify(s.Center))
	small      = s.Of(s.FontSize(13), s.TextColor(muted))
	heading    = s.Of(s.FontSize(18), s.FontWeight(620), s.TextColor(ink))
	neutral    = s.Of(s.TextColor(ink), s.Background(colors("#ffffff", "#243246")), s.BorderWidth(1), s.BorderColor(colors("#c4d0dd", "#35455c")), s.Hover(s.Background(colors("#eef4f8", "#31425a"))), s.Pressed(s.Background(colors("#dfe9f1", "#1c2a3b"))))
	accent     = s.Of(s.TextColor(colors("#ffffff", "#092b29")), s.Background(mint), s.BorderWidth(0), s.Hover(s.Background(colors("#006c5b", "#87f5da"))), s.Pressed(s.Background(colors("#005448", "#3bc9ac"))))
	action     = s.Of(s.Height(42), s.Width(174), s.Radius(11), s.FontWeight(600), s.FontSize(15))
	quiet      = s.Of(s.Background(s.Transparent), s.BorderWidth(0), s.TextColor(muted), s.Hover(s.Background(colors("#e6edf4", "#263447")), s.TextColor(ink)), s.Radius(8), s.Padding(7, 10))
)

func divider() { ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(line)) }
func (a *app) view() {
	a.ui = ui.Current()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(bg), s.TextColor(ink)).OnFileDrop(func(files []string) {
		if len(files) == 1 {
			a.prepare(files[0])
		}
	}).Children(func() {
		ui.Row().DragWindow().Style(s.Height(60), s.Align(s.Center), s.Padding(0, 21)).Children(func() {
			ui.Box().Style(s.Width(76))
			ui.Spacer()
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Image(mark).Style(s.TextColor(mint), s.Width(25), s.Height(25))
				ui.Text("NativeFlash").Style(s.FontWeight(690), s.FontSize(19))
				ui.Text(appVersion).Style(small)
			})
			ui.Spacer()
			a.appearanceButton()
			ui.Button("").Label("使用说明").Tooltip("使用说明").Style(quiet, s.Width(38), s.Height(34)).OnClick(func() { a.help.Set(true) }).Children(func() { ui.Image(question) })
		})
		divider()
		ui.Row().Style(s.Grow(1), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
			a.step(0, fileArt)
			ui.Column().Style(s.Height(274), s.Padding(65, 0, 0, 0)).Children(func() { ui.Image(arrow).Style(s.TextColor(arrowColor)) })
			a.step(1, diskArt)
			ui.Column().Style(s.Height(274), s.Padding(65, 0, 0, 0)).Children(func() { ui.Image(arrow).Style(s.TextColor(arrowColor)) })
			a.step(2, boltArt)
		})
		ui.Show(func() bool { return a.busy.Get() != "" }, func() {
			ui.ProgressBar(func() float64 {
				p := a.progress.Get()
				if p.Total <= 0 {
					return -1
				}
				return float64(p.Done) / float64(p.Total)
			}).Style(s.Height(4), s.Radius(0), s.Background(line), s.TextColor(mint)).Label("当前操作进度")
		}, divider)
		ui.Row().Style(s.Height(58), s.Padding(0, 24), s.Gap(9), s.Align(s.Center), s.Background(colors("#eff4f8", "#131d2a"))).Children(func() {
			ui.Image(shield).Style(s.TextColor(mint))
			ui.Show(func() bool { return a.busy.Get() != "" }, a.progressFooter, func() {
				ui.Text(func() string {
					if done := a.summary.Get(); done != "" {
						return done + "    ·    总耗时 " + a.times.Get().elapsed
					}
					if a.disk.Get().ID != "" && a.image.Get() != nil {
						return "写入会清空目标盘，请确认已备份重要文件。"
					}
					if runtime.GOOS == "darwin" {
						return "写入后自动校验并弹出"
					}
					return "写入后自动回读校验，请按提示安全移除"
				}).Style(small)
			})
			ui.Spacer()
			ui.Show(func() bool { return a.busy.Get() != "" }, func() {
				ui.Button("停止").Style(quiet).OnClick(a.stopPrompt)
			}, func() {
				ui.Show(func() bool { return a.image.Get() != nil || a.disk.Get().ID != "" }, func() {
					ui.Show(func() bool { return a.disk.Get().ID != "" && a.summary.Get() == "" }, func() {
						ui.Button("测试授权").Style(quiet, s.TextColor(mint)).OnClick(func() { a.probeConfirm.Set(true) })
					})
					ui.Button("重新开始").Style(quiet).OnClick(a.reset)
				}, func() { ui.Text("仅列出可移除的存储设备").Style(small) })
			})
		})
	})
	a.dialogs()
}

// Each field owns its width. A change from KB to MB or 9.9% to 10.0%
// must not move the total, estimate or Stop button.
func (a *app) progressFooter() {
	ui.Show(func() bool { return a.progress.Get().Total > 0 }, func() {
		field := func(width int, align s.Alignment, value func() string) {
			ui.Text(value).Style(small, s.Width(width), s.Shrink(0), s.TextAlign(align), s.FontFeatures("tnum"), s.SingleLine(true))
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			field(60, s.Start, func() string { return a.progress.Get().Phase })
			field(56, s.End, func() string {
				p := a.progress.Get()
				return fmt.Sprintf("%.1f%%", 100*float64(p.Done)/float64(max(1, p.Total)))
			})
			field(94, s.End, func() string { return flash.Size(a.progress.Get().Done) })
			ui.Text("/").Style(small)
			field(94, s.Start, func() string { return flash.Size(a.progress.Get().Total) })
			ui.Show(func() bool { return a.times.Get().expected != "" }, func() {
				ui.Text("·    预计总耗时").Style(small)
				field(106, s.Start, func() string { return a.times.Get().expected })
			})
		})
	}, func() {
		ui.Text(func() string { return a.progress.Get().Phase + "…" }).Style(small)
	})
}

func (a *app) step(k int, art *ui.SVG) {
	ui.Column().Style(s.Width(236), s.Height(274), s.Align(s.Center)).Children(func() {
		ui.Image(art).Style(s.Width(152), s.Height(136))
		ui.Box().Style(s.Height(8))
		ui.Text(func() string {
			if k == 0 {
				if img := a.image.Get(); img != nil {
					return short(img.Name, 21)
				}
				if a.busy.Get() == "prepare" {
					return a.progress.Get().Phase
				}
				return "镜像文件"
			}
			if k == 1 {
				if d := a.disk.Get(); d.ID != "" {
					return short(d.Name, 19)
				}
				return "目标设备"
			}
			if a.summary.Get() != "" {
				return "烧录完成"
			}
			if a.busy.Get() == "write" {
				return a.progress.Get().Phase
			}
			return "烧录镜像"
		}).Style(heading, s.SingleLine(true), s.MaxWidth(228))
		ui.Box().Style(s.Height(7))
		ui.Text(func() string {
			if k == 0 {
				if img := a.image.Get(); img != nil {
					return flash.Size(img.Size) + "  ·  已就绪"
				}
				if a.busy.Get() == "prepare" {
					return "正在创建只读快照"
				}
				if runtime.GOOS == "windows" {
					return "从本机选择磁盘镜像"
				}
				return "拖入镜像或从本机选择"
			}
			if k == 1 {
				if d := a.disk.Get(); d.ID != "" {
					return flash.Size(d.Size) + "  ·  " + d.Path()
				}
				return "SD 卡或 USB 闪存盘"
			}
			if a.summary.Get() != "" {
				return "SHA-256 校验通过"
			}
			if a.busy.Get() == "write" {
				switch a.progress.Get().Phase {
				case "正在写入", "同步数据":
					return "1 / 2   ·   写入后将自动校验"
				case "回读校验":
					return "2 / 2   ·   SHA-256"
				}
				return "请保持设备连接"
			}
			return "写入并回读校验"
		}).Style(small, s.SingleLine(true))
		ui.Spacer()
		ui.Dynamic(func() {
			locked := a.busy.Get() != ""
			title := ""
			var click func()
			primary := false
			enabled := !locked
			img, d, done := a.image.Get(), a.disk.Get(), a.summary.Get() != ""
			if locked || done && k != 2 {
				a.metric(k, done && !locked)
				return
			}
			switch k {
			case 0:
				title = "选择镜像"
				if img != nil {
					title = "更换镜像"
				}
				primary = img == nil
				click = a.choose
			case 1:
				title = "选择目标"
				if d.ID != "" {
					title = "更换目标"
				}
				primary = img != nil && d.ID == ""
				click = func() { a.picker.Set(true); a.refresh() }
			case 2:
				title = "开始烧录"
				enabled = enabled && img != nil && d.ID != ""
				primary = enabled
				click = func() {
					if a.image.Peek() != nil && a.disk.Peek().ID != "" {
						a.confirm.Set(true)
					}
				}
				if done {
					title = "继续烧录"
					click = func() { a.disk.Set(flash.Disk{}); a.summary.Set(""); a.picker.Set(true); a.refresh() }
				}
			}

			style := neutral
			if primary {
				style = accent
			}
			if !enabled {
				style = s.Of(s.Background(colors("#e7edf3", "#1e2939")), s.BorderWidth(0), s.TextColor(colors("#627287", "#95a4b8")))
			}
			ui.Button(title).Style(action, style).Disabled(!enabled).OnClick(click)
		})
		ui.Box().Style(s.Height(10))
	})
}
func panelStyle(p ui.Element, title string) {
	p.Label(title).Style(s.Width(428), s.Padding(22, 24, 20, 24), s.Gap(13), s.Radius(16), s.Background(panelColor), s.TextColor(ink), s.BorderColor(line))
	ui.Text(title).Style(heading)
}
func rowButtons(fn func()) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Padding(4, 0, 0, 0), s.Align(s.Center)).Children(fn)
}
func dialogButton(label string, style s.Attr, click func()) {
	ui.Button(label).Style(style, s.Grow(1), s.Radius(9), s.FontSize(14), s.Height(36), s.Padding(0, 18)).OnClick(click)
}

var danger = s.Of(s.TextColor(colors("#ffffff", "#261110")), s.Background(colors("#c03432", "#ff887f")), s.BorderWidth(0), s.Hover(s.Background(colors("#a82b28", "#ffa099"))))

func (a *app) dialogs() {
	ui.Dialog(a.picker, func(p ui.Element) {
		panelStyle(p, "选择目标设备")
		ui.Text("仅显示可写的可移除介质，不会自动选择。").Style(small)
		ui.Dynamic(func() {
			data := a.devices.Get()
			if data == nil {
				ui.Text("正在查找设备…").Style(small)
				return
			}
			if data.err != "" {
				ui.Text(data.err).Style(small)
				return
			}
			if len(data.list) == 0 {
				ui.Column().Style(s.Height(124), centered, s.Gap(10), s.Background(bg), s.Radius(12)).Children(func() {
					ui.Text("暂未找到可用设备").Style(s.FontWeight(600))
					ui.Text("插入 TF 卡或 U 盘，然后点击刷新。").Style(small)
				})
				return
			}
			ui.ScrollView().Style(s.Height(min(180, len(data.list)*78)), s.Gap(6)).Children(func() {
				for _, d := range data.list {
					detail := diskDesc(d)
					disabled := false
					if i := a.image.Peek(); i != nil {
						if e := d.Fit(i.Size); e != nil {
							detail += "  ·  容量或扇区不匹配"
							disabled = true
						}
					}
					ui.Button("").Label(d.ID).Style(neutral, s.Height(70), s.Shrink(0), s.Radius(10), s.Justify(s.Start), s.Padding(8, 14)).Disabled(disabled).OnClick(func() { a.disk.Set(d); a.picker.Set(false) }).Children(func() {
						ui.Column().Style(s.Gap(5)).Children(func() { ui.Text(short(d.Name, 32)).Style(s.FontWeight(600)); ui.Text(detail).Style(small) })
					})
				}
			})
		})
		rowButtons(func() {
			dialogButton("取消", quiet, func() { a.picker.Set(false) })
			dialogButton("刷新", neutral, a.refresh)
		})
	})
	ui.Dialog(a.probeConfirm, func(p ui.Element) {
		panelStyle(p, "测试设备授权？")
		d := a.disk.Peek()
		ui.Text(diskDesc(d)).Style(s.TextColor(mint))
		ui.Text("将尝试卸载目标上的卷并检查读写权限。请先保存文件并关闭使用这张卡的程序。")
		ui.Text("测试只打开并关闭设备，不写入镜像。测试后可能需要重新插卡才能访问文件。").Style(small)
		rowButtons(func() {
			dialogButton("取消", neutral, func() { a.probeConfirm.Set(false) })
			dialogButton("仅测试授权", accent, a.probe)
		})
	})
	ui.Dialog(a.probeOK, func(p ui.Element) {
		panelStyle(p, "授权测试通过")
		ui.Text(diskDesc(a.disk.Peek())).Style(s.TextColor(mint))
		ui.Text("已成功打开并关闭设备，未写入镜像。正式烧录时会再次核对目标，系统可能再次要求授权。")
		rowButtons(func() { dialogButton("知道了", accent, func() { a.probeOK.Set(false) }) })
	})
	ui.Dialog(a.confirm, func(p ui.Element) {
		panelStyle(p, "确认清空并写入？")
		img, d := a.image.Peek(), a.disk.Peek()
		if img == nil || d.ID == "" {
			return
		}
		ui.Text("此操作会覆盖目标设备上的全部分区，原有数据将丢失。").Style(s.FontSize(14), s.TextColor(colors("#b42e27", "#ffa998")))
		ui.Column().Style(s.Padding(16), s.Gap(8), s.Background(bg), s.Radius(12)).Children(func() {
			ui.Text("目标  " + short(d.Name, 33)).Style(s.FontWeight(600))
			ui.Text(diskDesc(d)).Style(small)
			divider()
			ui.Text("镜像  " + short(img.Name, 38))
			ui.Text(flash.Size(img.Size) + "   ·   SHA-256  " + short(img.Digest, 22)).Style(small)
		})
		rowButtons(func() {
			dialogButton("取消", neutral, func() { a.confirm.Set(false) })
			dialogButton("清空并写入", danger, a.start)
		})
	})
	ui.Dialog(a.help, func(p ui.Element) {
		panelStyle(p, "使用 NativeFlash")
		ui.Text("1   选择 IMG、ISO、RAW、BIN、GZ、XZ 或 Zstd。\n     请留出镜像展开后的空间和 512 MiB 余量。")
		ui.Text("2   插卡后选择目标。核对设备和容量，提前备份数据。")
		ui.Text("3   确认清空后按提示授权，校验通过后按提示移除设备。\n     若系统提示初始化或格式化，请取消或忽略。")
		ui.Text("预计剩余时间含校验。回读开始前，暂按平均写速估算读速。\n总耗时自确认烧录起算，含设备检查和同步。").Style(small)
		rowButtons(func() { dialogButton("知道了", accent, func() { a.help.Set(false) }) })
	})
	ui.Dialog(a.cancelDialog, func(p ui.Element) {
		panelStyle(p, "停止当前操作？")
		ui.Text("中断写入可能导致设备无法启动。请等操作结束后再拔卡。若正在等待系统授权，请在授权窗口点取消。")
		rowButtons(func() {
			dialogButton("继续等待", neutral, func() { a.cancelDialog.Set(false) })
			dialogButton("停止操作", danger, func() {
				a.cancelDialog.Set(false)
				if a.cancel != nil {
					a.cancel()
				}
			})
		})
	})
	ui.DialogFor(a.errText, func(msg string, p ui.Element) {
		panelStyle(p, "操作未完成")
		ui.Text(short(msg, 225)).Style(s.FontSize(14))
		if a.privacy.Get() {
			ui.Text("在「通用 → 储存空间」查看 NativeFlash 的外置存储权限。部分系统在「隐私与安全 → 文件和文件夹」中提供此选项。允许后重新打开应用并选择目标。").Style(small)
		}
		rowButtons(func() {
			dialogButton("关闭", neutral, func() { a.errText.Set(""); a.privacy.Set(false) })
			if a.privacy.Get() {
				dialogButton("打开储存空间设置", accent, a.openSettings)
			}
		})
	})
}

func (a *app) metric(k int, finished bool) {
	ui.Column().Style(s.Height(48), s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Children(func() {
		ui.Text(func() string {
			if finished {
				return []string{"平均写入速度", "平均回读速度"}[k]
			}
			switch k {
			case 0:
				return a.times.Get().label
			case 1:
				return "已用时间"
			default:
				if a.progress.Get().Phase == "正在写入" {
					return "预计剩余（含校验）"
				}
				return "预计剩余"
			}
		}).Style(small)
		color := ink
		if k == 0 || finished {
			color = mint
		}
		ui.Text(func() string {
			t := a.times.Get()
			if finished {
				if k == 0 {
					return t.writeAvg
				}
				return t.verifyAvg
			}
			switch k {
			case 0:
				return t.speed
			case 1:
				return t.elapsed
			default:
				return t.remaining
			}
		}).Style(s.Width(228), s.TextAlign(s.Center), s.FontFeatures("tnum"), s.FontSize(20), s.FontWeight(620), s.TextColor(color), s.SingleLine(true))
	})
}
