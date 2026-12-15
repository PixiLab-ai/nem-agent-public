package daemon

import (
	"context"
	"math"
)

// The native driver supplies foreground and cursor state. Keep permissions,
// stale-window checks and one-shot semantics identical across platforms.
type skyFocus struct {
	x, y   int
	front  string
	target uintptr
}
type skyPlatform interface {
	sample(x, y int) (skyFocus, bool)
	post(context.Context, string, int, int, skyFocus) bool
}
type skyGuard struct {
	d           skyDisplay
	platform    skyPlatform
	start, last skyFocus
	ready       bool
}

func (g *skyGuard) close() {}
func (g *skyGuard) arm() bool {
	g.ready = false
	f, ok := g.platform.sample(g.d.X, g.d.Y)
	g.start = f
	return ok
}
func (d skyDisplay) point(r skyRequest) (int, int, bool) {
	if d.Width <= 0 || d.Height <= 0 || !(r.X >= 0 && r.X <= 1 && r.Y >= 0 && r.Y <= 1) {
		return 0, 0, false
	}
	x := d.X + min(d.Width-1, int(math.Round(float64(d.Width)*r.X)))
	y := d.Y + min(d.Height-1, int(math.Round(float64(d.Height)*r.Y)))
	return x, y, true
}
func (g *skyGuard) preview(r skyRequest) bool {
	x, y, ok := g.d.point(r)
	if !ok {
		return false
	}
	f, ok := g.platform.sample(x, y)
	g.last = f
	g.ready = ok && f.front != "" && f.target != 0 && f.x == g.start.x && f.y == g.start.y && f.front == g.start.front
	return g.ready
}
func (g *skyGuard) apply(ctx context.Context, r skyRequest) bool {
	if !g.ready {
		return false
	}
	g.ready = false
	x, y, ok := g.d.point(r)
	if !ok || ctx.Err() != nil {
		return false
	}
	f, ok := g.platform.sample(x, y)
	return ok && f == g.last && ctx.Err() == nil && g.platform.post(ctx, r.Type, x, y, f)
}
