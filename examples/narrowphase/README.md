# narrowphase

A pile of resting bodies, with a live count of the heap allocations each
`Space.Step` makes and of the garbage collector cycles they cause. It runs
against this checkout's cp or the v2.4.0 release, so the same window shows
the cost before and after the narrow-phase change.

```sh
cd examples/narrowphase
GOWORK=off go run .   # before: cp v2.4.0 from the module proxy
go run .              # after: cp from this checkout, through go.work
```

The window title and the first HUD line say which cp is running. Run both
side by side to compare. On an Apple M1, with the 1500 circles it starts
with:

| | cp v2.4.0 | this branch |
|---|---|---|
| heap allocations per step | ~6,700 | 0 |
| heap bytes per step | ~475 KB | 0 |
| GC cycles per second (whole program) | ~4 | ~1 |

The HUD also shows time per step, but a desktop window is too noisy to
compare it run against run. For timing, use the benchmarks in the root
package: `go test -run '^$' -bench StepResting -benchmem`.

The two piles land in the same places: the change makes no difference to
the simulation.

Controls: click to drop 100 bodies, B to switch new drops between circles
and boxes, R to reset. `-n` sets the size of the starting pile.

Boxes still allocate a little: overlapping polygons go through EPA, which
builds its hull on the heap. That is a separate cost from the one this
branch removes.

This folder is its own module, so cp's `go.mod` never depends on Ebitengine.
