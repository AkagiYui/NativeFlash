package main

import (
	"fmt"
	"math"
	"github.com/AkagiYui/NativeFlash/internal/flash"
	"time"
)

const (
	measureAfter = time.Second
	sampleWindow = 5 * time.Second
	etaResponse  = 6 * time.Second
)

type point struct {
	at    time.Time
	bytes int64
}

// meter belongs to the UI thread. Each call to begin starts a new clock.
// Only observations from the same phase can contribute to a rate.
type meter struct {
	started, phaseStart, advanced time.Time
	last                          flash.Progress
	samples                       []point
	writeStart                    time.Time
	etaAt                         time.Time
	finish                        float64 // projected seconds from task start
	writeAvg, verifyAvg           float64
}

type timing struct {
	elapsed, remaining, expected      string
	speed, label, writeAvg, verifyAvg string
}

func durationText(seconds int64) string {
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

func rateText(bps float64) string {
	switch {
	case bps <= 0 || math.IsNaN(bps) || math.IsInf(bps, 0):
		return "—"
	case bps >= 1e9:
		return fmt.Sprintf("%.2f GB/s", bps/1e9)
	case bps >= 1e6:
		return fmt.Sprintf("%.1f MB/s", bps/1e6)
	case bps >= 1e3:
		return fmt.Sprintf("%.1f KB/s", bps/1e3)
	default:
		return fmt.Sprintf("%.0f B/s", bps)
	}
}

func (m *meter) observe(p flash.Progress, at time.Time) {
	if p.Phase != m.last.Phase || p.Total != m.last.Total {
		m.phaseStart, m.advanced = at, at
		m.etaAt = time.Time{}
		m.samples = m.samples[:0]
		if p.Total > 0 {
			m.samples = append(m.samples, point{at, 0})
		}
		m.last = flash.Progress{Phase: p.Phase, Total: p.Total}
		switch p.Phase {
		case "正在写入":
			m.writeStart = at
		case "回读校验":
			// A completed write includes the time to flush device caches.
			if !m.writeStart.IsZero() && at.After(m.writeStart) {
				m.writeAvg = float64(p.Total) / at.Sub(m.writeStart).Seconds()
			}
		}
	}
	p.Done = max(m.last.Done, min(p.Done, p.Total))
	advanced := p.Done > m.last.Done
	if advanced {
		// Reacquire the rate after a real stall. Never interpret the whole
		// pause as the cost of transferring the first new block.
		if m.last.Done > 0 && at.Sub(m.advanced) >= sampleWindow {
			m.samples = m.samples[:0]
			m.etaAt = time.Time{}
		}
		m.advanced = at
	}
	m.last = p
	if p.Total <= 0 {
		return
	}
	if p.Phase == "回读校验" && p.Done == p.Total && at.After(m.phaseStart) {
		m.verifyAvg = float64(p.Total) / at.Sub(m.phaseStart).Seconds()
	}
	// Keep one observation just outside the window for the first delta.
	for len(m.samples) > 1 && at.Sub(m.samples[1].at) >= sampleWindow {
		m.samples = m.samples[1:]
	}
	m.samples = append(m.samples, point{at, p.Done})
	if advanced && p.Done < p.Total {
		m.updateETA(at)
	}
}

func (m *meter) rate() float64 {
	if len(m.samples) < 2 {
		return 0
	}
	first, last := m.samples[0], m.samples[len(m.samples)-1]
	span := last.at.Sub(first.at)
	if span < measureAfter || last.bytes <= first.bytes {
		return 0
	}
	return float64(last.bytes-first.bytes) / span.Seconds()
}

// Smooth the projected finish, not the countdown. With a steady rate
// the finish stays fixed and each elapsed second subtracts exactly one.
// UI refreshes never add samples or change the filter.
func (m *meter) updateETA(at time.Time) {
	rate := m.rate()
	if rate <= 0 || (m.last.Phase == "正在写入" && at.Sub(m.samples[0].at) < 2*time.Second) {
		return
	}
	p := m.last
	left := float64(p.Total-p.Done) / rate
	if p.Phase == "正在写入" {
		// Provisional verification cost until actual read samples arrive.
		left += float64(p.Total) * at.Sub(m.phaseStart).Seconds() / float64(p.Done)
	}
	if !(left > 0 && left < 1e12) {
		return
	}
	elapsed := at.Sub(m.started).Seconds()
	target := elapsed + left
	if m.etaAt.IsZero() {
		m.finish, m.etaAt = target, at
		return
	}
	dt := at.Sub(m.etaAt)
	if dt < time.Second {
		return
	}
	// Time-based exponential smoothing followed by a slew limit. A single
	// slow block should not turn minutes into hours, even on a large card.
	alpha := -math.Expm1(-dt.Seconds() / etaResponse.Seconds())
	limit := min(5.0, max(2.0, 0.03*(m.finish-elapsed))) * min(1.25, dt.Seconds())
	change := (target - m.finish) * alpha
	m.finish += min(limit, max(-limit, change))
	m.etaAt = at
}

func (m *meter) snapshot(now time.Time) timing {
	seconds := int64(max(0, now.Sub(m.started)) / time.Second)
	t := timing{elapsed: durationText(seconds), remaining: "—", speed: "—", label: "当前速度",
		writeAvg: rateText(m.writeAvg), verifyAvg: rateText(m.verifyAvg)}
	p := m.last
	switch p.Phase {
	case "准备镜像":
		t.label = "源文件读取速度"
	case "正在写入":
		t.label = "写入速度"
	case "回读校验":
		t.label = "回读速度"
	default:
		return t
	}
	if p.Total <= 0 || p.Done >= p.Total {
		return t
	}
	if now.Sub(m.advanced) >= sampleWindow {
		t.speed = "等待数据"
		return t
	}
	t.speed = "测速中"
	if rate := m.rate(); rate > 0 {
		t.speed = rateText(rate)
	}
	if m.etaAt.IsZero() {
		t.remaining = "估算中"
		return t
	}
	// Keep the total and countdown consistent even between progress events.
	total := max(seconds+1, int64(math.Ceil(m.finish-1e-7)))
	t.remaining = durationText(total - seconds)
	t.expected = durationText(total)
	return t
}
