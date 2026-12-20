package collect

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
)

func TestCPUMeterAveragesTheWindow(t *testing.T) {
	var m cpuMeter
	start := time.Unix(1_700_000_000, 0)
	if _, ok := m.percent(start); ok {
		t.Fatal("no samples must not read as a number")
	}
	// Four cores: 4 seconds of counter per second. Busy for a minute, then 10% for the last 10 seconds.
	var busy, total float64
	at := start
	step := func(pct float64) {
		at = at.Add(time.Second)
		total += 4
		busy += 4 * pct / 100
		m.add(cpuSample{at: at, busy: busy, total: total})
	}
	step(0)
	if _, ok := m.percent(at); ok {
		t.Fatal("one sample must not read as a number")
	}
	for range 60 {
		step(90)
	}
	for range 10 {
		step(10)
	}
	pct, ok := m.percent(at)
	if !ok || math.Abs(pct-10) > 0.001 {
		t.Fatalf("got %v %v, want the last ten seconds only: 10", pct, ok)
	}
	if n := len(m.samples); n != 11 {
		t.Fatalf("held %d samples, want 11", n)
	}
	step(100)
	if pct, _ = m.percent(at); math.Abs(pct-19) > 0.001 {
		t.Fatalf("got %v, want one busy second in ten to read as 19", pct)
	}
	if _, ok := m.percent(at.Add(cpuStale + time.Second)); ok {
		t.Fatal("a stalled watch must not pass as a current reading")
	}
}

func TestCPUMeterIgnoresCountersThatDoNotAdvance(t *testing.T) {
	var m cpuMeter
	at := time.Unix(1_700_000_000, 0)
	m.add(cpuSample{at: at, busy: 50, total: 100})
	m.add(cpuSample{at: at.Add(time.Second), busy: 5, total: 10})
	if _, ok := m.percent(at.Add(time.Second)); ok {
		t.Fatal("counters that went backwards must not read as a number")
	}
}

func TestCPUSampleCountsDiskWaitAsIdle(t *testing.T) {
	s := sampleOf(time.Time{}, cpu.TimesStat{User: 10, Nice: 1, System: 5, Irq: 1, Softirq: 2, Steal: 1, Idle: 70, Iowait: 10, Guest: 4, GuestNice: 1})
	if s.busy != 20 || s.total != 100 {
		t.Fatalf("got busy %v of %v, want 20 of 100", s.busy, s.total)
	}
}

func TestVitalsAnswersWithAndWithoutTheWatch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	check := func(when string) {
		t.Helper()
		v, err := Vitals(ctx)
		if err != nil || v.CPU.UsedPercent < 0 || v.CPU.UsedPercent > 100 || v.CPU.Cores < 1 {
			t.Fatalf("%s: got %+v %v", when, v.CPU, err)
		}
	}
	check("before the watch")
	stopped := make(chan struct{})
	go func() { defer close(stopped); WatchCPU(ctx) }()
	time.Sleep(2300 * time.Millisecond)
	if _, ok := hostCPU.percent(time.Now()); !ok {
		t.Fatal("the watch has not produced a reading after two seconds")
	}
	check("with the watch")
	cancel()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("the watch did not stop")
	}
}
