// Command narrowphase shows how much garbage cp's Space.Step makes for a pile
// of resting bodies, and how often that wakes the garbage collector.
//
// Run it twice from this folder and compare the two windows:
//
//	go run .              # cp from this checkout (go.work)
//	GOWORK=off go run .   # stock cp v2.4.0 from the module proxy
//
// Click to drop more bodies. B switches new drops between circles and boxes.
// R resets the pile.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"log"
	"runtime/debug"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

const (
	screenW, screenH = 1280, 720
	tps              = 60
	dropBatch        = 100
	hudEvery         = tps / 4 // rebuild the HUD text 4 times a second
	logEvery         = 5 * tps // print a summary line every 5 seconds
)

var (
	background = color.RGBA{0x14, 0x16, 0x1c, 0xff}
	wallColor  = color.RGBA{0x9e, 0xa7, 0xb3, 0xff}
	circleTint = color.RGBA{0x4f, 0xc3, 0xf7, 0xff}
	boxTint    = color.RGBA{0xff, 0xb7, 0x4d, 0xff}
)

type game struct {
	start   int
	boxes   bool
	world   *world
	meter   *meter
	history history
	hud     string
	version string
	art     art
	ticks   int
}

func main() {
	start := flag.Int("n", 1500, "bodies in the starting pile")
	flag.Parse()

	g := &game{start: *start, meter: newMeter(), version: cpVersion(), art: newArt()}
	g.reset()

	ebiten.SetWindowSize(screenW, screenH)
	ebiten.SetWindowTitle("cp narrow phase: " + g.version)
	ebiten.SetTPS(tps)
	if err := ebiten.RunGame(g); err != nil {
		log.Fatal(err)
	}
}

func (g *game) reset() {
	g.world = newWorld()
	g.world.fill(g.start)
	g.history = history{}
}

func (g *game) Update() error {
	g.handleInput()

	before := g.meter.read()
	began := time.Now()
	g.world.space.Step(1.0 / tps)
	elapsed := time.Since(began)
	after := g.meter.read()

	g.history.add(sample{
		allocs: after.objects - before.objects,
		bytes:  after.bytes - before.bytes,
		step:   elapsed,
		gc:     after.cycles - g.meter.lastCycles,
	})
	g.meter.lastCycles = after.cycles

	g.ticks++
	if g.ticks%hudEvery == 0 {
		g.hud = g.summary()
	}
	if g.ticks%logEvery == 0 {
		log.Print(g.logLine())
	}
	return nil
}

func (g *game) handleInput() {
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		x, y := ebiten.CursorPosition()
		g.world.drop(float64(x), float64(y), dropBatch, g.boxes)
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyB) {
		g.boxes = !g.boxes
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyR) {
		g.reset()
	}
}

func (g *game) Draw(screen *ebiten.Image) {
	screen.Fill(background)
	g.world.draw(screen, &g.art)
	g.history.draw(screen, &g.art)
	ebitenutil.DebugPrintAt(screen, g.hud, 12, 10)
}

func (g *game) Layout(int, int) (int, int) {
	return screenW, screenH
}

func (g *game) summary() string {
	last := g.history.lastSecond()
	drops := "circles"
	if g.boxes {
		drops = "boxes"
	}
	return fmt.Sprintf(
		"cp: %s\n"+
			"bodies: %d    FPS: %.0f\n\n"+
			"Space.Step, average over the last second:\n"+
			"  heap allocations  %6.0f per step\n"+
			"  heap bytes        %6.1f KB per step\n"+
			"  time              %6.2f ms per step\n\n"+
			"garbage collector (whole program): %d cycles in the last second\n\n"+
			"click: drop %d %s    B: circles/boxes    R: reset",
		g.version, g.world.bodies, ebiten.ActualFPS(),
		last.allocs, last.bytes/1024, last.stepMs,
		last.gc, dropBatch, drops,
	)
}

func (g *game) logLine() string {
	last := g.history.lastSecond()
	return fmt.Sprintf("cp %s: %d bodies, %.0f allocs/step, %.1f KB/step, %.2f ms/step, %d GC/s",
		g.version, g.world.bodies, last.allocs, last.bytes/1024, last.stepMs, last.gc)
}

// cpVersion says which cp the binary was built with: this checkout through
// go.work, or a release from the module proxy.
func cpVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, dep := range info.Deps {
		if dep.Path != "github.com/jakecoffman/cp/v2" {
			continue
		}
		if dep.Replace != nil {
			return "replaced by " + dep.Replace.Path
		}
		if dep.Version == "(devel)" {
			return "this checkout (go.work)"
		}
		return dep.Version
	}
	return "unknown"
}

// art holds the two source images every body is drawn from, so a frame is a
// handful of batched draw calls.
type art struct {
	circle *ebiten.Image
	pixel  *ebiten.Image
	op     ebiten.DrawImageOptions
}

const circleArtRadius = 16

func newArt() art {
	circle := ebiten.NewImage(2*circleArtRadius, 2*circleArtRadius)
	vector.FillCircle(circle, circleArtRadius, circleArtRadius, circleArtRadius, color.White, true)
	pixels := ebiten.NewImage(3, 3)
	pixels.Fill(color.White)
	// The centre pixel of a 3×3 image: sampling it never bleeds a transparent edge.
	return art{circle: circle, pixel: pixels.SubImage(image.Rect(1, 1, 2, 2)).(*ebiten.Image)}
}

// rect draws a w×h rectangle centred on (x, y), turned by angle.
func (a *art) rect(dst *ebiten.Image, x, y, w, h, angle float64, clr color.Color) {
	a.op.GeoM.Reset()
	a.op.GeoM.Translate(-0.5, -0.5)
	a.op.GeoM.Scale(w, h)
	a.op.GeoM.Rotate(angle)
	a.op.GeoM.Translate(x, y)
	a.op.ColorScale.Reset()
	a.op.ColorScale.ScaleWithColor(clr)
	dst.DrawImage(a.pixel, &a.op)
}

func (a *art) disc(dst *ebiten.Image, x, y, r float64, clr color.Color) {
	a.op.GeoM.Reset()
	a.op.GeoM.Translate(-circleArtRadius, -circleArtRadius)
	a.op.GeoM.Scale(r/circleArtRadius, r/circleArtRadius)
	a.op.GeoM.Translate(x, y)
	a.op.ColorScale.Reset()
	a.op.ColorScale.ScaleWithColor(clr)
	dst.DrawImage(a.circle, &a.op)
}
