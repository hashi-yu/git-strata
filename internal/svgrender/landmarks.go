package svgrender

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/hashi-yu/git-strata/internal/model"
)

// calibration sets how strongly Landmarks read. Geometry is shared by all of
// them; only these values differ.
type calibration struct {
	throw   float64 // vertical offset across a Fault, px; must be positive
	shear   float64 // half-width of the crushed zone beside a Fault, 0 for none
	dome    float64 // arch of the Strata under a Volcano, px
	cone    float64 // height of the Volcano above that arch, px
	caldera float64 // crater radius, px
	bowl    float64 // crater depth, px; less than cone
	smoke   smokeStyle
	chamber float64 // Magma chamber size, 1 is 27×15 px
	dike    float64 // half-width of the lava core at the crater, px
	sills   int     // side intrusions off the conduit
	flows   bool    // lava running down the flank
	relief  float64 // Fossil contrast against its Stratum, 0–1
	trees   int     // per Pine grove, at most 5
}

type smokeStyle int

const (
	smokeCurl smokeStyle = iota
	smokeWisps
	smokePlume
)

var calibrations = map[string]calibration{
	"survey":      {throw: 9, dome: 8, cone: 21, caldera: 7, bowl: 7, smoke: smokeWisps, chamber: 1, dike: 1.5, relief: .5, trees: 4},
	"illustrated": {throw: 13, shear: 4, dome: 11, cone: 27, caldera: 10, bowl: 10, smoke: smokePlume, chamber: 1.3, dike: 2.3, sills: 2, flows: true, relief: .7, trees: 5},
	"minimal":     {throw: 6, dome: 6, cone: 13, caldera: 8, bowl: 6, smoke: smokeCurl, chamber: .75, dike: 1.1, relief: .3, trees: 3},
}

// active is the one place to change the style.
var active = calibrations["illustrated"]

// Layers paint back to front. Strata go between sky and edifice, the
// groundline between surface and crater.
type layer int

const (
	sky layer = iota
	edifice
	underground
	surface
	crater
	layerCount
)

type box struct{ x0, y0, x1, y1 float64 }

type scene struct {
	*section
	theme
	ink    tones
	cal    calibration
	id     string
	layers [layerCount]strings.Builder
	taken  []box // ground that labels and Fossils must avoid
}

func (s *scene) add(l layer, kind model.LandmarkKind, format string, args ...any) {
	fmt.Fprintf(&s.layers[l], `<g class="diorama-%s">%s</g>`, kind, fmt.Sprintf(format, args...))
}

func (s *scene) reserve(x0, y0, x1, y1 float64) { s.taken = append(s.taken, box{x0, y0, x1, y1}) }

func (s *scene) clear(x0, y0, x1, y1 float64) bool {
	for _, b := range s.taken {
		if x0 < b.x1 && x1 > b.x0 && y0 < b.y1 && y1 > b.y0 {
			return false
		}
	}
	if s.fault != nil {
		a, b := s.fault.plane(y0), s.fault.plane(y1)
		if x0 < max(a, b)+5 && x1 > min(a, b)-5 {
			return false
		}
	}
	return true
}

func (s *scene) center(l model.Landmark) float64 { return s.knots[l.Column+1] }

// deform turns Landmarks that move rock into geometry before anything is drawn.
func (s *scene) deform(p model.ChartPlan) {
	var swells []swell
	faultX, throw := 0., 0.
	for _, l := range p.Landmarks {
		x := s.center(l)
		switch l.Kind {
		case model.LandmarkVolcano:
			size := .78 + .3*p.Columns[l.Column].ChurnIntensity
			swells = append(swells, swell{
				x: x, dome: s.cal.dome * size, domeW: min(.5*s.step, 56),
				cone: s.cal.cone * size, coneW: min(.4*s.step, 38*size),
				craterR: s.cal.caldera * size, craterD: s.cal.bowl * size, lean: -.09 * s.cal.cone * size,
			})
		case model.LandmarkFault:
			// Past the foot of a Volcano on the same Column.
			faultX, throw = x+min(.42*s.step, 46), s.cal.throw
		}
	}
	s.place(swells, faultX, throw)
}

func (s *scene) swellAt(x float64) swell {
	for _, w := range s.swells {
		if w.x == x {
			return w
		}
	}
	return swell{}
}

// along samples the ground from x0 to x1, offset downwards by dy.
func (s *scene) along(x0, x1, dy float64, n int) []point {
	ps := make([]point, n+1)
	for i := range ps {
		x := x0 + (x1-x0)*float64(i)/float64(n)
		ps[i] = point{x, s.ground(x) + dy}
	}
	return ps
}

func (s *scene) landmark(l model.Landmark, p model.ChartPlan) {
	x := s.center(l)
	switch l.Kind {
	case model.LandmarkVolcano:
		s.volcano(x)
	case model.LandmarkMagmaChamber:
		s.magmaChamber(x)
	case model.LandmarkFault:
		s.faultSeam()
	case model.LandmarkFossil:
		s.fossil(l, p)
	case model.LandmarkSurveyRig:
		s.surveyRig(x)
	case model.LandmarkCloud:
		s.cloud(x)
	case model.LandmarkPineGrove:
		s.pineGrove(x, l.Column)
	case model.LandmarkGlacier:
		s.glacier(x)
	}
}

// rough is a fixed run of chips that keeps broken rock irregular.
var rough = [...]float64{.2, .9, .35, 1, .1, .7, .45, .85, .25, .6}

// hug is a point off px above the ground, along its normal.
func (s *scene) hug(x, off float64) point {
	p, a := s.surfacePointAndSlope(x)
	return point{p.x + off*math.Sin(a), p.y - off*math.Cos(a)}
}

// volcano cuts a cone open through its vent. From back to front: the far crater
// wall, the cone and its beds, the feeder, the lava lake, then the near lip.
func (s *scene) volcano(x float64) {
	w := s.swellAt(x)
	size := w.cone / s.cal.cone
	lipL, lipR := x-w.craterR, x+w.craterR
	floor := s.ground(x)
	const fill = .42 // share of the crater depth under lava
	level := floor - w.craterD*fill
	shore := w.craterR * math.Sqrt(fill)

	s.add(sky, model.LandmarkVolcano, "%s", s.craterWall(w, size, level, shore))
	s.add(edifice, model.LandmarkVolcano, "%s", s.cone(w, size))

	// Feeder neck. The primary Volcano's conduit paints over it.
	neck := func(share, pad float64) string {
		return s.vein(x, floor, floor+32*size, 1.2, func(u float64) float64 { return (pad + share*s.cal.dike) * (1 - u) })
	}
	s.add(underground, model.LandmarkVolcano, `<path d="%s" fill="%s" stroke="%s" stroke-width="1.3"/><path d="%s" fill="url(#%sheat)"/>`,
		neck(1, .65), s.lava, s.ink.dike, neck(.45, 0), s.id)

	var b strings.Builder
	silhouette := smooth("M", s.along(x-w.coneW, lipL, 0, 5), false) + smooth("L", s.along(lipL, lipR, 0, 6), false) + smooth("L", s.along(lipR, x+w.coneW, 0, 5), false)
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="url(#%sflank)" stroke-width="%g" stroke-linejoin="round"/>`, silhouette, s.id, s.groundWidth+.4)
	if s.cal.flows {
		b.WriteString(s.flow(x+shore*.5, lipR, lipR+(w.coneW-w.craterR)*.66, level, 3.8*size))
	}
	// The lake runs straight into the conduit. Cooled plates ride on it and the
	// gaps between them are the glowing fissures.
	afloat := func(u, v float64) point { return point{x + u*shore, level - v*size} }
	bowl := func(u float64) point { return point{x + u*w.craterR, s.ground(x+u*w.craterR) + .4} }
	throat := s.cal.dike
	fmt.Fprintf(&b, `<path d="%sZ" fill="url(#%smelt)"/><path d="`, poly("M",
		afloat(-1, 0), afloat(-.7, 1), afloat(-.3, 1.5), afloat(.2, 1.3), afloat(.65, 1.1), afloat(1, 0), bowl(.6), bowl(.3),
		point{x + throat, floor + 2.5}, point{x - throat, floor + 2.5}, bowl(-.3), bowl(-.6)), s.id)
	for _, plate := range [...][]point{
		{{-1.02, .1}, {-.78, 1}, {-.42, .9}, {-.5, -.3}, {-.8, -.7}},
		{{.4, 1.1}, {.8, .9}, {1.02, 0}, {.72, -.8}, {.48, -.1}},
		{{-.3, .5}, {.05, .9}, {.28, .2}, {.02, -.6}, {-.22, -.3}},
		{{-.25, 1.7}, {.1, 1.8}, {.3, 1.4}, {0, 1.2}},
	} {
		for i, p := range plate {
			plate[i] = afloat(p.x, p.y)
		}
		b.WriteString(poly("M", plate...) + "Z")
	}
	fmt.Fprintf(&b, `" fill="%s"/>`, blend(s.ink.dike, s.lava, .12))
	// A tongue buries the east lip.
	for i, side := range [...]float64{-1, 1} {
		if side > 0 && s.cal.flows {
			break
		}
		var face, root []point
		for j := range 6 {
			px := x + side*(w.craterR-.4-(w.craterR-shore)*float64(j)/5)
			face = append(face, s.hug(px, (.4+1.2*rough[j+3*i])*size))
			root = append(root, s.hug(px, -1.2))
		}
		slices.Reverse(root)
		fmt.Fprintf(&b, `<path d="%s%sZ" fill="%s"/>`, poly("M", face...), poly("L", root...), blend(s.ink.basalt, "#FFFFFF", .16))
	}
	s.add(crater, model.LandmarkVolcano, "%s", b.String())
	s.reserve(x-w.coneW*.7, 0, x+w.coneW*.7, floor+24)
	s.emission(x, level, w)
}

// craterWall is the far side of the crater, lit from the lake. It hangs below
// the bowl, where the Strata cover it.
func (s *scene) craterWall(w swell, size, level, shore float64) string {
	l, r := s.ground(w.x-w.craterR), s.ground(w.x+w.craterR)
	rim := func(u float64) float64 { return l + (r-l)*(u+1)/2 + 1.5*size*(1-u*u) }
	crest := []point{{w.x - w.craterR, l}}
	for i := range 9 {
		u := float64(i+1)/5 - 1
		crest = append(crest, point{w.x + u*w.craterR, rim(u) - (1.5*rough[i]-.6)*size})
	}
	crest = append(crest, point{w.x + w.craterR, r}, point{w.x + shore, level + 1.5*size}, point{w.x - shore, level + 1.5*size})
	var joints strings.Builder
	for i := range 6 {
		u := (float64(i)+rough[i]*.5)*.27 - .75
		y := rim(u) + size
		fmt.Fprintf(&joints, "M%.1f %.1fl%.1f %.1f", w.x+u*w.craterR, y, -u, max(0, level-y)*(.4+.4*rough[i+1]))
	}
	return fmt.Sprintf(`<path d="%sZ" fill="url(#%swall)"/><path d="%s" stroke="%s" stroke-width=".6" stroke-opacity=".8"/>`, poly("M", crest...), s.id, joints.String(), s.ink.dike)
}

// cone is the body above its buried foot, with ash beds that follow former
// surfaces of the same cone.
func (s *scene) cone(w swell, size float64) string {
	foot := func(x float64) float64 { return s.ground(x) + w.edifice(x) }
	// The groundline stroke covers the chords of this coarse outline.
	top := slices.Concat(s.along(w.x-w.coneW, w.x-w.craterR, 0, 5), s.along(w.x-w.craterR, w.x+w.craterR, 0, 4), s.along(w.x+w.craterR, w.x+w.coneW, 0, 5))
	var under []point
	for i := range 9 {
		u := 1 - float64(i)/4
		x := w.x + u*w.coneW
		under = append(under, point{x, foot(x) + 7*size*(1-u*u)*(1-u*u)})
	}
	var ash strings.Builder
	for _, share := range [...]float64{.71, .33} { // of the cone's height
		// A bed crops out in the crater, or meets the conduit below it.
		in := w.craterR * math.Sqrt(max(.1, 1-(1-share)*w.cone/w.craterD))
		out := w.craterR + (w.coneW-w.craterR)*.72
		for _, side := range [...]float64{-1, 1} {
			var bed []point
			for i := range 4 {
				x := w.x + side*(in+(out-in)*float64(i)/3)
				bed = append(bed, point{x, foot(x) - share*w.uncut(x)})
			}
			ash.WriteString(smooth("M", bed, false))
		}
	}
	return fmt.Sprintf(`<path d="%s%sZ" fill="url(#%scone)" stroke="%s" stroke-width=".7" stroke-opacity=".5"/><path d="%s" fill="none" stroke="%s" stroke-width="%.1f" stroke-opacity=".55"/><path d="%s%sZ" fill="url(#%sscoria)"/>`,
		poly("M", top...), smooth("L", under, false), s.id, s.ink.dike,
		ash.String(), blend(s.ink.basalt, s.fossilStroke, .5), 1.7*size,
		poly("M", top...), poly("L", under...), s.id)
}

// flow spills a tongue from the lake over the lip and down the flank. It thins
// and cools to a blunt toe at x1.
func (s *scene) flow(x0, lip, x1, level, thick float64) string {
	// The bed is the lake and then the ground. Its slope is read over a wide
	// span, so the tongue rounds the lip instead of folding over it.
	bed := func(x float64) float64 {
		if x < lip {
			return min(s.ground(x), level)
		}
		return s.ground(x)
	}
	at := func(u, off float64) point {
		x := x0 + (x1-x0)*u
		sin, cos := math.Sincos(math.Atan((bed(x+2.5) - bed(x-2.5)) / 5))
		return point{x + off*sin, bed(x) - off*cos}
	}
	const n = 7
	var top, under []point
	for i := range n + 1 {
		u := float64(i) / n
		h := thick * (1 - .6*u) * (.8 + .5*rough[i])
		if i == 0 || i == n {
			h *= .35
		}
		top, under = append(top, at(u, h*.6)), append(under, at(u, -h*.4))
	}
	slices.Reverse(under)
	var clinker strings.Builder
	for _, u := range [...]float64{.55, .72, .87} {
		p, q := at(u, thick*.12), at(u+.04, thick*.2)
		fmt.Fprintf(&clinker, "M%.1f %.1fL%.1f %.1f", p.x, p.y, q.x, q.y)
	}
	return fmt.Sprintf(`<path d="%s%sZ" fill="url(#%stongue)" stroke="%s" stroke-width=".9" stroke-linejoin="round"/><path d="%s" stroke="%s" stroke-width=".9" stroke-opacity=".7" stroke-linecap="round"/>`,
		smooth("M", top, false), smooth("L", under, false), s.id, s.ink.dike, clinker.String(), s.ink.dike)
}

// vein is a sheet of magma that wanders between two depths. half is its
// half-width at a share of the way down.
func (s *scene) vein(x, y0, y1, wander float64, half func(u float64) float64) string {
	var l, r []point
	n := max(4, int((y1-y0)/28))
	for i := range n + 1 {
		u := float64(i) / float64(n)
		y := y0 + (y1-y0)*u
		c := x + wander*math.Sin(u*9.5+.4)*math.Sin(u*math.Pi)
		h := half(u) * (1 + .2*math.Sin(u*23)*math.Sin(u*math.Pi))
		l, r = append(l, point{c - h, y}), append(r, point{c + h, y})
	}
	slices.Reverse(r)
	return smooth("M", l, false) + smooth("L", r, false) + "Z"
}

// emission draws smoke, scaled to the sky that is left above the crater.
func (s *scene) emission(x, y float64, w swell) {
	room := y - s.top - 5
	scale := min(1, room/44) * min(1.1, w.cone/s.cal.cone)
	at := func(px, py float64) (float64, float64) { return x + px*scale, y + py*scale }
	curl := func(width, opacity float64, ps ...float64) string {
		pts := make([]point, 0, len(ps)/2)
		for i := 0; i < len(ps); i += 2 {
			a, b := at(ps[i], ps[i+1])
			pts = append(pts, point{a, b})
		}
		return fmt.Sprintf(`<path d="%s" fill="none" stroke="%s" stroke-width="%g" stroke-opacity="%g" stroke-linecap="round"/>`, smooth("M", pts, false), s.smoke, width, opacity)
	}
	var b strings.Builder
	switch s.cal.smoke {
	case smokeCurl:
		b.WriteString(curl(1.1, .5, 0, 0, 3, -9, 0, -17, 5, -25, 11, -28, 15, -25, 13, -21, 9, -22))
	case smokeWisps:
		b.WriteString(curl(3.4, .2, 0, 0, 3, -10, 1, -18, 8, -27, 20, -33, 33, -35))
		b.WriteString(curl(2.2, .32, 1, 0, 5, -9, 4, -16, 11, -23, 21, -26))
		b.WriteString(curl(1.2, .5, -1, 0, 0, -8, -2, -14, 2, -22, 9, -29))
	case smokePlume:
		for _, c := range [][3]float64{{0, -4, 5}, {3, -11, 7}, {-1, -17, 6.5}, {9, -19, 9}, {17, -27, 11}, {7, -28, 8}, {28, -31, 12.5}, {41, -33, 10.5}} {
			a, d := at(c[0], c[1])
			fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="url(#%ssmoke)"/>`, a, d, c[2]*scale, s.id)
		}
	}
	s.add(sky, model.LandmarkVolcano, "%s", b.String())
}

// magmaChamber cuts a chamber and a dike through the Strata up to the crater floor.
func (s *scene) magmaChamber(x float64) {
	mouth := s.ground(x)
	height := s.bottom - mouth
	rx := min(27*s.cal.chamber, .27*s.step)
	ry := min(15*s.cal.chamber, .65*rx, .16*height)
	cy := s.bottom - ry*.8
	blob := func(scale float64, dx, dy float64) string {
		var ps []point
		for i, r := range [...]float64{1, .9, 1.04, .93, 1, .9, 1.06, .95, .97, 1.05} {
			a := float64(i) * math.Pi / 5
			ps = append(ps, point{x + dx + rx*scale*r*math.Cos(a), cy + dy + ry*scale*r*math.Sin(a)})
		}
		return smooth("M", ps, true)
	}
	conduit := func(half func(u float64) float64) string { return s.vein(x, mouth, cy, 3.4, half) }
	wall := func(u float64) float64 { return s.cal.dike * (1 + .9*u*u) }
	var b strings.Builder
	fmt.Fprintf(&b, `<ellipse cx="%.1f" cy="%.1f" rx="%.1f" ry="%.1f" fill="url(#%smagma)" opacity=".55"/>`, x, cy, rx*1.75, ry*2.3, s.id)
	for i := range s.cal.sills {
		y := mouth + height*(.42+.22*float64(i))
		side := 1 - 2*float64(i%2)
		fmt.Fprintf(&b, `<path d="M%.1f %.1fQ%.1f %.1f %.1f %.1fQ%.1f %.1f %.1f %.1fZ" fill="%s" stroke="%s" stroke-width="1.3"/>`,
			x, y-3, x+side*16, y-3.4, x+side*27, y-1, x+side*15, y+2.6, x, y+3, s.lava, s.ink.dike)
	}
	fmt.Fprintf(&b, `<path d="%s" fill="%s"/><path d="%s" fill="%s"/>`, blob(1.12, 0, 0), s.ink.dike, conduit(func(u float64) float64 { return wall(u) + 1.3 }), s.ink.dike)
	fmt.Fprintf(&b, `<path d="%s" fill="%s"/><path d="%s" fill="%s"/>`, blob(1, 0, 0), s.lava, conduit(wall), s.lava)
	fmt.Fprintf(&b, `<path d="%s" fill="url(#%sheat)"/>`, conduit(func(u float64) float64 { return wall(u) * (.45 + .17*math.Sin(u*37)) }), s.id)
	fmt.Fprintf(&b, `<path d="%s" fill="%s" opacity=".75"/>`, blob(.62, 1, 1.5), s.lavaGlow)
	if s.cal.sills > 0 {
		fmt.Fprintf(&b, `<path d="%s" fill="%s" opacity=".8"/>`, blob(.32, 2, 2), blend(s.lavaGlow, "#FFFFFF", .55))
	}
	s.add(underground, model.LandmarkMagmaChamber, "%s", b.String())
	side := s.cal.dike*2.5 + 6
	s.reserve(x-side, mouth, x+side, s.bottom)
	s.reserve(x-rx*1.15, cy-ry*1.2, x+rx*1.15, s.bottom)
	for i := range s.cal.sills {
		y := mouth + height*(.42+.22*float64(i))
		side := 1 - 2*float64(i%2)
		s.reserve(min(x, x+side*28), y-4, max(x, x+side*28), y+4)
	}
}

// faultSeam marks the plane that already offsets the Strata.
func (s *scene) faultSeam() {
	f := s.fault
	k := s.surface()
	y0 := min(s.on(k, f.cuts[k][0], west), s.on(k, f.cuts[k][1], east))
	at := func(y, off float64) point { return point{f.plane(y) + off, y} }
	a, z := at(y0, 0), at(s.bottom, 0)
	var b strings.Builder
	if s.cal.shear > 0 {
		c, d := at(y0+math.Abs(f.throw), -s.cal.shear), at(y0+math.Abs(f.throw), s.cal.shear)
		fmt.Fprintf(&b, `<path d="M%.1f %.1fL%.1f %.1fL%.1f %.1fL%.1f %.1fZ" fill="%s" fill-opacity=".28"/>`, d.x, d.y, z.x+s.cal.shear, z.y, z.x-s.cal.shear, z.y, c.x, c.y, s.ink.basalt)
		for y := y0 + math.Abs(f.throw) + 4; y < s.bottom-6; y += 9 {
			p, q := at(y, -s.cal.shear), at(y+5, s.cal.shear)
			fmt.Fprintf(&b, `<path d="M%.1f %.1fL%.1f %.1f" stroke="%s" stroke-width=".7" stroke-opacity=".5"/>`, p.x, p.y, q.x, q.y, s.ink.seam)
		}
	}
	// The pale edge keeps the seam visible where it crosses dark Strata.
	lip := at(y0+math.Abs(f.throw)+2, 1.1)
	fmt.Fprintf(&b, `<path d="M%.1f %.1fL%.1f %.1f" stroke="%s" stroke-width=".7" stroke-opacity=".45"/><path d="M%.1f %.1fL%.1f %.1f" stroke="%s" stroke-width="1.3" stroke-linecap="round"/>`, lip.x, lip.y, z.x+1.1, z.y, s.fossilStroke, a.x, a.y, z.x, z.y, s.ink.seam)
	// Half arrows on each block point the way it slipped.
	mid := y0 + math.Abs(f.throw) + (s.bottom-y0)*.3
	gap := 4.5 + s.cal.shear
	down := math.Copysign(1, f.throw)
	arrow := func(off, dir float64) {
		p, q := at(mid-6*dir, off), at(mid+6*dir, off)
		barb := math.Copysign(3, off)
		fmt.Fprintf(&b, `<path d="M%.1f %.1fL%.1f %.1fL%.1f %.1f" fill="none" stroke="%s" stroke-width=".9" stroke-linecap="round" stroke-linejoin="round"/>`, p.x, p.y, q.x, q.y, q.x+barb, q.y-4*dir, s.ink.seam)
	}
	arrow(gap, down)
	arrow(-gap, -down)
	s.add(underground, model.LandmarkFault, "%s", b.String())
}

// fossil etches a shell into Bedrock, flattened along the bedding until it fits.
// A Column with no Bedrock lines hosts it in the oldest Stratum it does have.
func (s *scene) fossil(l model.Landmark, p model.ChartPlan) {
	k := 0
	for k < len(p.Buckets)-1 && p.Columns[l.Column].Values[k] == 0 {
		k++
	}
	cx := s.center(l)
	want := cx - .24*s.step
	type fit struct{ x, y, angle, rx, ry float64 }
	var best fit
	score := -1.
	for dx := -.48 * s.step; dx <= .48*s.step; dx += 2 {
		f := s.seat(k, cx+dx, want)
		if f.ry <= 0 || !s.clear(f.x-f.rx-1.5, f.y-f.ry, f.x+f.rx+1.5, f.y+f.ry) {
			continue
		}
		if v := f.rx + 2*f.ry - .06*math.Abs(f.x-want); v > score {
			best, score = fit(f), v
		}
	}
	if score < 0 {
		best = fit(s.seat(k, cx, want))
		best.rx, best.ry = max(best.rx, .5), max(best.ry, .3)
	}
	host, ink := s.colors(k, len(p.Buckets))
	mineral, recess := s.fossilStroke, "#000000"
	if ink == darkInk {
		mineral, recess = s.ink.dike, "#FFFFFF"
	}
	shade, body, line := blend(host, recess, .4), blend(host, mineral, .08+.1*s.cal.relief), blend(host, mineral, .2+.7*s.cal.relief)
	scale := best.ry / 9
	stretch := best.rx / 9
	weight := min(.8, .3*best.ry)
	shell := "M0 0C1.5-2 4.2-.8 3.6 2C2.8 5.2-2.6 5.6-4.6 2C-6.8-2.4-3-7.6 2-7.4C7.2-7.2 9.4-1 7.4 4"
	outline := "M7.4 4C5.6 7.6 1.6 8.6-2 7.9C-6.4 7-9-2.8-5-6.4C-2-9.2 3.6-9 6.6-5.8C9.2-3 9 .9 7.4 4Z"
	ribs := "M-1.2-8L-.4-6.7M3-8L2.8-7.2M6.4-5.6L5-4.4M8.2-1.6L6.6-1.2M-5.4-5.4L-3.8-4.6M-7.1-1L-5.4-.8M-6 3.6L-4.4 2.4M-2.8 7.3L-1.8 4.6M2.4 7.8L1.2 4.7M5.6 6L3.2 3.4"
	if l.Trilobite {
		outline = "M-8.6 0C-8.6-5-5-7.4-1.6-6.6C3.4-6.2 8-3.6 8.8 0C8 3.6 3.4 6.2-1.6 6.6C-5 7.4-8.6 5-8.6 0Z"
		shell = "M-3.4-6.6C-1.8-3-1.8 3-3.4 6.6M-3-2.2C1-2.6 5-1.6 8.4 0C5 1.6 1 2.6-3 2.2"
		ribs = "M-.4-6.3C.6-3 .6 3-.4 6.3M2-5.8C3-2.6 3 2.6 2 5.8M4.4-4.8C5.2-2 5.2 2 4.4 4.8M6.6-3.2C7-1.4 7 1.4 6.6 3.2M-6-3.6L-5-2.4M-6 3.6L-5 2.4"
	}
	if best.ry < 4 {
		ribs = ""
	}
	s.add(underground, model.LandmarkFossil, `<g transform="translate(%.1f %.1f) rotate(%.1f) scale(%.3f %.3f)" fill="none" stroke-linecap="round"><path d="%s" fill="%s" transform="translate(-.7 -.8)"/><path d="%s" fill="%s"/><path d="%s%s" stroke="%s" stroke-width="%.2f"/></g>`,
		best.x, best.y, best.angle*180/math.Pi, stretch, scale, outline, shade, outline, body, shell, ribs, line, weight/math.Sqrt(scale*stretch))
	s.reserve(best.x-best.rx, best.y-best.ry, best.x+best.rx, best.y+best.ry)
}

// seat fits a shell of at most 9 px radius between horizons k and k+1 near x.
func (s *scene) seat(k int, x, want float64) (f struct{ x, y, angle, rx, ry float64 }) {
	top, floor := s.at(k+1, x), s.at(k, x)
	thick := floor - top
	margin := min(1.2, .12*thick) // room for the shadow and half a stroke
	f.x = x
	f.y = top + thick*.5
	if thick > 30 {
		f.y = floor - 15 // rest near the base of a thick bed
	}
	share := (floor - f.y) / max(thick, .01)
	slope := func(k int) float64 { return (s.at(k, x+2) - s.at(k, x-2)) / 4 }
	f.angle = math.Atan(slope(k+1)*share + slope(k)*(1-share))
	f.ry = min(9, thick/2-margin)
	f.rx = min(9, 2.2*f.ry)
	for range 60 {
		if f.ry <= 0 {
			break
		}
		fits := true
		sin, cos := math.Sincos(f.angle)
		for i := range 16 {
			v, u := math.Sincos(float64(i) * math.Pi / 8)
			px, py := f.x+u*f.rx*cos-v*f.ry*sin, f.y+u*f.rx*sin+v*f.ry*cos
			if py < s.at(k+1, px)+margin || py > s.at(k, px)-margin {
				fits = false
				break
			}
		}
		if fits {
			return f
		}
		f.rx, f.ry = f.rx*.94, f.ry*.94
	}
	return f
}

// surveyRig stands on two legs cut to the slope and drills to Bedrock.
func (s *scene) surveyRig(x float64) {
	const legs, height = 8., 25.
	l, _ := s.surfacePointAndSlope(x - legs)
	r, _ := s.surfacePointAndSlope(x + legs)
	apex := min(l.y, r.y) - height
	brace := func(f float64) string {
		y := func(p point) float64 { return p.y + (apex-p.y)*f }
		w := legs + (1.6-legs)*f
		return fmt.Sprintf("M%.1f %.1fL%.1f %.1f", x-w, y(l), x+w, y(r))
	}
	deck := s.ground(x)
	end := (s.at(1, x) + s.bottom) / 2
	var ticks strings.Builder
	for i, y := 1, deck+11; y < end-3; i, y = i+1, y+11 {
		w := 3.2
		if i%3 == 0 {
			w = 5.4
		}
		fmt.Fprintf(&ticks, "M%.1f %.1fh%.1f", x+1, y, w)
	}
	s.add(underground, model.LandmarkSurveyRig, `<path d="M%.1f %.1fV%.1f" stroke="%s" stroke-width="2"/><path d="M%.1f %.1fV%.1f" stroke="%s" stroke-width=".8"/><path d="%s" stroke="%s" stroke-width=".7" stroke-opacity=".7"/><path d="M%.1f %.1fl1.8 3.4 1.8-3.4Z" fill="%s"/>`,
		x, deck, end-3, s.ink.dike, x, deck, end-3, blend(s.fossilStroke, s.ink.dike, .35), ticks.String(), s.fossilStroke, x-1.8, end-3, s.accent)
	s.reserve(x-4, deck, x+9, s.bottom)
	s.add(surface, model.LandmarkSurveyRig, `<path d="M%.1f %.1fL%.1f %.1fH%.1fL%.1f %.1f" fill="none" stroke="%s" stroke-width="1.2" stroke-linejoin="round"/><path d="%s%s%s" stroke="%s" stroke-width=".8"/><path d="M%.1f %.1fV%.1f" stroke="%s" stroke-width="1"/><circle cx="%.1f" cy="%.1f" r="1.9" fill="%s"/>`,
		l.x, l.y+1, x-1.6, apex, x+1.6, r.x, r.y+1, s.text, brace(.22), brace(.48), brace(.74), s.text, x, apex, deck, s.accent, x, apex-1.5, s.accent)
}

func (s *scene) pineGrove(x float64, seed int) {
	spots := [...]struct{ dx, size float64 }{{-6, 1.1}, {7, .95}, {-16, .78}, {15, 1.12}, {24, .74}}
	mirror := 1 - 2*float64(seed%2)
	var b strings.Builder
	for i, p := range spots[:s.cal.trees] {
		tx := x + mirror*p.dx*min(1, s.step/80)
		root, angle := s.surfacePointAndSlope(tx)
		light, dark := s.treeLight, s.treeDark
		if i%2 == 1 {
			light, dark = blend(s.treeLight, s.treeDark, .45), blend(s.treeDark, "#000000", .12)
		}
		lift := min(4, 3.4*math.Abs(math.Tan(angle))) // keep the skirt off an uphill bank
		lean := angle * 180 / math.Pi * .12
		fmt.Fprintf(&b, `<g transform="translate(%.1f %.1f) rotate(%.1f) scale(%.2f)"><path d="M-.9 1.1L-.6 %.1fH.6L.9 1.1Z" fill="%s"/><g transform="translate(0 %.1f)"><path d="M0-18L3-12.4H1.9L4.4-7.6H2.8L5.6-2H-5.6L-2.8-7.6H-4.4L-1.9-12.4H-3Z" fill="%s"/><path d="M0-18L3-12.4H1.9L4.4-7.6H2.8L5.6-2H0Z" fill="%s"/></g></g>`,
			root.x, root.y, lean, p.size, -4-lift, s.ink.bark, -lift, dark, light)
	}
	s.add(surface, model.LandmarkPineGrove, "%s", b.String())
}

// glacier drapes ice over the ridge. Its underside is the ground itself.
func (s *scene) glacier(x float64) {
	w := min(.4*s.step, 42.)
	crest := [...]struct{ u, h float64 }{{-1, 0}, {-.78, 4.5}, {-.52, 13}, {-.3, 10}, {.02, 21}, {.26, 12.5}, {.46, 15}, {.74, 5}, {1, 0}}
	pt := func(u, h float64) point {
		px := min(max(x+u*w, s.left), s.right)
		return point{px, s.ground(px) - h}
	}
	under := s.along(pt(1, 0).x, pt(-1, 0).x, 0, 10)
	var top []point
	for _, c := range crest {
		top = append(top, pt(c.u, c.h))
	}
	outline := poly("M", top...) + smooth("L", under, false) + "Z"
	facet := func(color string, opacity float64, ps ...point) string {
		return fmt.Sprintf(`<path d="%sZ" fill="%s" fill-opacity="%g"/>`, poly("M", ps...), color, opacity)
	}
	body := fmt.Sprintf(`<path d="%s" fill="%s"/>`, outline, s.ice)
	body += facet(s.ink.iceLight, .95, pt(-.52, 13), pt(-.3, 10), pt(-.42, 5), pt(-.66, 3), pt(-.78, 4.5))
	body += facet(s.ink.iceLight, .95, pt(.02, 21), pt(-.3, 10), pt(-.2, 5), pt(-.04, 9), pt(.08, 5.5))
	body += facet(s.ink.iceShade, .55, pt(.02, 21), pt(.26, 12.5), pt(.3, 0), pt(.12, 0), pt(.08, 5.5))
	body += facet(s.ink.iceLight, .7, pt(.46, 15), pt(.26, 12.5), pt(.34, 6), pt(.48, 8))
	body += facet(s.ink.iceShade, .45, pt(.46, 15), pt(.74, 5), pt(.7, 0), pt(.54, 0), pt(.48, 8))
	body += facet(s.ink.iceShade, .35, pt(-.3, 10), pt(-.2, 5), pt(-.24, 0), pt(-.4, 0), pt(-.42, 5))
	body += fmt.Sprintf(`<path d="%s" fill="none" stroke="%s" stroke-width=".8" stroke-linejoin="round"/>`, outline, s.ink.iceShade)
	s.add(surface, model.LandmarkGlacier, "%s", body)
	// Frost over the groundline keeps the ice and the ridge in one piece.
	s.add(crater, model.LandmarkGlacier, `<path d="%s" fill="none" stroke="%s" stroke-width="%g" stroke-linecap="round"/>`, smooth("M", s.along(pt(-.95, 0).x, pt(.95, 0).x, 0, 10), false), s.ink.iceShade, s.groundWidth)
}

func (s *scene) cloud(x float64) {
	y := max(s.ground(x)-56, s.top+52) // below the legend pill
	puff := "M-17 0C-21-.2-21.5-6-16.5-6.6C-16.5-11.6-9.5-13.4-7-9.6C-4.6-16 5.4-16 7.4-9.4C11-12 16-9.6 15.4-5.4C20-5.4 20.4-.2 16.4 0Z"
	s.add(sky, model.LandmarkCloud, `<g fill="url(#%scloud)" stroke="%s" stroke-width=".7" stroke-opacity=".5"><path d="%s" transform="translate(%.1f %.1f)"/><path d="%s" transform="translate(%.1f %.1f) scale(.55)" opacity=".75"/></g>`,
		s.id, s.border, puff, x-5, y, puff, x+25, y-9)
}
