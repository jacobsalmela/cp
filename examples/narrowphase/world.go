package main

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/jakecoffman/cp/v2"
)

// The pile sits in an open box in screen coordinates, y down.
const (
	left, right = 20.0, screenW - 20.0
	floorY      = screenH - 20.0
	wallTop     = 200.0
	spacing     = 15.0 // grid pitch for new bodies: no two start overlapping
	boxSide     = 12.0
)

type world struct {
	space  *cp.Space
	bodies int
}

func newWorld() *world {
	space := cp.NewSpace()
	space.Iterations = 10
	space.SetGravity(cp.Vector{X: 0, Y: 900})

	walls := [][2]cp.Vector{
		{{X: left, Y: floorY}, {X: right, Y: floorY}},
		{{X: left, Y: floorY}, {X: left, Y: wallTop}},
		{{X: right, Y: floorY}, {X: right, Y: wallTop}},
	}
	for _, w := range walls {
		seg := space.AddShape(cp.NewSegment(space.StaticBody, w[0], w[1], 2))
		seg.SetFriction(1)
	}
	return &world{space: space}
}

// fill lays n circles in rows from the floor up.
func (w *world) fill(n int) {
	span := right - left - spacing
	cols := int(span / spacing)
	for i := range n {
		x := left + spacing + float64(i%cols)*spacing
		y := floorY - spacing - float64(i/cols)*spacing
		w.add(x, y, i, false)
	}
}

// drop adds n bodies in a square grid centred on (x, y), kept inside the walls.
func (w *world) drop(x, y float64, n int, boxes bool) {
	side := 1
	for side*side < n {
		side++
	}
	half := float64(side-1) * spacing / 2
	x = min(max(x, left+spacing+half), right-spacing-half)
	y = min(y, floorY-spacing-half)
	for i := range n {
		bx := x - half + float64(i%side)*spacing
		by := y - half + float64(i/side)*spacing
		w.add(bx, by, w.bodies, boxes)
	}
}

func (w *world) add(x, y float64, i int, box bool) {
	var body *cp.Body
	var shape *cp.Shape
	if box {
		body = cp.NewBody(1, cp.MomentForBox(1, boxSide, boxSide))
		shape = cp.NewBox(body, boxSide, boxSide, 0)
	} else {
		r := 5 + float64(i%3) // mixed radii keep the pile from packing into a lattice
		body = cp.NewBody(1, cp.MomentForCircle(1, 0, r, cp.Vector{}))
		shape = cp.NewCircle(body, r, cp.Vector{})
	}
	body.SetPosition(cp.Vector{X: x, Y: y})
	shape.SetFriction(0.7)
	w.space.AddBody(body)
	w.space.AddShape(shape)
	w.bodies++
}

func (w *world) draw(screen *ebiten.Image, a *art) {
	vector.StrokeLine(screen, left, floorY, right, floorY, 4, wallColor, true)
	vector.StrokeLine(screen, left, floorY, left, wallTop, 4, wallColor, true)
	vector.StrokeLine(screen, right, floorY, right, wallTop, 4, wallColor, true)

	w.space.EachShape(func(s *cp.Shape) {
		body := s.Body()
		p := body.Position()
		switch c := s.Class.(type) {
		case *cp.Circle:
			a.disc(screen, p.X, p.Y, c.Radius(), circleTint)
		case *cp.PolyShape:
			a.rect(screen, p.X, p.Y, boxSide, boxSide, body.Angle(), boxTint)
		}
	})
}
