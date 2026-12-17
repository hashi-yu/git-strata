package svgrender

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/hashi-yu/git-strata/internal/model"
)

// The projection turns the block 30° and looks down 22°. One unit along X (the
// Modules) moves (xx, xy) on screen, one unit into depth moves (zx, zy).
var (
	xx, xy = math.Cos(math.Pi / 6), math.Sin(math.Pi/6) * math.Sin(22*math.Pi/180)
	zx, zy = math.Sin(math.Pi / 6), -math.Cos(math.Pi/6) * math.Sin(22*math.Pi/180)
)

const (
	plinthHeight = 9.0
	faultThrow   = 14.0
	coneHeight   = 34.0
	facetRows    = 4 // facets per grid row
)

type point struct{ x, y float64 }

// vertex is a terrain position: along the Modules, into depth, up.
type vertex struct{ x, z, y float64 }

// num prints one decimal in the fewest bytes.
func num(v float64) string {
	s := strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0")
	switch {
	case s == "-0":
		return "0"
	case strings.HasPrefix(s, "0."):
		return s[1:]
	case strings.HasPrefix(s, "-0."):
		return "-" + s[2:]
	}
	return s
}

// path writes relative steps, which keeps thousands of facets small.
func path(ps []point, closed bool) string {
	var b strings.Builder
	pair := func(x, y float64) {
		b.WriteString(num(x))
		if n := num(y); n[0] == '-' {
			b.WriteString(n)
		} else {
			b.WriteString(" " + n)
		}
	}
	var last point
	steps := 0
	for i, p := range ps {
		p = point{math.Round(p.x*10) / 10, math.Round(p.y*10) / 10}
		switch {
		case i == 0:
			b.WriteByte('M')
			pair(p.x, p.y)
		case p == last:
			continue
		default:
			if steps++; steps == 1 {
				b.WriteByte('l')
			} else if n := num(p.x - last.x); n[0] != '-' {
				b.WriteByte(' ')
			}
			pair(p.x-last.x, p.y-last.y)
		}
		last = p
	}
	if closed {
		b.WriteByte('z')
	}
	return b.String()
}

// pen joins consecutive facets of one colour into a single path.
type pen struct {
	out    strings.Builder
	color  string
	facets strings.Builder
	ground bool // half-unit integer coordinates inside the terrain group
}

func (p *pen) flush() {
	if p.facets.Len() > 0 {
		attr := fmt.Sprintf(`fill="%s" stroke="%s"`, p.color, p.color)
		if p.ground {
			attr = fmt.Sprintf(`color="%s"`, p.color)
		}
		fmt.Fprintf(&p.out, `<path %s d="%s"/>`, attr, p.facets.String())
	}
	p.facets.Reset()
	p.color = ""
}

func (p *pen) face(color string, ps ...point) {
	if color != p.color {
		p.flush()
		p.color = color
	}
	if p.ground {
		for i := range ps {
			ps[i] = point{math.Round(ps[i].x * 2), math.Round(ps[i].y * 2)}
		}
	}
	p.facets.WriteString(path(ps, true))
}

func (p *pen) write(format string, args ...any) {
	p.flush()
	fmt.Fprintf(&p.out, format, args...)
}

func (p *pen) openGround() {
	p.write(`<g transform="scale(.5)" fill="currentColor" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round">`)
	p.ground = true
}

func (p *pen) closeGround() {
	p.write(`</g>`)
	p.ground = false
}

// object stands on the terrain. It is drawn with its strip of facets, so nearer
// ground hides it.
type object struct {
	x    float64
	draw func()
}

type scene struct {
	pen
	p    model.ChartPlan
	t    theme
	m    mood
	id   string
	seed uint64
	rng  *rand.Rand

	length, depth    float64 // of the block along X and into depth
	cellW, cellD     float64
	summit, floor    float64 // surface heights in px
	heights          [][]float64
	nx, nz           int // facets along X and into depth
	facetW, facetD   float64
	mesh             [][]float64
	drop             []float64 // per Column; only a Fault drops its block
	colors           []string  // per Stratum
	cold             [][]float64
	objects          [][]object
	sun              span // sky range that clouds leave free
	busy             []clearing
	blocked          []span // wall ranges taken by Landmarks, for text placement
	ox, oy           float64
	top, legend, end float64
}

type span struct{ from, to float64 }

type clearing struct{ x, z, radius float64 }

// ceiling maps total lines to the summit height. One curve serves every
// repository, so a large one always stands taller.
func ceiling(lines int) float64 {
	curve := []point{{2, 46}, {3, 69}, {3.7, 88}, {4.3, 106}, {5, 132}, {6, 162}, {7, 188}}
	x := math.Log10(float64(max(100, lines)))
	for i := 1; i < len(curve); i++ {
		a, b := curve[i-1], curve[i]
		if x <= b.x {
			return a.y + (b.y-a.y)*(x-a.x)/(b.x-a.x)
		}
	}
	return curve[len(curve)-1].y
}

// noise is a repeatable value in [0, 1) that belongs to this repository.
func (s *scene) noise(a, b, salt int) float64 {
	h := s.seed ^ uint64(a+1)*0x9E3779B97F4A7C15 ^ uint64(b+1)*0xC2B2AE3D27D4EB4F ^ uint64(salt+1)*0x165667B19E3779F9
	h = (h ^ h>>30) * 0xBF58476D1CE4E5B9
	h = (h ^ h>>27) * 0x94D049BB133111EB
	return float64((h^h>>31)>>11) / (1 << 53)
}

// relief shapes the ground between cells: how deep valleys cut and how rough rock is.
var relief = map[model.Biome]struct{ carve, rough float64 }{
	model.BiomeVolcanic:  {.22, .05},
	model.BiomeTemperate: {.12, .035},
	model.BiomeAlpine:    {.34, .085},
	model.BiomeArid:      {0, .012},
	model.BiomeMeadow:    {.04, .015},
}

// layout sizes the block and builds the terrain mesh.
func (s *scene) layout() {
	cols := len(s.p.Grid)
	scale := 1.0
	if s.p.TotalLines <= 20_000 {
		scale = .87
	}
	s.length, s.depth = 632*scale, 330*scale
	s.cellW, s.cellD = s.length/float64(cols), s.depth/model.GridDepth
	s.summit = ceiling(s.p.TotalLines)
	switch s.p.Biome {
	case model.BiomeMeadow:
		s.floor = .46 * s.summit
	case model.BiomeArid:
		s.floor = .36 * s.summit
	default:
		s.floor = max(15, .17*s.summit)
	}
	s.heights = s.grid(func(c model.TerrainCell) float64 { return s.floor + (s.summit-s.floor)*c.Height })
	s.drop = make([]float64, cols)
	for _, l := range s.p.Find(model.LandmarkFault) {
		s.drop[l.Column] = faultThrow
	}
	s.cold = s.grid(func(model.TerrainCell) float64 { return 0 })
	for _, l := range s.p.Find(model.LandmarkGlacier) {
		s.cold[l.Column][l.Row] = 1
	}
	for _, b := range s.p.Strata {
		s.colors = append(s.colors, s.t.bandColor(b))
	}

	s.nx, s.nz = cols*max(3, int(math.Round(34/float64(cols)))), model.GridDepth*facetRows
	s.facetW, s.facetD = s.length/float64(s.nx), s.depth/float64(s.nz)
	s.objects = make([][]object, s.nz)
	crest := 0.0
	s.mesh = make([][]float64, s.nx+1)
	for i := range s.mesh {
		s.mesh[i] = make([]float64, s.nz+1)
		for j := range s.mesh[i] {
			h := s.shape(i, j)
			s.mesh[i][j] = h
			crest = max(crest, h-float64(i)*s.facetW*xy-float64(j)*s.facetD*zy)
		}
	}
	for _, l := range s.p.Find(model.LandmarkVolcano) {
		x, z := s.vent(l)
		crest = max(crest, s.height(x, z)+coneHeight-x*xy-z*zy)
	}

	s.top = 62
	margin, sky := (viewWidth-88-s.length*xx-s.depth*zx)/2, 150.0
	if scale < 1 {
		sky = 60
	} else {
		margin *= .55
	}
	s.ox = 58 + margin
	s.oy = s.top + max(40+crest, 78+sky)
	s.legend = s.oy + s.length*xy + plinthHeight + s.drop[cols-1] + 38
	s.end = math.Round(s.legend + 50)
	if s.p.Ribbons != model.RibbonNone {
		s.end += 11
	}
}

// grid maps every cell to a number.
func (s *scene) grid(value func(model.TerrainCell) float64) [][]float64 {
	out := make([][]float64, len(s.p.Grid))
	for x, rows := range s.p.Grid {
		for _, c := range rows {
			out[x] = append(out[x], value(c))
		}
	}
	return out
}

// between finds the two cells around v and how far v lies from the first to the second.
func between(v float64, n int) (a, b int, t float64) {
	v = min(float64(n-1), max(0, v-.5))
	a = min(int(v), n-1)
	return a, min(a+1, n-1), v - float64(a)
}

func (s *scene) ease(t float64) float64 {
	switch s.p.Biome {
	case model.BiomeArid: // flat mesas with steep cliffs
		return min(1, max(0, (t-.5)*4.6+.5))
	case model.BiomeAlpine: // sharp ridges
		return t
	}
	return t * t * (3 - 2*t)
}

// blend interpolates a per-cell value at a terrain position.
func (s *scene) blend(x, z float64, value func(x, z int) float64) float64 {
	a, b, t := between(x/s.cellW, len(s.p.Grid))
	c, d, u := between(z/s.cellD, model.GridDepth)
	t, u = s.ease(t), s.ease(u)
	return (value(a, c)*(1-t)+value(b, c)*t)*(1-u) + (value(a, d)*(1-t)+value(b, d)*t)*u
}

func (s *scene) field(g [][]float64, x, z float64) float64 {
	return s.blend(x, z, func(i, j int) float64 { return g[i][j] })
}

// shape gives a mesh vertex its height. Cell centres keep the data height; the
// carving and roughness between them are scenery.
func (s *scene) shape(i, j int) float64 {
	x, z := float64(i)*s.facetW, float64(j)*s.facetD
	h := s.field(s.heights, x, z)
	_, _, t := between(x/s.cellW, len(s.p.Grid))
	_, _, u := between(z/s.cellD, model.GridDepth)
	sq := func(v float64) float64 { return v * v }
	valley := 1 - (1-sq(math.Sin(math.Pi*t)))*(1-sq(math.Sin(math.Pi*u)))
	r := relief[s.p.Biome]
	h -= r.carve * (h - s.floor*.6) * valley
	rough := 0.0
	if valley > .01 {
		rough = (2*s.noise(i, j, 3) - 1) * (valley*.8 + .2)
	}
	low := 6.0
	if s.p.Biome == model.BiomeMeadow {
		low = s.floor
	}
	return max(low, h+r.rough*rough*(s.summit*.5+h))
}

// height samples the mesh.
func (s *scene) height(x, z float64) float64 {
	x, z = min(s.length, max(0, x)), min(s.depth, max(0, z))
	i, j := min(s.nx-1, int(x/s.facetW)), min(s.nz-1, int(z/s.facetD))
	t, u := x/s.facetW-float64(i), z/s.facetD-float64(j)
	return (s.mesh[i][j]*(1-t)+s.mesh[i+1][j]*t)*(1-u) + (s.mesh[i][j+1]*(1-t)+s.mesh[i+1][j+1]*t)*u
}

// elevation is the height at a position as 0..1 between floor and summit.
func (s *scene) elevation(h float64) float64 { return (h - s.floor) / (s.summit - s.floor + 1) }

// horizon is the height of the lower edge of Stratum k.
func (s *scene) horizon(k int, x, z float64) float64 {
	return s.height(x, z) * s.blend(x, z, func(i, j int) float64 { return s.p.Grid[i][j].Horizons[k] })
}

func (s *scene) column(x float64) int { return min(len(s.p.Grid)-1, max(0, int(x/s.cellW))) }

func (s *scene) center(column int) float64 { return (float64(column) + .5) * s.cellW }

// at projects a position, lowered by drop px.
func (s *scene) at(x, z, y, drop float64) point {
	return point{s.ox + x*xx + z*zx, s.oy + x*xy + z*zy - y + drop}
}

func (s *scene) project(v vertex, drop float64) point { return s.at(v.x, v.z, v.y, drop) }

// surfacePoint projects the ground at (x, z), including a Fault's drop.
func (s *scene) surfacePoint(x, z float64) point {
	return s.at(x, z, s.height(x, z), s.drop[s.column(x)])
}

// frontPlane and sidePlane are the two cutaway walls. Wall coordinates run
// along the wall and up as negative y.
func (s *scene) frontPlane() string {
	return fmt.Sprintf("matrix(%.4f %.4f 0 1 %.1f %.1f)", xx, xy, s.ox, s.oy)
}

func (s *scene) sidePlane() string {
	o := s.at(s.length, 0, 0, 0)
	return fmt.Sprintf("matrix(%.4f %.4f 0 1 %.1f %.1f)", zx, zy, o.x, o.y)
}

func (s *scene) put(x, z float64, draw func()) {
	j := min(s.nz-1, max(0, int(z/s.facetD)))
	s.objects[j] = append(s.objects[j], object{x, draw})
}

// terrain paints the ground from back to front.
func (s *scene) terrain() {
	s.openGround()
	perCell := s.nx / len(s.p.Grid)
	for j := s.nz - 1; j >= 0; j-- {
		for i := range s.nx {
			c := i / perCell
			if i%perCell == 0 && c > 0 && s.drop[c] > s.drop[c-1] {
				s.scarp(i, j, s.drop[c])
			}
			s.facet(i, j, s.drop[c])
		}
		slices.SortStableFunc(s.objects[j], func(a, b object) int { return cmp.Compare(a.x, b.x) })
		for _, o := range s.objects[j] {
			o.draw()
		}
	}
	s.closeGround()
}

// scarp shows the Strata of the standing block across a Fault's drop.
func (s *scene) scarp(i, j int, drop float64) {
	x, z0, z1 := float64(i)*s.facetW, float64(j)*s.facetD, float64(j+1)*s.facetD
	h0, h1 := s.height(x, z0), s.height(x, z1)
	for k, color := range s.colors {
		a0, b0 := max(s.horizon(k, x, z0), h0-drop), max(s.horizon(k+1, x, z0), h0-drop)
		a1, b1 := max(s.horizon(k, x, z1), h1-drop), max(s.horizon(k+1, x, z1), h1-drop)
		if max(b0-a0, b1-a1) > .3 {
			s.face(shade(color, .62), s.at(x, z0, a0, 0), s.at(x, z1, a1, 0), s.at(x, z1, b1, 0), s.at(x, z0, b0, 0))
		}
	}
}

func (s *scene) facet(i, j int, drop float64) {
	v := func(i, j int) vertex { return vertex{float64(i) * s.facetW, float64(j) * s.facetD, s.mesh[i][j]} }
	a, b, c, d := v(i, j), v(i+1, j), v(i+1, j+1), v(i, j+1)
	tris := [2][3]vertex{{a, b, c}, {a, c, d}}
	if (i+j)%2 == 1 {
		tris = [2][3]vertex{{a, b, d}, {b, c, d}}
	}
	var flat [2][]point
	var seen [2]bool
	var tone [2]string
	for n, t := range tris {
		for _, p := range t {
			flat[n] = append(flat[n], s.project(p, drop))
		}
		q := flat[n]
		seen[n] = (q[1].x-q[0].x)*(q[2].y-q[0].y)-(q[1].y-q[0].y)*(q[2].x-q[0].x) < 0
		tone[n] = s.ground(t)
	}
	low, high := min(a.y, b.y, c.y, d.y), max(a.y, b.y, c.y, d.y)
	if s.p.Biome == model.BiomeArid && high-low > 7 && (seen[0] || seen[1]) {
		s.cliff(a, b, c, d, drop)
		return
	}
	if seen[0] && seen[1] && tone[0] == tone[1] {
		s.face(tone[0], s.project(a, drop), s.project(b, drop), s.project(c, drop), s.project(d, drop))
		return
	}
	for n := range tris {
		if seen[n] {
			s.face(tone[n], flat[n]...)
		}
	}
}

// cliff draws bedded rock on the steep side of a mesa.
func (s *scene) cliff(a, b, c, d vertex, drop float64) {
	along := math.Abs(a.y-d.y)+math.Abs(b.y-c.y) > math.Abs(a.y-b.y)+math.Abs(d.y-c.y)
	left, right, light := [2]vertex{a, b}, [2]vertex{d, c}, .74
	if along {
		left, right, light = [2]vertex{a, d}, [2]vertex{b, c}, 1
	}
	lerp := func(e [2]vertex, t float64) point {
		return s.project(vertex{e[0].x + (e[1].x-e[0].x)*t, e[0].z + (e[1].z-e[0].z)*t, e[0].y + (e[1].y-e[0].y)*t}, drop)
	}
	for n, f := range []float64{.92, .74, 1.06, .82, 1} {
		t := float64(n) / 5
		s.face(shade(s.m.ground.rock, f*light), lerp(left, t), lerp(right, t), lerp(right, t+.2), lerp(left, t+.2))
	}
}

// bedding textures, one per era. They are drawn, not measured.
var bedding = [model.EraCount]string{
	model.EraPrecambrian:    `<path d="M0 6l8-2 7 4 11-2M8 4l-3 10M15 8l3 6" stroke="#fff" stroke-opacity=".11"/>`,
	model.EraMetamorphic:    `<path d="M0 4q6-3 13 0t13 0M0 10q6 3 13 0t13 0" stroke-opacity=".3"/>`,
	model.EraMidShale:       `<path d="M1 3h8M14 7h9M5 11h6" stroke-opacity=".26"/>`,
	model.EraSedimentary:    `<path d="M0 4h9M13 9h11" stroke-opacity=".16"/>`,
	model.EraYoungSandstone: `<path d="M3 3h.1M10 7h.1M17 2h.1M22 10h.1M6 12h.1" stroke-width="1.5" stroke-linecap="round" stroke-opacity=".22"/>`,
	model.EraTopsoil:        `<path d="M3 4q2 1.5 1 4M15 9q-2 1-2 3M20 3h.1M9 11h.1M23 8h.1" stroke-opacity=".3"/>`,
}

func (s *scene) walls() {
	last := s.drop[len(s.drop)-1]
	s.write(`<g transform="%s">`, s.sidePlane())
	var zs []float64
	for j := range s.nz + 1 {
		zs = append(zs, float64(j)*s.facetD)
	}
	s.wall(zs, last, .8, func(k int, z float64) float64 { return s.horizon(k, s.length, z) })
	s.write(`</g>`)

	s.write(`<g transform="%s">`, s.frontPlane())
	perCell := s.nx / len(s.p.Grid)
	for from := 0; from < len(s.drop); {
		to := from + 1
		for to < len(s.drop) && s.drop[to] == s.drop[from] {
			to++
		}
		var xs []float64
		for i := from * perCell; i <= to*perCell; i++ {
			xs = append(xs, float64(i)*s.facetW)
		}
		s.wall(xs, s.drop[from], 1, func(k int, x float64) float64 { return s.horizon(k, x, 0) })
		from = to
	}
	s.write(`</g>`)
}

// wall draws the Strata under one stretch of the surface.
func (s *scene) wall(xs []float64, drop, light float64, horizon func(k int, x float64) float64) {
	n := len(s.colors)
	lines := make([][]point, n+1)
	for k := range lines {
		for _, x := range xs {
			lines[k] = append(lines[k], point{x, drop - horizon(k, x)})
		}
	}
	ring := func(lower, upper []point) string {
		back := slices.Clone(upper)
		slices.Reverse(back)
		return path(slices.Concat(lower, back), true)
	}
	a, b := xs[0], xs[len(xs)-1]
	s.write(`<path fill="%s" d="%s"/>`, shade(s.t.plinth, light), path([]point{{a, drop}, {b, drop}, {b, drop + plinthHeight}, {a, drop + plinthHeight}}, true))
	for k, color := range s.colors {
		if s.thickest(lines, k) >= .25 {
			color = shade(color, light)
			s.write(`<path fill="%s" stroke="%s" stroke-width=".6" d="%s"/>`, color, color, ring(lines[k], lines[k+1]))
		}
	}
	var grain, bed, contacts strings.Builder
	for first := 0; first < n; {
		next := first + s.p.Strata[first].Of
		if !s.p.Strata[first].Ribbon {
			s.write(`<path fill="url(#%sera%d)" d="%s"/>`, s.id, s.p.Strata[first].Era, ring(lines[first], lines[next]))
			first = next
			continue
		}
		for k := first; k < next; k++ { // faint bedding inside a Ribbon, not data
			parts := 1
			if thick := s.thickest(lines, k); thick > 13 {
				parts = 3
			} else if thick > 6 {
				parts = 2
			}
			for q := 1; q < parts; q++ {
				var ps []point
				for i, p := range lines[k] {
					ps = append(ps, point{p.x, p.y + (lines[k+1][i].y-p.y)*float64(q)/float64(parts) + .5*math.Sin(p.x*.11+float64(k*2+q))})
				}
				bed.WriteString(path(ps, false))
			}
			if (next-1-k)%2 == 1 {
				grain.WriteString(ring(lines[k], lines[k+1]))
			}
		}
		first = next
	}
	if grain.Len() > 0 {
		s.write(`<path fill="url(#%sgrain)" d="%s"/>`, s.id, grain.String())
	}
	if bed.Len() > 0 {
		s.write(`<path fill="none" stroke="#3A2A10" stroke-opacity=".3" stroke-width=".5" stroke-dasharray="14 4 5 6 22 5" d="%s"/>`, bed.String())
	}
	for k := 1; k < n; k++ {
		contacts.WriteString(s.contact(lines[k-1], lines[k]))
	}
	ink, opacity := "#000", s.t.contact
	if s.p.Ribbons != model.RibbonNone {
		ink, opacity = "#2A1D08", max(.42, opacity)
	}
	if contacts.Len() > 0 {
		s.write(`<path fill="none" stroke="%s" stroke-opacity="%.2f" stroke-width=".7" d="%s"/>`, ink, opacity, contacts.String())
	}
	width := 2.4
	if s.p.Biome == model.BiomeMeadow || s.p.Biome == model.BiomeTemperate {
		width = 3
	}
	s.write(`<path fill="none" stroke="%s" stroke-width="%.1f" stroke-linejoin="round" d="%s"/>`, shade(s.m.crust, .25+.75*light), width, path(lines[n], false))
}

func (s *scene) thickest(lines [][]point, k int) float64 {
	thick := 0.0
	for i, p := range lines[k] {
		thick = max(thick, p.y-lines[k+1][i].y)
	}
	return thick
}

// contact draws the line between two Strata, except where the lower one has pinched out.
func (s *scene) contact(lower, line []point) string {
	var b strings.Builder
	var run []point
	end := func() {
		if len(run) > 1 {
			b.WriteString(path(run, false))
		}
		run = nil
	}
	for i := range line {
		thick := 0.0
		for q := max(0, i-1); q <= min(len(line)-1, i+1); q++ {
			thick = max(thick, lower[q].y-line[q].y)
		}
		if thick >= .8 {
			run = append(run, line[i])
		} else {
			end()
		}
	}
	end()
	return b.String()
}
