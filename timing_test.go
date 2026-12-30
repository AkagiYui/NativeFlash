package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/AkagiYui/NativeFlash/internal/flash"
	"testing"
	"time"
)

func at(sec int64) time.Time { return time.Unix(100+sec, 0) }
func sample(m *meter, phase string, sec, doneMB int64) timing {
	m.observe(flash.Progress{Phase: phase, Done: doneMB * 1e6, Total: 1e9}, at(sec))
	return m.snapshot(at(sec))
}

func TestEstimates(t *testing.T) {
	m := meter{started: at(0)}
	s := m.snapshot(at(6))
	if s.elapsed != "00:06" || s.remaining != "—" || s.expected != "" {
		t.Fatal(s)
	}
	s = sample(&m, "正在写入", 7, 0)
	if s.speed != "测速中" || s.remaining != "估算中" {
		t.Fatal(s)
	}
	s = sample(&m, "正在写入", 9, 100)
	if s.speed != "50.0 MB/s" || s.elapsed != "00:09" || s.remaining != "00:38" || s.expected != "00:47" {
		t.Fatal(s)
	}
	s = sample(&m, "同步数据", 26, 1000)
	if s.speed != "—" || s.remaining != "—" || s.expected != "" {
		t.Fatal(s)
	}
	s = sample(&m, "回读校验", 27, 0)
	if s.writeAvg != "50.0 MB/s" || s.speed != "测速中" {
		t.Fatal(s)
	}
	s = sample(&m, "回读校验", 29, 200)
	if s.speed != "100.0 MB/s" || s.elapsed != "00:29" || s.remaining != "00:08" || s.expected != "00:37" {
		t.Fatal(s)
	}
	sample(&m, "回读校验", 37, 1000)
	m.observe(flash.Progress{Phase: "正在弹出"}, at(38))
	s = m.snapshot(at(40))
	if s.elapsed != "00:40" || s.writeAvg != "50.0 MB/s" || s.verifyAvg != "100.0 MB/s" || s.remaining != "—" {
		t.Fatal(s)
	}
}

func TestWindowAndStall(t *testing.T) {
	m := meter{started: at(0)}
	sample(&m, "准备镜像", 0, 0)
	s := sample(&m, "准备镜像", 1, 100)
	if s.label != "源文件读取速度" || s.remaining != "00:09" || s.expected != "00:10" {
		t.Fatal(s)
	}
	for i := int64(2); i <= 6; i++ {
		s = sample(&m, "准备镜像", i, 100+10*(i-1))
	}
	if s.speed != "10.0 MB/s" || s.remaining != "00:14" || s.expected != "00:20" {
		t.Fatal(s)
	}
	sample(&m, "准备镜像", 7, 120)
	if m.last.Done != 150e6 {
		t.Fatal(m.last)
	}
	s = m.snapshot(at(11))
	if s.speed != "等待数据" || s.remaining != "—" || s.expected != "" || s.elapsed != "00:11" {
		t.Fatal(s)
	}
	if durationText(3661) != "1:01:01" || rateText(0) != "—" || rateText(1050) != "1.1 KB/s" || rateText(2e9) != "2.00 GB/s" {
		t.Fatal("incorrect unit formatting")
	}
}

func TestProgressView(t *testing.T) {
	a := newApp()
	a.image.Set(sampleImage())
	a.disk.Set(sampleDisk())
	tt := ui.NewTester(a.view, 852, 448)
	a.busy.Set("write")
	m := meter{started: at(0)}
	update := func(phase string, sec, mb int64) {
		a.times.Set(sample(&m, phase, sec, mb))
		a.progress.Set(m.last)
		tt.Advance(time.Second)
	}
	update("正在写入", 7, 0)
	update("正在写入", 9, 100)
	if !tt.HasText("50.0 MB/s") || !tt.HasText("00:38") || !tt.HasText("预计剩余（含校验）") || !tt.HasText("停止") {
		t.Fatal(tt.Texts())
	}
	update("回读校验", 27, 0)
	update("回读校验", 29, 200)
	if !tt.HasText("100.0 MB/s") || !tt.HasText("00:08") || !tt.HasText("回读速度") {
		t.Fatal(tt.Texts())
	}
	update("回读校验", 37, 1000)
	a.busy.Set("")
	a.summary.Set("校验通过")
	tt.Advance(time.Second)
	if !tt.HasText("平均写入速度") || !tt.HasText("平均回读速度") || !tt.HasText("继续烧录") || tt.HasText("停止") {
		t.Fatal(tt.Texts())
	}
}

func TestWriteETARejectsJitterAndTracksTrend(t *testing.T) {
	m := meter{started: at(0)}
	sample(&m, "正在写入", 0, 0)
	if s := sample(&m, "正在写入", 1, 20); s.speed != "20.0 MB/s" || s.remaining != "估算中" {
		t.Fatal(s)
	}
	var done int64 = 20
	for n := int64(2); n <= 10; n++ {
		done += 20
		if s := sample(&m, "正在写入", n, done); s.expected != "01:40" {
			t.Fatalf("steady at %d: %+v", n, s)
		}
	}
	// Downshift, a brief burst, sustained slowdown, then recovery.
	var peak float64
	for n := int64(11); n <= 44; n++ {
		prev := m.finish
		inc := int64(5)
		if n == 14 {
			inc = 65
		}
		if n >= 30 {
			inc = 28
		}
		done += inc
		s := sample(&m, "正在写入", n, done)
		if d := m.finish - prev; d > 5.001 || d < -5.001 {
			t.Fatalf("jump at %d: %v", n, d)
		}
		if n == 29 {
			peak = m.finish
			if peak < 117 {
				t.Fatalf("did not follow slowdown %.1f", peak)
			}
		}
		if s != m.snapshot(at(n)) || s != m.snapshot(at(n).Add(850*time.Millisecond)) {
			t.Fatalf("timer changed estimate without data: %+v", s)
		}
	}
	if m.finish >= peak-12 {
		t.Fatalf("did not follow faster speed: %.1f -> %.1f", peak, m.finish)
	}
}
func TestETACountsDownAndRelearnsAfterStall(t *testing.T) {
	m := meter{started: at(0)}
	sample(&m, "回读校验", 0, 0)
	s := sample(&m, "回读校验", 2, 100)
	if s.expected != "00:20" || s.remaining != "00:18" {
		t.Fatal(s)
	}
	if s = m.snapshot(at(4)); s.remaining != "00:16" || s.expected != "00:20" {
		t.Fatal(s)
	}
	if s = m.snapshot(at(7)); s.speed != "等待数据" || s.remaining != "—" || s.expected != "" {
		t.Fatal(s)
	}
	if s = sample(&m, "回读校验", 9, 110); s.remaining != "估算中" || s.expected != "" {
		t.Fatal(s)
	}
	if s = sample(&m, "回读校验", 10, 120); s.remaining != "01:28" || s.expected != "01:38" {
		t.Fatal(s)
	}
	if s = sample(&m, "回读校验", 11, 1000); s.expected != "" || s.remaining != "—" {
		t.Fatal(s)
	}
}
func TestFooterFieldsStayPut(t *testing.T) {
	a := newApp()
	a.image.Set(sampleImage())
	a.disk.Set(sampleDisk())
	a.busy.Set("write")
	tt := ui.NewTester(a.view, 852, 448)
	defer tt.Close()
	rect := func(text string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(text)
		if !ok {
			t.Fatalf("missing %q in %v", text, tt.Texts())
		}
		return r
	}
	var before []ui.Rect
	for i, v := range []struct {
		done              int64
		percent, expected string
	}{
		{4000, "0.0%", "00:11"}, {99e6, "9.9%", "00:59"}, {100e6, "10.0%", "01:00"}, {999900000, "100.0%", "1:00:00"},
	} {
		a.progress.Set(flash.Progress{Phase: "正在写入", Done: v.done, Total: 1e9})
		a.times.Set(timing{expected: v.expected, speed: "9.9 MB/s", elapsed: "00:07", remaining: "00:04"})
		tt.Advance(time.Second)
		now := []ui.Rect{rect(v.percent), rect(flash.Size(v.done)), rect("/"), rect("1.00 GB"), rect("·    预计总耗时"), rect(v.expected), rect("停止")}
		if i == 0 {
			before = now
		}
		for j, r := range now {
			if r != before[j] {
				t.Errorf("field %d shifted from %+v to %+v", j, before[j], r)
			}
			if j > 0 && now[j-1].X+now[j-1].W > r.X {
				t.Errorf("overlapping fields: %v", now)
			}
		}
	}
}
