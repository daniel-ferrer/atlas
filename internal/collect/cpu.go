package collect

import (
	"context"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
)

const (
	cpuEvery  = time.Second
	cpuWindow = 10 * time.Second
	// A newest sample older than this means the watch has stalled, so it is not "now" any more.
	cpuStale = 5 * time.Second
	// How long to time the processor for when there is nothing from the watch yet.
	cpuFallback = 500 * time.Millisecond
)

type cpuSample struct {
	at          time.Time
	busy, total float64
}

// cpuMeter keeps the last few seconds of processor counters. Timing the processor only when
// asked would measure the work the question itself sets off, so the answer is taken from
// samples made before it arrived.
type cpuMeter struct {
	mu      sync.Mutex
	samples []cpuSample
}

var hostCPU cpuMeter

// WatchCPU samples the processor until ctx ends. Vitals works without it, less accurately.
func WatchCPU(ctx context.Context) {
	tick := time.NewTicker(cpuEvery)
	defer tick.Stop()
	for {
		if times, err := cpu.TimesWithContext(ctx, false); err == nil && len(times) > 0 {
			hostCPU.add(sampleOf(time.Now(), times[0]))
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// sampleOf counts waiting on a disk as idle, as top does. On Linux, guest time is already in User.
func sampleOf(at time.Time, t cpu.TimesStat) cpuSample {
	busy := t.User + t.Nice + t.System + t.Irq + t.Softirq + t.Steal
	return cpuSample{at: at, busy: busy, total: busy + t.Idle + t.Iowait}
}

// add keeps one window of samples, ending at the newest.
func (m *cpuMeter) add(s cpuSample) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.samples = append(m.samples, s)
	drop := 0
	for drop < len(m.samples)-2 && s.at.Sub(m.samples[drop].at) > cpuWindow {
		drop++
	}
	m.samples = append(m.samples[:0], m.samples[drop:]...)
}

// percent is how busy the processor was across the samples held, or false without a usable pair.
func (m *cpuMeter) percent(now time.Time) (float64, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.samples) < 2 {
		return 0, false
	}
	first, last := m.samples[0], m.samples[len(m.samples)-1]
	total := last.total - first.total
	if now.Sub(last.at) > cpuStale || total <= 0 {
		return 0, false
	}
	return min(100, max(0, (last.busy-first.busy)/total*100)), true
}

func cpuPercent(ctx context.Context) (float64, bool) {
	if pct, ok := hostCPU.percent(time.Now()); ok {
		return pct, true
	}
	pcts, err := cpu.PercentWithContext(ctx, cpuFallback, false)
	if err != nil || len(pcts) == 0 {
		return 0, false
	}
	return pcts[0], true
}
