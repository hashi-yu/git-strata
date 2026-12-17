package svgrender

import (
	"fmt"
	"math"
	"strings"

	"github.com/hashi-yu/git-strata/internal/model"
)

// light is the direction of the sun for facet shading.
var light = vertex{x: -.42, y: .80, z: -.43}

// ground colours one facet by Biome, height, slope and light.
func (s *scene) ground(t [3]vertex) string {
	a, b, c := t[0], t[1], t[2]
	u, v := vertex{b.x - a.x, b.z - a.z, b.y - a.y}, vertex{c.x - a.x, c.z - a.z, c.y - a.y}
	n := vertex{x: u.y*v.z - u.z*v.y, y: u.z*v.x - u.x*v.z, z: u.x*v.y - u.y*v.x}
	size := math.Sqrt(n.x*n.x + n.y*n.y + n.z*n.z)
	if n.y < 0 {
		size = -size
	}
	n = vertex{x: n.x / size, y: n.y / size, z: n.z / size}
	lit := 1 + (n.x*light.x+n.y*light.y+n.z*light.z-light.y)*.8
	lit = math.Round(lit/.07) * .07
	x, z, e := (a.x+b.x+c.x)/3, (a.z+b.z+c.z)/3, s.elevation((a.y+b.y+c.y)/3)
	// step keeps the palette small so neighbouring facets share a path.
	step := func(f float64, steps float64) string {
		return mix(s.m.ground.low, s.m.ground.high, math.Round(min(1, max(0, f))*steps)/steps)
	}
	ragged := func(salt int) float64 { return s.noise(int(x), int(z), salt) }
	g := s.m.ground
	var color string
	switch s.p.Biome {
	case model.BiomeVolcanic:
		heat := s.blend(x, z, func(i, j int) float64 { return s.p.Grid[i][j].Heat })
		color = step(.95*math.Sqrt(heat)+.35*e+.05, 5)
	case model.BiomeTemperate:
		color = step(1.5*e, 4)
	case model.BiomeAlpine:
		color = g.high
		if e < s.snowline()+.16*ragged(4) {
			color = g.low
		}
		if s.field(s.cold, x, z) > .6 && e < .5 {
			color = g.ice
		}
		if n.y < .6 && (e < .5+.15*ragged(5) || lit < .72) {
			color = g.rock
		}
	case model.BiomeArid:
		color = g.low
		if n.y <= .8 {
			color = g.rock
		}
	default:
		color = step(e, 3)
	}
	if n.y < .45 && (s.p.Biome == model.BiomeVolcanic || s.p.Biome == model.BiomeTemperate) {
		color = g.rock
	}
	return shade(color, max(.55, min(1.22, lit)))
}

// snowline differs a little between mountains.
func (s *scene) snowline() float64 { return .14 + .14*s.noise(0, 0, 6) }

func stop(offset float64, color string, opacity float64) string {
	if opacity == 1 {
		return fmt.Sprintf(`<stop offset="%.2f" stop-color="%s"/>`, offset, color)
	}
	return fmt.Sprintf(`<stop offset="%.2f" stop-color="%s" stop-opacity="%.2f"/>`, offset, color, opacity)
}

// horizonY is where the sky meets the backdrop.
func (s *scene) horizonY() float64 { return s.oy + s.length*xy*.35 - s.depth*.18 }

// backdropDefs holds the gradients behind the block.
func (s *scene) backdropDefs() string {
	h := (s.horizonY() - s.top) / (s.legend - s.top)
	sky := s.m.sky
	// Some repositories get a warm or rosy horizon.
	if tint := s.noise(1, 0, 7); !s.t.night && s.p.Biome != model.BiomeVolcanic && s.p.Biome != model.BiomeArid {
		if tint > .66 {
			sky[2] = mix(sky[2], "#FFD3A8", .45)
		} else if tint > .33 {
			sky[2] = mix(sky[2], "#F5C9DA", .45)
		}
	}
	var b strings.Builder
	gradient := func(name string, stops ...string) {
		fmt.Fprintf(&b, `<linearGradient id="%s%s" x2="0" y2="1">%s</linearGradient>`, s.id, name, strings.Join(stops, ""))
	}
	gradient("sky", stop(0, sky[0], 1), stop(h*.55, sky[1], 1), stop(h, sky[2], 1), stop(min(.97, h+.3), s.t.bg, 1))
	if s.p.Diorama == model.DioramaPlayful {
		gradient("far", stop(0, s.m.haze[0], 1), stop(1, s.m.haze[0], 0))
		gradient("near", stop(0, s.m.haze[1], 1), stop(1, s.m.haze[1], 0))
		if s.p.Biome == model.BiomeAlpine && s.t.night {
			green, violet := "#5BE0C0", "#7A8CFF"
			if s.noise(2, 0, 7) > .5 {
				green, violet = "#6AD0F0", "#C07CFF"
			}
			gradient("aurora", stop(0, green, 0), stop(.55, green, .5), stop(1, violet, 0))
		}
	}
	fmt.Fprintf(&b, `<clipPath id="%sframe"><rect x="14" y="%.0f" width="802" height="%.0f" rx="8"/></clipPath>`, s.id, s.top, s.legend-s.top)
	return b.String()
}

// random scales a random draw into a range.
func (s *scene) random(low, high float64) float64 { return low + (high-low)*s.rng.Float64() }

// backdrop paints sky and horizon. Minimal charts keep only the sky.
func (s *scene) backdrop() {
	s.write(`<g clip-path="url(#%sframe)"><path fill="url(#%ssky)" d="M14 %.0fh802V%.0fH14z"/>`, s.id, s.id, s.top, s.legend)
	if s.p.Diorama == model.DioramaPlayful {
		if s.t.night && s.p.Biome != model.BiomeVolcanic {
			var stars strings.Builder
			for range 46 {
				fmt.Fprintf(&stars, "M%.0f %.0fh.1", s.random(20, 810), s.random(s.top+5, s.horizonY()-70))
			}
			s.write(`<path stroke="#fff" stroke-opacity=".7" stroke-linecap="round" stroke-width="1.3" d="%s"/>`, stars.String())
			if s.p.Biome == model.BiomeAlpine {
				y := s.top + s.random(-8, 14)
				wave := s.random(-14, 14)
				s.write(`<path fill="url(#%saurora)" d="M-20 %.0fC110 %.0f 230 %.0f 380 %.0fS590 %.0f 850 %.0fV%.0fC590 %.0f 500 %.0f 380 %.0fS150 %.0f-20 %.0fz"/>`, s.id,
					y+52, y-14+wave, y+64-wave, y+22, y+2+wave, y+58, y+84, y+76-wave, y+92, y+98, y+62+wave, y+92)
			}
		}
		s.celestial()
		s.clouds()
		s.ridges(0, "far")
		s.ridges(1, "near")
	}
	s.write(`</g>`)
	s.plinthShadow()
}

// celestial places the sun or moon on either side of the sky.
func (s *scene) celestial() {
	x, y := s.random(585, 765), s.top+s.random(38, 66)
	if s.rng.Float64() < .4 {
		x = s.random(100, 230)
	}
	size := s.random(.85, 1.25)
	if s.p.Biome == model.BiomeMeadow && !s.t.night { // room for the rays
		y = max(y, s.top+2.1*25*size+4)
	}
	s.sun = span{x - 32*size, x + 32*size}
	switch {
	case s.p.Biome == model.BiomeVolcanic:
		disc := s.t.pick("#F9E6C4", "#D8452B")
		s.write(`<circle cx="%.0f" cy="%.0f" r="%.0f" fill="%s" fill-opacity=".16"/><circle cx="%.0f" cy="%.0f" r="%.0f" fill="%s"/>`, x, y, 30*size, disc, x, y, 18*size, disc)
		if s.t.night {
			s.write(`<path d="M%.0f %.0fa5 4 0 1 0 1 0zM%.0f %.0fa4 3 0 1 0 1 0z" fill="#9E2C1C"/>`, x-8, y-8, x+6, y+4)
		}
		ash := shade(s.m.sky[0], .8)
		s.write(`<path d="M14 %.0fq120-12 260 2t300-6 242 6v12q-140-10-260 0t-300-2-242 2zM14 %.0fq200-9 380 2t422-4v8q-180 8-400 0t-402 4z" fill="%s" fill-opacity=".35"/>`, s.top+s.random(24, 36), s.top+s.random(68, 86), ash)
	case s.t.night:
		flip := 1.0
		if s.rng.Float64() < .5 {
			flip = -1
		}
		if s.p.Biome == model.BiomeMeadow {
			size *= 1.5
		}
		s.write(`<path transform="translate(%.0f %.0f) scale(%.2f %.2f)" d="M0-18a18 18 0 1 0 15 28a15 15 0 0 1-15-28z" fill="#F4F1DC"/>`, x, y, size*flip, size)
	case s.p.Biome == model.BiomeMeadow:
		r := 25 * size
		var rays strings.Builder
		for i := range 12 {
			c, d := math.Cos(float64(i)*math.Pi/6), math.Sin(float64(i)*math.Pi/6)
			fmt.Fprintf(&rays, "M%.0f %.0fl%.1f %.1f", x+r*1.3*c, y+r*1.3*d, 8*c, 8*d)
		}
		s.write(`<circle cx="%.0f" cy="%.0f" r="%.0f" fill="#FFF3B8" fill-opacity=".45"/><path stroke="#FFD75A" stroke-width="3" stroke-linecap="round" d="%s"/><circle cx="%.0f" cy="%.0f" r="%.0f" fill="#FFDF6E"/>`, x, y, r*2.1, rays.String(), x, y, r)
	default:
		r := 15 * size
		if s.p.Biome == model.BiomeArid {
			r = 22 * size
		}
		disc, halo := "#FFF7DC", "#fff"
		if s.p.Theme == model.ThemeAtlas { // a white sun would vanish on a white plate
			disc, halo = mix(s.m.haze[0], "#FFD98A", .6), mix(s.m.haze[0], "#FFD98A", .6)
		}
		s.write(`<circle cx="%.0f" cy="%.0f" r="%.0f" fill="%s" fill-opacity=".25"/><circle cx="%.0f" cy="%.0f" r="%.0f" fill="%s"/>`, x, y, r*1.7, halo, x, y, r, disc)
	}
}

var cloudShapes = []string{
	"M-30 8a9 9 0 0 1 3-17a14 14 0 0 1 26-5a11 11 0 0 1 18 6a8 8 0 0 1 10 16z",
	"M-26 7a8 8 0 0 1 2-15a11 11 0 0 1 19-3a15 15 0 0 1 27 6a7 7 0 0 1 7 12z",
	"M-36 6a6 6 0 0 1 4-11a10 10 0 0 1 17-3a9 9 0 0 1 15-1a12 12 0 0 1 22 4a6 6 0 0 1 8 11z",
}

func (s *scene) clouds() {
	meadow := s.p.Biome == model.BiomeMeadow
	if !meadow && s.p.Biome != model.BiomeTemperate && (s.p.Biome != model.BiomeAlpine || s.t.night) {
		return
	}
	color, opacity := s.t.pick("#fff", "#5F7F95"), .9
	if s.t.night {
		opacity = .35
	}
	if s.p.Theme == model.ThemeAtlas {
		color = mix(s.m.sky[0], "#ffffff", .35)
	}
	n := 2 + int(s.random(0, 2.99))
	for i := range n { // one cloud per slice of the sky, so they never pile up
		slice := 720 / float64(n)
		x := 60 + slice*(float64(i)+s.random(.2, .8))
		size := s.random(.6, 1.15)
		if meadow {
			size *= 1.45
		}
		if half := 34 * size; x+half > s.sun.from && x-half < s.sun.to {
			if x = s.sun.to + half; x+half > viewWidth-14 {
				x = s.sun.from - half
			}
		}
		shape := cloudShapes[int(s.random(0, 2.99))]
		s.write(`<path transform="translate(%.0f %.0f) scale(%.2f)" fill="%s" fill-opacity="%.2f" d="%s"/>`, x, s.top+s.random(22, 54), size, color, opacity, shape)
	}
}

// ridges draws one backdrop range whose form belongs to the Biome and whose
// outline belongs to the repository.
func (s *scene) ridges(n int, fill string) {
	height, y := []float64{78, 44}[n], s.horizonY()+[]float64{-6, 16}[n]
	if s.p.Biome == model.BiomeMeadow {
		height, y = []float64{118, 74}[n], s.horizonY()+[]float64{4, 30}[n]
	}
	height *= s.random(.8, 1.25)
	ps := []point{{14, y + 90}}
	x := 14 - s.random(0, 60)
	caps := ""
	switch s.p.Biome {
	case model.BiomeAlpine:
		for x < viewWidth {
			w := s.random(60, 135) * (1 - .2*float64(n))
			h, tip := height*s.random(.5, 1.2), s.random(.35, .58)
			ps = append(ps, point{x, y}, point{x + w*tip, y - h}, point{x + w*(tip+.15), y - h*.62})
			caps += path([]point{{x + w*tip, y - h}, {x + w*tip*.65, y - h*.65}, {x + w*(tip-.05), y - h*.74}, {x + w*(tip+.03), y - h*.6}, {x + w*(tip+.11), y - h*.72}}, true)
			x += w
		}
		ps = append(ps, point{x, y})
	case model.BiomeArid:
		for x < viewWidth {
			w, h := s.random(45, 125), height*[]float64{.2, .55, .75, 1}[int(s.random(0, 3.99))]
			low, mid := y-height*.12, y-h*.5
			ps = append(ps, point{x, low}, point{x + 7, mid}, point{x + 10, y - h}, point{x + w - 10, y - h}, point{x + w - 7, mid}, point{x + w, low})
			x += w + s.random(10, 55)
		}
	case model.BiomeVolcanic:
		if n == 1 {
			height *= .6
		}
		for x < viewWidth {
			w, h := s.random(170, 310), height*s.random(.75, 1.35)
			ps = append(ps, point{x, y}, point{x + w*.25, y - h*.35}, point{x + w*.43, y - h}, point{x + w*.55, y - h}, point{x + w*.75, y - h*.35}, point{x + w, y})
			x += w
		}
	default:
		long, short := s.random(.009, .016), s.random(.024, .04)
		p, q := s.random(0, 6.28), s.random(0, 6.28)
		hill := func(x float64) float64 { return y - height*(.35+.3*math.Sin(x*long+p)+.18*math.Sin(x*short+q)) }
		for x = 14; x <= 840; x += 18 {
			ps = append(ps, point{x, hill(x)})
		}
		if s.p.Biome == model.BiomeTemperate && n == 1 { // a distant treeline
			for x := 18.0; x < 820; x += 11 {
				caps += fmt.Sprintf("M%.0f %.0fl5 15h-10z", x, hill(x)-9-5*s.rng.Float64())
			}
		}
	}
	ps = append(ps, point{ps[len(ps)-1].x, y + 90})
	s.write(`<path fill="url(#%s%s)" d="%s"/>`, s.id, fill, path(ps, true))
	if caps == "" {
		return
	}
	if s.p.Biome == model.BiomeTemperate {
		s.write(`<path fill="%s" d="%s"/>`, s.m.haze[1], caps)
	} else {
		s.write(`<path fill="#fff" fill-opacity="%s" d="%s"/>`, s.t.pick(".75", ".4"), caps)
	}
}

// plinthShadow seats the block: water around a meadow, a soft shadow elsewhere.
func (s *scene) plinthShadow() {
	skirt := func(out float64, color string, opacity float64) {
		corner := func(x, z float64) point { return s.at(x, z, -plinthHeight, 0) }
		s.write(`<path fill="%s" fill-opacity="%.2f" d="%s"/>`, color, opacity, path([]point{corner(-out, -out), corner(s.length+out, -out), corner(s.length+out, s.depth+out), corner(-out, s.depth+out)}, true))
	}
	if s.p.Biome == model.BiomeMeadow {
		skirt(20, s.t.pick("#7CC4E8", "#2F7FA8"), .45)
		skirt(10, s.t.pick("#D8F1FB", "#7FC4DE"), .55)
		return
	}
	skirt(13, s.t.shadow, .13)
	skirt(6, s.t.shadow, .18)
}

const contactShadow = `<ellipse cx="2" cy="0" rx="5" ry="1.8" fill="#000" fill-opacity=".22"/>`

func pine(h float64, lit, dark string) string {
	w := h * .3
	return contactShadow + fmt.Sprintf(`<path d="M-.8 0h1.6v-%.1fh-1.6z" fill="#4A3626"/><path d="M0-%.0fL-%.1f-%.1fh%.1fL-%.1f-%.1fL0-%.1fz" fill="%s"/><path d="M0-%.0fL%.1f-%.1fh-%.1fL%.1f-%.1fL0-%.1fz" fill="%s"/>`,
		h*.25, h, w*.6, h*.58, w*.3, w, h*.2, h*.12, lit, h, w*.6, h*.58, w*.3, w, h*.2, h*.12, dark)
}

// coverDefs holds the plants and stones that groundcover places many times.
func (s *scene) coverDefs() string {
	var b strings.Builder
	symbol := func(name, body string) {
		fmt.Fprintf(&b, `<g id="%s%s" transform="scale(2)" stroke="none">%s</g>`, s.id, name, body)
	}
	t, rock := s.t, s.m.ground.rock
	for _, l := range s.p.Landmarks {
		switch l.Kind {
		case model.LandmarkForest:
			lit, dark := t.pick("#4C8A4B", "#37966A"), t.pick("#2F5F3A", "#1F6148")
			switch s.p.Biome {
			case model.BiomeAlpine:
				lit, dark = t.pick("#4B7364", "#34706D"), t.pick("#2F5148", "#1E4A4D")
			case model.BiomeVolcanic:
				lit, dark = t.pick("#6B6F52", "#5C5046"), t.pick("#45483A", "#352E2B")
			}
			symbol("pine", pine(15, lit, dark))
			symbol("fir", pine(11, lit, dark))
			if s.p.Biome == model.BiomeTemperate {
				symbol("oak", contactShadow+fmt.Sprintf(`<path d="M-.8 0h1.6v-5h-1.6z" fill="#5A4330"/><circle cy="-8" r="5" fill="%s"/><circle cx="-.8" cy="-8.7" r="4.2" fill="%s"/><circle cx="-1.8" cy="-10" r="2.2" fill="%s"/>`,
					t.pick("#5A8530", "#3F6B2A"), t.pick("#7BA73C", "#5E8F3A"), t.pick("#A3C653", "#83B04A")))
			}
		case model.LandmarkSprouts, model.LandmarkSaplings:
			leaf, stem, tip := t.pick("#8FD14A", "#8FE070"), t.pick("#3F8F33", "#3E9A4A"), t.pick("#C8EC6A", "#C6F58E")
			symbol("sprout", fmt.Sprintf(`<path d="M0 0V-7" stroke="%s" stroke-width="1.4"/><path d="M0-6q-6 .5-7-5.5q6.5-.5 7 5.5z" fill="%s"/><path d="M0-6.5q5.5 .5 6.5-5q-6-.5-6.5 5z" fill="%s"/>`, stem, leaf, stem))
			symbol("grass", fmt.Sprintf(`<path d="M-2 0l-.8-3M0 0v-4M2 0l.8-3" stroke="%s" stroke-width=".9"/>`, stem))
			bloom := []string{"#F2668B", "#F2A23C", "#8E6FE0", "#4FA3E8"}[int(3.99*s.noise(3, 0, 7))]
			for _, f := range [][2]string{{"bloom", bloom}, {"daisy", "#FFFFFF"}} {
				symbol(f[0], fmt.Sprintf(`<path d="M0 0v-5" stroke="%s"/><circle cy="-6" r="2.3" fill="%s"/><circle cy="-6" r=".8" fill="#FFE27A"/>`, stem, f[1]))
			}
			if l.Kind == model.LandmarkSaplings {
				symbol("sapling", contactShadow+fmt.Sprintf(`<path d="M3.4 .4V-10" stroke="#B98B55" stroke-width="1"/><path d="M0 0V-9" stroke="#7A5734" stroke-width="1.5"/><path d="M0-21L-5.5-13.5L-4-8.5L0-7L4.5-9L5.5-14z" fill="%s"/><path d="M0-21L-5.5-13.5L-4-8.5L0-7L.8-14z" fill="%s"/><path d="M0-21L-5.5-13.5L.8-14z" fill="%s"/>`, stem, leaf, tip))
			}
		case model.LandmarkCacti:
			symbol("cactus", contactShadow+fmt.Sprintf(`<g stroke-linecap="round" fill="none"><path d="M0 0V-13M0-5H-4V-9M0-4H4V-8" stroke="%s" stroke-width="2.8"/><path d="M-.6-.5V-13M-4.5-6V-9M3.5-5V-8" stroke="%s" stroke-width="1.1"/></g>`, t.pick("#566B38", "#3C5A3C"), t.pick("#7F9A54", "#6A8A52")))
			symbol("stone", fmt.Sprintf(`<path d="M-5 0l1.5-4 3.5-1.5 3 2 2 3.5z" fill="%s"/><path d="M-5 0l1.5-4 3.5-1.5-1 5.5z" fill="%s"/>`, shade(rock, .72), shade(s.m.ground.low, 1.06)))
			symbol("scrub", fmt.Sprintf(`<path d="M-3 0l-1-3M-1 0v-4M1 0l1-4M3 0l2-2" stroke="%s" stroke-width=".8"/>`, mix(rock, "#000000", .25)))
		}
	}
	return b.String()
}

// scatter tries positions until n pieces stand, gap apart and clear of the
// focal Landmarks. choose returns a symbol, or "" to leave the spot bare.
func (s *scene) scatter(n int, gap float64, choose func(x, z, slope float64) string) {
	var placed []point
	for range n * 12 {
		if len(placed) >= n {
			return
		}
		x, z := s.random(5, s.length-5), s.random(3, s.depth-4)
		if !s.clear(x, z) {
			continue
		}
		crowded := false
		for _, p := range placed {
			crowded = crowded || math.Hypot(x-p.x, z-p.y) < gap
		}
		if crowded {
			continue
		}
		slope := math.Hypot(s.height(x+4, z)-s.height(x-4, z), s.height(x, z+4)-s.height(x, z-4)) / 8
		if name := choose(x, z, slope); name != "" {
			placed = append(placed, point{x, z})
			p := s.surfacePoint(x, z)
			s.put(x, z, func() { s.write(`<use href="#%s%s" x="%.0f" y="%.0f"/>`, s.id, name, p.x*2, p.y*2+1.6) })
		}
	}
}

func (s *scene) clear(x, z float64) bool {
	for _, b := range s.busy {
		if math.Hypot(x-b.x, (z-b.z)*.8) < b.radius {
			return false
		}
	}
	return true
}

func (s *scene) oneOf(names ...string) string { return names[int(s.rng.Float64()*float64(len(names)))] }

// groundcover plants the ambient Landmarks of the Biome.
func (s *scene) groundcover() {
	growth := func(x, z float64) float64 {
		return s.blend(x, z, func(i, j int) float64 { return s.p.Grid[i][j].Growth })
	}
	heat := func(x, z float64) float64 {
		return math.Sqrt(s.blend(x, z, func(i, j int) float64 { return s.p.Grid[i][j].Heat }))
	}
	for _, l := range s.p.Landmarks {
		switch l.Kind {
		case model.LandmarkForest:
			s.forest(growth, heat)
		case model.LandmarkSaplings:
			s.scatter(26, 21, func(x, z, slope float64) string {
				if slope >= .8 || s.rng.Float64() >= .25+.75*heat(x, z) {
					return ""
				}
				return "sapling"
			})
			s.scatter(44, 13, func(_, _, slope float64) string {
				if slope >= .8 {
					return ""
				}
				return s.oneOf("sprout", "grass", "grass", "bloom", "daisy")
			})
		case model.LandmarkSprouts:
			s.scatter(70, 14, func(_, _, slope float64) string {
				if slope >= .8 {
					return ""
				}
				return s.oneOf("sprout", "sprout", "sprout", "sprout", "bloom", "daisy")
			})
			s.scatter(46, 9, func(_, _, slope float64) string {
				if slope >= .8 {
					return ""
				}
				return "grass"
			})
		case model.LandmarkCacti:
			s.scatter(34, 17, func(_, _, slope float64) string {
				if slope >= .35 {
					return ""
				}
				return s.oneOf("cactus", "stone", "stone", "scrub", "scrub", "scrub")
			})
			s.cracks()
		}
	}
}

func (s *scene) forest(growth, heat func(x, z float64) float64) {
	switch s.p.Biome {
	case model.BiomeTemperate: // more active months, more trees
		oaks := .2 + .5*s.noise(4, 0, 7)
		s.scatter(50+100*s.p.Telemetry.ActiveMonths12m/12, 7, func(x, z, slope float64) string {
			if slope >= .75 || s.rng.Float64() >= .15+growth(x, z) {
				return ""
			}
			grove := s.noise(int(x/60), int(z/60), 8) < oaks
			if grove && s.elevation(s.height(x, z)) < .6 {
				return "oak"
			}
			return s.oneOf("pine", "pine", "fir")
		})
	case model.BiomeAlpine:
		s.scatter(34, 8, func(x, z, slope float64) string {
			if slope >= .6 || s.elevation(s.height(x, z)) >= .36 || s.field(s.cold, x, z) >= .5 {
				return ""
			}
			return s.oneOf("pine", "fir", "fir")
		})
	default:
		s.scatter(52, 8, func(x, z, slope float64) string {
			if slope >= .7 || s.rng.Float64() < 1.5*heat(x, z) {
				return ""
			}
			return s.oneOf("pine", "fir")
		})
	}
}

// cracks breaks up the dry ground of a mesa.
func (s *scene) cracks() {
	ink := mix(s.m.ground.rock, "#000000", .3)
	for range 95 {
		x, z, turn := s.random(6, s.length-20), s.random(4, s.depth-14), s.random(0, 2*math.Pi)
		front, start := z, x
		var ps []point
		low, high, inside := math.Inf(1), math.Inf(-1), true
		for range 4 {
			h := s.height(x, z)
			low, high, front = min(low, h), max(high, h), min(front, z)
			inside = inside && x > 2 && x < s.length-2 && z > 1 && z < s.depth-1
			p := s.at(x, z, h+.3, s.drop[s.column(x)])
			ps = append(ps, point{math.Round(p.x * 2), math.Round(p.y * 2)})
			turn += s.random(-.9, .9)
			x, z = x+9*math.Cos(turn), z+9*math.Sin(turn)
		}
		if inside && high-low < 1.6 {
			s.put(start, front, func() {
				s.write(`<path fill="none" stroke="%s" stroke-opacity=".7" d="%s"/>`, ink, path(ps, false))
			})
		}
	}
}
