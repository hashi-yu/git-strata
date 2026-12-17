package svgrender

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hashi-yu/git-strata/internal/model"
)

// Focal Landmarks are drawn in two passes: plant puts solid bodies among the
// terrain strips, dress draws what lies on or in front of the cutaway wall.

const (
	coneFoot, coneWaist, coneRim = 37.0, 19.0, 9.5
	ventFoot                     = 25.0
)

// captions explain a Landmark in the legend.
var captions = map[model.LandmarkKind]string{
	model.LandmarkVolcano:     "Volcano = most commits, 30d",
	model.LandmarkFault:       "Dropped block = mostly fixes, 30d",
	model.LandmarkGeyser:      "Geyser = busiest module, 30d",
	model.LandmarkSurveyRig:   "Rig = tests",
	model.LandmarkCornerstone: "Cornerstone = oldest lines",
	model.LandmarkFossil:      "Fossil = oldest lines",
	model.LandmarkSurveyFlag:  "Flag = highest peak",
	model.LandmarkGlacier:     "Ice = no commits, 12mo",
}

func (s *scene) group(kind model.LandmarkKind, draw func()) {
	s.write(`<g class="diorama-%s">`, kind)
	draw()
	s.write(`</g>`)
}

// vent is where a Volcano stands: cut by the front wall, or in its own cell.
func (s *scene) vent(l model.Landmark) (x, z float64) {
	if l.Row == 0 {
		return s.center(l.Column), 0
	}
	return s.center(l.Column), (float64(l.Row) + .5) * s.cellD
}

// geyserSite is a spot near the front wall. It moves aside for a Survey flag on the same cell.
func (s *scene) geyserSite(l model.Landmark) (x, z, rim float64) {
	x, z = (float64(l.Column)+.42)*s.cellW, s.cellD*.5
	for _, f := range s.p.Find(model.LandmarkSurveyFlag) {
		if f.Column == l.Column && f.Row == 0 {
			x += .34 * s.cellW
		}
	}
	return x, z, max(s.height(x, z), s.height(x-14, z), s.height(x+14, z)) + 13
}

// flagSite is the highest mesh point of the flagged cell that a Geyser leaves free.
func (s *scene) flagSite(l model.Landmark) (x, z float64) {
	perCell, best := s.nx/len(s.p.Grid), -1.0
	gx, gz := math.Inf(1), 0.0
	for _, g := range s.p.Find(model.LandmarkGeyser) {
		gx, gz, _ = s.geyserSite(g)
	}
	for i := l.Column * perCell; i <= (l.Column+1)*perCell; i++ {
		for j := max(1, l.Row*facetRows); j <= (l.Row+1)*facetRows; j++ {
			a, b := float64(i)*s.facetW, float64(j)*s.facetD
			if s.mesh[i][j] > best && math.Hypot(a-gx, b-gz) > ventFoot+8 {
				best, x, z = s.mesh[i][j], a, b
			}
		}
	}
	return x, z
}

// beside moves a marker off the wall centre when the Survey rig drills there.
func (s *scene) beside(column int) float64 {
	for _, l := range s.p.Landmarks {
		if l.Column == column && l.Kind == model.LandmarkSurveyRig {
			return (float64(column) + .24) * s.cellW
		}
	}
	return s.center(column)
}

// plant reserves ground for the focal Landmarks and adds their solid bodies.
func (s *scene) plant() {
	for _, l := range s.p.Landmarks {
		switch l.Kind {
		case model.LandmarkVolcano:
			x, z := s.vent(l)
			s.busy = append(s.busy, clearing{x, z, 43})
			s.put(x, max(0, z-coneFoot), func() { s.group(l.Kind, func() { s.cone(x, z) }) })
		case model.LandmarkGeyser:
			x, z, rim := s.geyserSite(l)
			s.busy = append(s.busy, clearing{x, z, 27})
			s.put(x-ventFoot, max(0, z-ventFoot), func() { s.group(l.Kind, func() { s.terraces(x, z, rim) }) })
		case model.LandmarkSurveyRig:
			s.busy = append(s.busy, clearing{s.center(l.Column), 4, 17})
		case model.LandmarkSurveyFlag:
			x, z := s.flagSite(l)
			s.busy = append(s.busy, clearing{x, z, 9})
		}
	}
}

// dress draws everything that must not be hidden by the terrain.
func (s *scene) dress() {
	onWall := func(kind model.LandmarkKind, draw func()) {
		s.group(kind, func() {
			s.write(`<g transform="%s">`, s.frontPlane())
			draw()
			s.write(`</g>`)
		})
	}
	for _, l := range s.p.Landmarks {
		switch l.Kind {
		case model.LandmarkMagmaChamber:
			onWall(l.Kind, func() { s.magmaChamber(s.center(l.Column)) })
			s.plume(s.at(s.center(l.Column), 0, s.height(s.center(l.Column), 0)+coneHeight, 0), 1.15)
		case model.LandmarkFault:
			onWall(l.Kind, func() { s.fault(l.Column) })
		case model.LandmarkSurveyRig:
			s.group(l.Kind, func() { s.surveyRig(l.Column) })
		case model.LandmarkFossil:
			onWall(l.Kind, func() { s.fossil(l) })
		case model.LandmarkCornerstone:
			s.group(l.Kind, func() { s.cornerstone(l.Column) })
		case model.LandmarkGeyser:
			s.eruption(s.geyserSite(l))
		case model.LandmarkSurveyFlag:
			s.group(l.Kind, func() { s.surveyFlag(s.flagSite(l)) })
		}
	}
}

// facing lists the visible sides of a round body, back to front.
func facing(sides int, half bool, draw func(from, to, nx, nz float64)) {
	order := make([]int, sides)
	for i := range order {
		order[i] = i
	}
	middle := func(i int) float64 { return (float64(i) + .5) / float64(sides) * 2 * math.Pi }
	slices.SortStableFunc(order, func(a, b int) int {
		if d := math.Sin(middle(b)) - math.Sin(middle(a)); d > 1e-9 {
			return 1
		} else if d < -1e-9 {
			return -1
		}
		return 0
	})
	for _, i := range order {
		nx, nz := math.Cos(middle(i)), math.Sin(middle(i))
		if half && nz < 0 || nx*.5-nz*.866+.75 < 0 {
			continue
		}
		draw(float64(i)/float64(sides)*2*math.Pi, float64(i+1)/float64(sides)*2*math.Pi, nx, nz)
	}
}

// ring returns n points of a circle around (x, z).
func (s *scene) ring(x, z, y, radius, drop float64, n int) []point {
	var out []point
	for i := range n {
		a := float64(i) / float64(n) * 2 * math.Pi
		out = append(out, s.at(x+radius*math.Cos(a), z+radius*math.Sin(a), y, drop))
	}
	return out
}

// cone builds a Volcano. One that stands on the front wall is cut in half and
// shows its inside there.
func (s *scene) cone(x, z float64) {
	drop, base, cut := s.drop[s.column(x)], s.height(x, z), z == 0
	spot := func(radius, y, a float64) point {
		return s.at(x+radius*math.Cos(a), z+radius*math.Sin(a), y, drop)
	}
	foot := func(a float64) float64 {
		return min(base+7, s.height(x+coneFoot*math.Cos(a), z+coneFoot*math.Sin(a))-2)
	}
	waist, rim := base+coneHeight/2, base+coneHeight
	facing(18, cut, func(a, b, nx, nz float64) {
		rock := mix("#3B3133", s.t.pick("#A08C88", "#7D6A6C"), max(0, min(1, .5-.55*nx-.45*nz)))
		s.face(rock, spot(coneFoot, foot(a), a), spot(coneFoot, foot(b), b), spot(coneWaist, waist, b), spot(coneWaist, waist, a))
		s.face(shade(rock, .92), spot(coneWaist, waist, a), spot(coneWaist, waist, b), spot(coneRim, rim, b), spot(coneRim, rim, a))
	})
	if cut {
		mouth := []point{}
		for i := range 9 {
			mouth = append(mouth, spot(coneRim, rim, float64(i)/8*math.Pi))
		}
		s.face(mix(s.t.dike, s.t.lava, .35), append(mouth, s.at(x-coneRim/2, z, rim-9, drop), s.at(x+coneRim/2, z, rim-9, drop))...)
		return
	}
	var front []point
	for i := range 9 {
		a := math.Pi * (.95 + float64(i)*.12)
		front = append(front, spot(coneFoot, foot(a), a))
	}
	front = append(front, spot(coneRim, rim, .2), spot(coneRim, rim, math.Pi))
	s.write(`<path transform="scale(2)" stroke="none" fill="url(#%sscoria)" d="%s"/>`, s.id, path(front, true))
	for _, tongue := range []point{{-1.9, .62}, {-1.15, .95}, {-2.6, .4}} { // direction and length of each lava flow
		s.face(s.t.lava, s.lavaTongue(tongue, 1, 5, spot, foot, waist, rim)...)
		s.face(s.t.glow, s.lavaTongue(tongue, .4, 3, spot, foot, waist, rim)...)
	}
	s.face(s.t.dike, s.ring(x, z, rim, coneRim, drop, 14)...)
	s.face(s.t.lava, s.ring(x, z, rim-1.5, coneRim*.78, drop, 14)...)
	s.face(s.t.hot, s.ring(x, z, rim-1.5, coneRim*.45, drop, 14)...)
}

// lavaTongue outlines a flow that narrows as it follows the flank down.
func (s *scene) lavaTongue(flow point, width float64, steps int, spot func(radius, y, a float64) point, foot func(float64) float64, waist, rim float64) []point {
	along := []float64{0, .2, .5, .75, 1}[:steps]
	wide := []float64{.34, .2, .13, .09, .01}
	var left, right []point
	for i, t := range along {
		t *= flow.y
		radius, y := coneRim+(coneWaist-coneRim)*t*2, rim-(rim-waist)*t*2
		if t >= .5 {
			radius, y = coneWaist+(coneFoot-coneWaist)*(2*t-1), waist-(waist-foot(flow.x))*(2*t-1)
		}
		a := flow.x + .16*math.Sin(t*9)
		left = append(left, spot(radius+.3, y, a-wide[i]*width))
		right = append(right, spot(radius+.3, y, a+wide[i]*width))
	}
	slices.Reverse(right)
	return append(left, right...)
}

func (s *scene) plume(from point, size float64) {
	s.write(`<g fill="url(#%ssmoke)" clip-path="url(#%sframe)">`, s.id, s.id)
	x, y := from.x, from.y-4
	for i := range 6 {
		q := float64(i)
		r := (8 + 5.5*q) * size
		s.write(`<ellipse cx="%.0f" cy="%.0f" rx="%.0f" ry="%.0f"/>`, x, y, r, r*.72)
		x += (6 + 5*q) * size
		y = max(s.top+14, y-(11-.8*q)*size)
	}
	s.write(`</g>`)
}

// magmaChamber cuts the primary Volcano open in wall coordinates.
func (s *scene) magmaChamber(x float64) {
	t := s.t
	h := s.height(x, 0)
	rim := h + coneHeight
	s.blocked = append(s.blocked, span{x - 32, x + 32})
	flank := func(d float64) point { return point{x + d, 1 - s.height(x+d, 0)} }
	profile := []point{flank(-coneFoot), {x - coneWaist, -h - coneHeight/2}, {x - coneRim, -rim}, {x - 4.5, 10 - rim}, {x + 4.5, 10 - rim}, {x + coneRim, -rim}, {x + coneWaist, -h - coneHeight/2}, flank(coneFoot)}
	outline := path(profile, false)
	for i := 1; i < 8; i++ {
		profile = append(profile, flank(coneFoot-2*coneFoot*float64(i)/8))
	}
	s.write(`<path fill="%s" d="%s"/><path fill="none" stroke="%s" stroke-width="1.2" d="`, t.basalt, path(profile, true), mix(t.basalt, t.lava, .45))
	for _, side := range []float64{-1, 1} {
		s.write(`M%.0f %.0fL%.0f %.0fM%.0f %.0fL%.0f %.0f`, x+19*side, -h-8, x+8*side, 10-rim, x+13*side, -h-5, x+6*side, 18-rim)
	}
	s.write(`"/><path fill="url(#%sscoria)" d="%s"/><path fill="none" stroke="%s" stroke-width="1.2" stroke-linejoin="round" d="%s"/>`, s.id, path(profile, true), t.dike, outline)

	level := func(i int) float64 { return 18 + (rim-27)*float64(i)/9 }
	column := int(x / s.cellW)
	sway := func(i int) float64 {
		if i == 9 {
			return 0
		}
		return 5 * (s.noise(i, column, 5) - .5)
	}
	tube := func(w float64) string {
		var left, right []point
		for i := range 10 {
			wide := w
			if i < 3 {
				wide *= 1.5 - .09*float64(i)
			}
			left = append(left, point{x + sway(i) - wide, -level(i)})
			right = append(right, point{x + sway(i) + wide, -level(i)})
		}
		slices.Reverse(right)
		return path(append(left, right...), true)
	}
	chamber := func(k float64) string {
		var ps []point
		for i := range 16 {
			a := float64(i) * math.Pi / 8
			ps = append(ps, point{x + k*(27+4*s.noise(i, column, 2))*math.Cos(a), -17 + k*(12+2.5*s.noise(i, column, 9))*math.Sin(a)})
		}
		return path(ps, true)
	}
	sill := func(y, reach, lift, thick float64) string {
		return fmt.Sprintf("M%.0f %.0fl%.0f-%.0f %.0f-%.0fz", x, -y, reach, lift, -reach, thick)
	}
	low, high := level(4), level(6)
	s.write(`<ellipse cx="%.0f" cy="-17" rx="62" ry="36" fill="url(#%smelt)" fill-opacity=".75"/>`, x, s.id)
	for _, halo := range []point{{26, .13}, {17, .2}} {
		s.write(`<path fill="none" stroke="%s" stroke-opacity="%.2f" stroke-width="%.0f" stroke-linecap="round" d="M%.0f %.0fV%.0f"/>`, t.glow, halo.y, halo.x, x, -level(1), -level(7))
	}
	s.write(`<path fill="%s" d="%s%s%s%s"/>`, t.dike, tube(6.2), chamber(1.14), sill(low, 30, 6, 3), sill(high, -27, 2, 5))
	s.write(`<path fill="%s" d="%s%s%s%s"/>`, t.lava, tube(4.3), chamber(1), sill(low+1, 25, 5, 1), sill(high+1, -22, 2, 3))
	s.write(`<path fill="%s" d="%s%s"/><path fill="%s" d="%s%s"/>`, t.glow, tube(2.2), chamber(.72), t.hot, tube(.8), chamber(.4))
	s.write(`<path fill="%s" d="M%.1f %.1fh12l-1.5 4h-9z"/><path fill="%s" d="M%.1f %.1fh8l-1 2h-6z"/>`, t.lava, x-6, 7-rim, t.hot, x-4, 8-rim)
}

// underside closes the gap below a block that stands next to a dropped one.
func (s *scene) underside() {
	for _, l := range s.p.Find(model.LandmarkFault) {
		if l.Column == len(s.drop)-1 {
			continue
		}
		x, z := float64(l.Column+1)*s.cellW, faultThrow/(zx*xy/xx-zy)
		s.face(shade(s.t.plinth, .6), s.at(x, 0, -plinthHeight, 0), s.at(x, z, -plinthHeight, 0), s.at(x, 0, -plinthHeight-faultThrow, 0))
		s.flush()
	}
}

func (s *scene) fault(column int) {
	x0, x1 := float64(column)*s.cellW, float64(column+1)*s.cellW
	s.blocked = append(s.blocked, span{x0 - 4, x0 + 18}, span{x1 - 4, x1 + 4})
	for _, x := range []float64{x0, x1} {
		if x > 0 && x < s.length {
			s.write(`<path fill="none" stroke="%s" stroke-width="2" d="M%.1f %.1fV%.0f"/>`, s.t.dike, x, -s.height(x, 0)-2, plinthHeight+faultThrow)
		}
	}
	ink := "#fff"
	if luminance(s.colors[len(s.colors)-1]) > .3 {
		ink = "#111"
	}
	s.write(`<path fill="none" stroke="%s" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" d="M%.0f %.0fv13m-3-4l3 4 3-4"/>`, ink, x0+9, faultThrow+8-s.height(x0+9, 0))
}

func (s *scene) surveyRig(column int) {
	x, drop := s.center(column), s.drop[column]
	s.blocked = append(s.blocked, span{x - 9, x + 9})
	red := s.t.pick("#C8402A", "#FF8A5C")
	top := drop - s.height(x, 0)
	s.write(`<g transform="%s"><path stroke="#15181d" stroke-width="3.6" d="M%.1f %.1fV-9"/><path stroke="#E9EEF3" stroke-width="1.7" stroke-dasharray="5 2.5" d="M%.1f %.1fV-10"/><path fill="%s" d="M%.1f-11h7l-3.5 7z"/></g>`,
		s.frontPlane(), x, top, x, top, red, x-3.5)
	p := s.surfacePoint(x, 5)
	s.write(`<g transform="translate(%.1f %.1f)"><g stroke="%s" stroke-linecap="round" fill="none"><path stroke="%s" d="M-3-4L0-34L10-3"/><path stroke-width="1.7" d="M-9 1L0-34L5 4"/><path d="M-7-7L4-5L-5-15L3-14L-3-23L2-22"/></g><path fill="%s" d="M-3-38h6v5h-6z"/></g>`,
		p.x, p.y, red, mix(red, "#000000", .35), red)
}

// Fossil line art in a box about 17 units wide: body outline, then inner lines.
var ammonite, trilobite = [2]string{
	"M7.4 4C5.6 7.6 1.6 8.6-2 7.9C-6.4 7-9-2.8-5-6.4C-2-9.2 3.6-9 6.6-5.8C9.2-3 9 .9 7.4 4Z",
	"M0 0C1.5-2 4.2-.8 3.6 2C2.8 5.2-2.6 5.6-4.6 2C-6.8-2.4-3-7.6 2-7.4C7.2-7.2 9.4-1 7.4 4M-1.2-8L-.4-6.7M3-8L2.8-7.2M6.4-5.6L5-4.4M8.2-1.6L6.6-1.2M-5.4-5.4L-3.8-4.6M-7.1-1L-5.4-.8M-6 3.6L-4.4 2.4M-2.8 7.3L-1.8 4.6M2.4 7.8L1.2 4.7M5.6 6L3.2 3.4",
}, [2]string{
	"M-8.6 0C-8.6-5-5-7.4-1.6-6.6C3.4-6.2 8-3.6 8.8 0C8 3.6 3.4 6.2-1.6 6.6C-5 7.4-8.6 5-8.6 0Z",
	"M-3.4-6.6C-1.8-3-1.8 3-3.4 6.6M-3-2.2C1-2.6 5-1.6 8.4 0C5 1.6 1 2.6-3 2.2M-.4-6.3C.6-3 .6 3-.4 6.3M2-5.8C3-2.6 3 2.6 2 5.8M4.4-4.8C5.2-2 5.2 2 4.4 4.8M6.6-3.2C7-1.4 7 1.4 6.6 3.2",
}

// fossil lies in the deepest old band that can hold it.
func (s *scene) fossil(l model.Landmark) {
	x, drop := s.beside(l.Column), s.drop[l.Column]
	best, low, high := 0, 0.0, 0.0
	for k, band := range s.p.Strata {
		a, b := s.horizon(k, x, 0), s.horizon(k+1, x, 0)
		if high > low && band.Era >= model.EraYoungSandstone {
			break
		}
		if b-a > high-low {
			best, low, high = k, a, b
		}
		if b-a >= 14 {
			break
		}
	}
	size, body := 26.0, ammonite
	if l.Trilobite {
		size, body = 21, trilobite
	}
	size = max(9, min(size, high-low-3, .42*s.cellW))
	host := s.colors[best]
	ink := "#2B2118"
	if luminance(host) < .3 {
		ink = s.t.fossil
	}
	scale := size / 17
	s.blocked = append(s.blocked, span{x - size*.6, x + size*.6})
	s.write(`<g transform="translate(%.1f %.1f) scale(%.2f)" fill="none" stroke-linecap="round"><path d="%s" fill="#000" fill-opacity=".35" transform="translate(-.8-.9)"/><path d="%s" fill="%s"/><path d="%s%s" stroke="%s" stroke-width="%.2f"/></g>`,
		x, drop-max(low+2+size/2, min((low+high)/2, low+18)), scale, body[0], body[0], mix(host, ink, .22), body[0], body[1], mix(host, ink, .85), .85/math.Sqrt(scale))
}

// cornerstone carries the year of the oldest surviving line.
func (s *scene) cornerstone(column int) {
	const w, h, out, foot = 23.0, 15.0, 7.0, 1.0
	x, drop := s.beside(column), s.drop[column]
	s.blocked = append(s.blocked, span{x - w/2 - 4, x + w/2 + 7})
	front, top, side, ink := s.t.pick("#F4EEDF", "#C9CFD6"), s.t.pick("#FFFDF4", "#EEF2F6"), s.t.pick("#B7A98F", "#7F8994"), s.t.pick("#5E5140", "#2A3038")
	at := func(x, y, z float64) point { return s.at(x, z, y, drop) }
	l, r := x-w/2, x+w/2
	s.face(shade(s.colors[0], .55), at(l-2, 0, 0), at(r+2, 0, 0), at(r+2, foot+h+2, 0), at(l-2, foot+h+2, 0))
	s.face(front, at(l, foot, -out), at(r, foot, -out), at(r, foot+h, -out), at(l, foot+h, -out))
	s.face(top, at(l, foot+h, -out), at(r, foot+h, -out), at(r, foot+h, 0), at(l, foot+h, 0))
	s.face(side, at(r, foot, -out), at(r, foot, 0), at(r, foot+h, 0), at(r, foot+h, -out))
	p := at(x, foot, -out)
	s.write(`<g transform="matrix(%.4f %.4f 0 1 %.1f %.1f)"><path fill="none" stroke="%s" stroke-width=".8" d="M-10-1.5h20v-12h-20z"/><text y="-4.8" text-anchor="middle" font-size="7.6" font-weight="700" fill="%s">%d</text></g>`,
		xx, xy, p.x, p.y, ink, ink, s.p.Columns[column].Oldest.Date.UTC().Year())
}

// terraces builds the sinter cone and pools of the Geyser.
func (s *scene) terraces(x, z, rim float64) {
	lit, dark, shore, pool, water := s.t.pick("#F3E6CF", "#D9C9B0"), s.t.pick("#B89C7C", "#7A6553"), s.t.pick("#E8923C", "#D9772E"), s.t.pick("#F7D25C", "#E9BE4A"), s.t.pick("#4FC3E8", "#3FB4E0")
	step, drop := rim-10, s.drop[s.column(x)]
	spot := func(radius, y, a float64) point {
		return s.at(x+radius*math.Cos(a), z+radius*math.Sin(a), y, drop)
	}
	skirt := func(r1, r2, y2 float64, y1 func(a float64) float64) {
		facing(14, false, func(a, b, nx, nz float64) {
			s.face(mix(dark, lit, max(0, min(1, .55-.55*nx-.35*nz))), spot(r1, y1(a), a), spot(r1, y1(b), b), spot(r2, y2, b), spot(r2, y2, a))
		})
	}
	skirt(ventFoot, 19, step, func(a float64) float64 {
		return min(rim-13, s.height(x+ventFoot*math.Cos(a), z+ventFoot*math.Sin(a))-1)
	})
	s.face(shore, s.ring(x, z, step, 19, drop, 14)...)
	s.face(pool, s.ring(x, z, step, 16, drop, 14)...)
	skirt(13, 7, rim, func(float64) float64 { return step })
	s.face(dark, s.ring(x, z, rim, 7, drop, 14)...)
	s.face(water, s.ring(x, z, rim-.4, 5.2, drop, 14)...)
}

// eruption is the water jet and steam above the Geyser.
func (s *scene) eruption(x, z, rim float64) {
	p, water := s.at(x, z, rim, s.drop[s.column(x)]), s.t.pick("#D8F3FC", "#BFE9FA")
	s.write(`<path fill="%s" d="M%.1f %.1fq1.6-16 .2-27q2.4-4 4.8 0q-1.4 11 .2 27z"/><path fill="none" stroke="%s" stroke-width="1.6" stroke-linecap="round" d="M%.1f %.1fq-9-7-13 8m13-8q9-7 13 8m-13 0q-6-6-9 7m9-7q6-6 9 7"/>`, water, p.x-2.6, p.y, water, p.x, p.y-24)
	s.write(`<g fill="url(#%ssteam)" clip-path="url(#%sframe)">`, s.id, s.id)
	for _, c := range [][3]float64{{0, 31, 10}, {-7, 40, 11}, {7, 43, 12}, {1, 54, 14}, {14, 60, 13}, {24, 71, 14}, {35, 82, 11}} {
		s.write(`<ellipse cx="%.0f" cy="%.0f" rx="%.0f" ry="%.0f"/>`, p.x+c[0], p.y-c[1], c[2], c[2]*.74)
	}
	s.write(`</g><path fill="none" stroke="#fff" stroke-opacity=".85" stroke-width="1.4" stroke-linecap="round" clip-path="url(#%sframe)" d="M%.0f %.0fq-6-8 1-14t2-13M%.0f %.0fq7-8 1-15t9-16"/>`, s.id, p.x-6, p.y-38, p.x+5, p.y-40)
}

func (s *scene) surveyFlag(x, z float64) {
	p, red := s.surfacePoint(x, z), s.t.pick("#E5482D", "#FF6B4A")
	s.write(`<g transform="translate(%.1f %.1f)"><path fill="#000" fill-opacity=".25" d="M-5 1a5 2 0 1 0 10 0a5 2 0 1 0-10 0z"/><path stroke="#5B4A3A" stroke-linecap="round" d="M0-11l-5 12M0-11l5 11"/><path d="M0 1V-34" stroke="%s" stroke-width="2.6"/><path d="M0 1V-34" stroke="#fff" stroke-width="1.5"/><path d="M0 1V-34" stroke="%s" stroke-width="1.5" stroke-dasharray="4 4"/><path d="M1.3-34l19 6.5-19 6.5z" fill="%s"/><path d="M1.3-27.5h19l-19 6.5z" fill="%s"/><circle cy="-35" r="2" fill="#FFD75A" stroke="%s" stroke-width=".7"/></g>`,
		p.x, p.y, s.t.text, red, red, mix(red, "#000000", .25), s.t.text)
}

// focalDefs holds the textures the focal Landmarks of this chart need.
func (s *scene) focalDefs() string {
	var b strings.Builder
	radial := func(name string, stops ...string) {
		fmt.Fprintf(&b, `<radialGradient id="%s%s">%s</radialGradient>`, s.id, name, strings.Join(stops, ""))
	}
	for _, l := range s.p.Landmarks {
		switch l.Kind {
		case model.LandmarkMagmaChamber:
			smoke := s.t.pick("#4a4040", "#8a6f6c")
			radial("melt", stop(0, s.t.glow, .95), stop(.5, s.t.lava, .5), stop(1, s.t.lava, 0))
			radial("smoke", stop(0, smoke, .55), stop(1, smoke, 0))
			fmt.Fprintf(&b, `<pattern id="%sscoria" width="13" height="11" patternUnits="userSpaceOnUse"><g fill="none" stroke-linecap="round" stroke="%s"><path d="M2 2.4l.7.2M6.8 1.3h.1M10.6 3.7l.6-.4M4.6 5.5h.1M8.3 6.9l.8.3M1.3 8.1l.4-.5M11.8 8.9h.1M5.7 9.6l.7-.2"/><path d="M3 3.5l.5.1M7.6 2.2h.1M11.3 4.6h.1M5.3 6.4l.4.1M9.4 8.1h.1" stroke="%s" stroke-width=".7"/></g></pattern>`, s.id, s.t.dike, mix(s.t.basalt, "#ffffff", .5))
		case model.LandmarkGeyser:
			radial("steam", stop(0, s.t.pick("#FFFFFF", "#E9F6FF"), .95), stop(.55, s.t.pick("#E4F1F6", "#A9C4D6"), .6), stop(1, s.t.pick("#E4F1F6", "#A9C4D6"), 0))
		}
	}
	return b.String()
}
