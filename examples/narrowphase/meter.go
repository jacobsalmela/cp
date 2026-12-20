package main

import (
	"fmt"
	"image/color"
	"runtime"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

// meter reads the runtime's allocation and GC counters. It uses
// runtime.ReadMemStats, as testing.AllocsPerRun does, because its counts are
// exact; runtime/metrics only catches up when a span is refilled or a GC runs.
// It stops the world briefly, which costs microseconds at this heap size.
type meter struct {
	stats      runtime.MemStats
	lastCycles uint64
}

type reading struct {
	objects, bytes, cycles uint64
}

func newMeter() *meter {
	return &meter{}
}

func (m *meter) read() reading {
	runtime.ReadMemStats(&m.stats)
	return reading{
		objects: m.stats.Mallocs,
		bytes:   m.stats.TotalAlloc,
		cycles:  uint64(m.stats.NumGC),
	}
}

// sample is one tick: what Space.Step allocated and how long it took, and
// how many GC cycles the whole program finished since the last tick.
type sample struct {
	allocs, bytes uint64
	step          time.Duration
	gc            uint64
}

const historyLen = 300 // 5 seconds at 60 TPS

type history struct {
	ring  [historyLen]sample
	next  int
	count int
}

func (h *history) add(s sample) {
	h.ring[h.next] = s
	h.next = (h.next + 1) % historyLen
	h.count = min(h.count+1, historyLen)
}

// at returns the i-th sample, oldest first.
func (h *history) at(i int) sample {
	return h.ring[(h.next-h.count+i+historyLen)%historyLen]
}

type secondSummary struct {
	allocs, bytes, stepMs float64
	gc                    uint64
}

func (h *history) lastSecond() secondSummary {
	n := min(h.count, tps)
	var sum secondSummary
	if n == 0 {
		return sum
	}
	for i := h.count - n; i < h.count; i++ {
		s := h.at(i)
		sum.allocs += float64(s.allocs)
		sum.bytes += float64(s.bytes)
		sum.stepMs += float64(s.step.Microseconds()) / 1000
		sum.gc += s.gc
	}
	sum.allocs /= float64(n)
	sum.bytes /= float64(n)
	sum.stepMs /= float64(n)
	return sum
}

// The graph: one column per tick, its height the allocations Space.Step
// made, and a red column wherever a GC cycle finished.
const (
	graphX, graphY = screenW - 12 - historyLen, 28
	graphH         = 110
)

var (
	graphBack = color.RGBA{0x22, 0x26, 0x30, 0xff}
	graphBar  = color.RGBA{0x4f, 0xc3, 0xf7, 0xff}
	graphGC   = color.RGBA{0xef, 0x53, 0x50, 0xff}
)

func (h *history) draw(screen *ebiten.Image, a *art) {
	scale := h.scale()
	a.rect(screen, graphX+historyLen/2, graphY+graphH/2, historyLen, graphH, 0, graphBack)
	for i := range h.count {
		s := h.at(i)
		x := float64(graphX + i)
		if s.gc > 0 {
			a.rect(screen, x+0.5, graphY+graphH/2, 1, graphH, 0, graphGC)
		}
		bar := float64(s.allocs) / scale * graphH
		a.rect(screen, x+0.5, graphY+graphH-bar/2, 1, bar, 0, graphBar)
	}
	label := fmt.Sprintf("allocations per Space.Step, last 5 s (0-%.0f)\nred: a GC cycle finished", scale)
	ebitenutil.DebugPrintAt(screen, label, graphX, graphY+graphH+4)
}

// scale is the graph's full height: the largest sample rounded up to 1, 2 or
// 5 times a power of ten, and never below 100.
func (h *history) scale() float64 {
	var peak uint64
	for i := range h.count {
		peak = max(peak, h.at(i).allocs)
	}
	for step := 100.0; ; step *= 10 {
		for _, m := range []float64{1, 2, 5} {
			if float64(peak) <= m*step {
				return m * step
			}
		}
	}
}
