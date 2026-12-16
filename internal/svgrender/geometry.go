package svgrender

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

type point struct{ x, y float64 }

// section is the cross-section after Landmarks have deformed it. Horizon 0 is
// the floor and horizon k is the top of the kth Bucket. Strata and Landmarks
// read positions from the same horizons, so neither can drift from the other.
//
// Every deformation maps rest height to a new height and is strictly
// increasing at any x, so horizons can touch but never cross.
type section struct {
	left, right, top, bottom, step float64

	knots  []float64   // x of the plot edges and Column centers
	rest   [][]float64 // [horizon][knot] height above the floor
	swells []swell
	fault  *fault
}

// swell is ground raised by a Volcano: a dome that arches the strata, and a
// cone that only the surface carries.
type swell struct {
	x, domeW, dome         float64
	coneW, cone            float64
	craterR, craterD, lean float64
}

func (w swell) arch(x float64) float64 {
	u := math.Abs(x-w.x) / w.domeW
	if u >= 1 {
		return 0
	}
	return w.dome * (1 - u*u) * (1 - u*u)
}

// edifice is the cone height at x. Flanks meet the surrounding surface at zero
// slope, which is what hides the seam.
func (w swell) edifice(x float64) float64 {
	u := (x - w.x) / w.craterR
	return w.uncut(x) - w.craterD*max(0, 1-u*u)
}

// uncut is the cone as if no crater had been blown out of it.
func (w swell) uncut(x float64) float64 {
	d := math.Abs(x - w.x)
	switch {
	case d >= w.coneW:
		return 0
	case d >= w.craterR:
		u := (w.coneW - d) / (w.coneW - w.craterR)
		return (w.cone + w.lean*math.Copysign(1, x-w.x)) * math.Pow(u, 1.8)
	default:
		return w.cone + w.lean*(x-w.x)/w.craterR
	}
}

// fault is an inclined plane. The east block drops by throw relative to the
// west block (rises when negative), tapering to zero at reach.
type fault struct {
	x, y         float64 // where the plane meets the undisplaced surface
	dip          float64 // westward run per unit of depth
	throw, reach float64
	cuts         [][2]float64 // [horizon] x where the west and east blocks meet the plane
}

type block float64

const (
	west block = 1
	east block = -1
)

func (f fault) plane(y float64) float64 { return f.x - f.dip*(y-f.y) }

// slip moves a height with its block. Slip fades within a few throws of the
// floor, so no Stratum is pushed out of the plot.
func (f fault) slip(x, h float64, b block) float64 {
	u := math.Abs(x-f.x) / f.reach
	if u >= 1 {
		return h
	}
	fade := (1 - u*u) * (1 - u*u) * -math.Expm1(-h/(2*math.Abs(f.throw)))
	return h + float64(b)*f.throw/2*fade
}

// sample evaluates one horizon's rest height. Neighbouring knots are joined by
// a cubic Bézier with both handles at mid-span, so x = 1.5t - 1.5t² + t³.
func (s *section) sample(k int, x float64) float64 {
	i, _ := slices.BinarySearch(s.knots, x)
	i = min(max(1, i), len(s.knots)-1)
	a, b := s.knots[i-1], s.knots[i]
	q := (min(1, max(0, (x-a)/(b-a))) - .5) / 2
	r := math.Sqrt(q*q + 1./64)
	t := math.Cbrt(q+r) + math.Cbrt(q-r) + .5
	return s.rest[k][i-1] + (s.rest[k][i]-s.rest[k][i-1])*t*t*(3-2*t)
}

func (s *section) surface() int { return len(s.rest) - 1 }

// on is the y of horizon k at x, carried by the given fault block.
func (s *section) on(k int, x float64, b block) float64 {
	h := s.sample(k, x)
	ground := s.sample(s.surface(), x)
	for _, w := range s.swells {
		if h > 0 {
			h += w.arch(x) * (h / ground) * (h / ground)
		}
		if k == s.surface() {
			h += w.edifice(x)
		}
	}
	if s.fault != nil {
		h = s.fault.slip(x, h, b)
	}
	return s.bottom - h
}

// cut is where horizon k of one block meets the fault plane.
func (s *section) cut(k int, b block) float64 {
	lo, hi := s.left, s.right
	for range 40 {
		mid := (lo + hi) / 2
		if mid < s.fault.plane(s.on(k, mid, b)) {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

// at is the y of horizon k at x.
func (s *section) at(k int, x float64) float64 {
	if s.fault != nil && x > (s.fault.cuts[k][0]+s.fault.cuts[k][1])/2 {
		return s.on(k, x, east)
	}
	return s.on(k, x, west)
}

// surfacePointAndSlope is the ground under x and its tangent angle in radians.
func (s *section) surfacePointAndSlope(x float64) (point, float64) {
	const e = .25
	k := s.surface()
	return point{x, s.at(k, x)}, math.Atan2(s.at(k, x+e)-s.at(k, x-e), 2*e)
}

func (s *section) ground(x float64) float64 { return s.at(s.surface(), x) }

// breaks lists where horizon k bends and therefore needs a path node. Swell
// edges are kinks, so regular nodes give way to them.
func (s *section) breaks(k int) []float64 {
	var out []float64
	for _, w := range s.swells {
		offsets := []float64{w.domeW, w.domeW * .55}
		if k == s.surface() {
			offsets = []float64{w.domeW, w.coneW, w.craterR + (w.coneW-w.craterR)*.4, w.craterR}
		}
		for _, d := range offsets {
			out = append(out, w.x-d, w.x+d)
		}
	}
	kinks := len(out)
	for i, x := range s.knots[1:] {
		// Thirds hold the drawn curve within 0.4 px of on(), even at a cliff.
		for q := range 3 {
			node := s.knots[i] + (x-s.knots[i])*float64(q)/3
			if !slices.ContainsFunc(out[:kinks], func(v float64) bool { return math.Abs(v-node) < 3 }) {
				out = append(out, node)
			}
		}
	}
	slices.Sort(out)
	return out
}

// trace draws horizon k from plot edge to plot edge. Across a fault the two
// blocks are joined along the plane.
func (s *section) trace(k int) string {
	var b strings.Builder
	cmd := "M"
	run := func(x0, x1 float64, side block) {
		f := func(x float64) float64 { return s.on(k, x, side) }
		fmt.Fprintf(&b, "%s%.1f %.1f", cmd, x0, f(x0))
		cmd = "L"
		nodes := []float64{x0}
		for _, x := range s.breaks(k) {
			if x-nodes[len(nodes)-1] > 1.5 && x1-x > 1.5 {
				nodes = append(nodes, x)
			}
		}
		nodes = append(nodes, x1)
		const e = .01
		for i, c := range nodes[1:] {
			a := nodes[i]
			third := (c - a) / 3
			ya, yc := f(a), f(c)
			fmt.Fprintf(&b, "C%.1f %.1f %.1f %.1f %.1f %.1f", a+third, ya+(f(a+e)-ya)/e*third, c-third, yc-(yc-f(c-e))/e*third, c, yc)
		}
	}
	if s.fault == nil {
		run(s.left, s.right, west)
	} else {
		run(s.left, s.fault.cuts[k][0], west)
		run(s.fault.cuts[k][1], s.right, east)
	}
	return b.String()
}

// place installs the deformations. It caps each one against the local ground
// height, so short Columns are not overwhelmed.
func (s *section) place(swells []swell, faultX, throw float64) {
	for i, w := range swells {
		swells[i].dome = min(w.dome, .2*s.sample(s.surface(), w.x))
	}
	s.swells = swells
	if throw == 0 {
		return
	}
	k := s.surface()
	reach := min(.9*s.step, 110)
	y0, y1 := s.on(k, faultX-6, west), s.on(k, faultX+6, west)
	dir := 1.
	if y1 < y0 {
		dir = -1
	}
	// The plane dips back under its own Column, and must be steeper than every bed
	// it cuts or a bed would meet it twice.
	steepest := 0.
	for j := range s.rest {
		for x := max(s.left, faultX-reach); x < min(s.right, faultX+reach); x += 3 {
			steepest = max(steepest, math.Abs(s.on(j, x+3, west)-s.on(j, x, west))/3)
		}
	}
	f := &fault{x: faultX, dip: min(.17, .6/max(steepest, .1)), reach: reach}
	f.y = s.on(k, faultX, west)
	f.throw = dir * min(throw, .2*(s.bottom-f.y))
	s.fault = f
	for j := range s.rest {
		f.cuts = append(f.cuts, [2]float64{s.cut(j, west), s.cut(j, east)})
	}
}

// smooth threads a Catmull-Rom curve through points.
func smooth(cmd string, ps []point, closed bool) string {
	var b strings.Builder
	n := len(ps)
	get := func(i int) point {
		if closed {
			return ps[(i+n)%n]
		}
		return ps[min(max(i, 0), n-1)]
	}
	fmt.Fprintf(&b, "%s%.1f %.1f", cmd, ps[0].x, ps[0].y)
	last := n - 1
	if closed {
		last = n
	}
	for i := range last {
		p0, p1, p2, p3 := get(i-1), get(i), get(i+1), get(i+2)
		fmt.Fprintf(&b, "C%.1f %.1f %.1f %.1f %.1f %.1f", p1.x+(p2.x-p0.x)/6, p1.y+(p2.y-p0.y)/6, p2.x-(p3.x-p1.x)/6, p2.y-(p3.y-p1.y)/6, p2.x, p2.y)
	}
	if closed {
		b.WriteString("Z")
	}
	return b.String()
}

// poly joins points with straight lines.
func poly(cmd string, ps ...point) string {
	var b strings.Builder
	for _, p := range ps {
		fmt.Fprintf(&b, "%s%.1f %.1f", cmd, p.x, p.y)
		cmd = "L"
	}
	return b.String()
}
