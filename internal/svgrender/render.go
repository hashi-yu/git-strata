// Package svgrender draws a ChartPlan as a faceted isometric diorama. The same
// plan always gives the same bytes.
package svgrender

import (
	"encoding/xml"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"strings"
	"unicode/utf8"

	"github.com/hashi-yu/git-strata/internal/model"
)

const (
	viewWidth = 830.0
	monoFont  = "ui-monospace,SFMono-Regular,Menlo,Consolas,monospace"
	sansFont  = "system-ui,-apple-system,Segoe UI,sans-serif"
)

func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

// shorten keeps at most limit runes.
func shorten(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:max(1, limit-1)]) + "…"
}

func hash(parts ...string) uint64 {
	h := fnv.New64a()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return h.Sum64()
}

// Render returns a self-contained SVG. Width scales the 830-unit view box.
func Render(p model.ChartPlan) string {
	seed := hash(p.RepoName)
	s := &scene{
		p: p, t: themes[p.Theme], m: themes[p.Theme].moods[p.Biome], seed: seed,
		rng: rand.New(rand.NewPCG(seed, 1)),
		// The scope keeps ids apart when several charts share one HTML page.
		id: fmt.Sprintf("gs-%s-%s-%04x-", p.Theme, p.Diorama[:1], hash(p.RepoName, p.Title, p.Telemetry.HeadSHA, p.Telemetry.AsOfDate.String())&0xffff),
	}
	s.layout()
	s.write(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%d" height="%.0f" role="img" aria-label="%s — Code Strata" font-family="%s">`,
		viewWidth, s.end, p.Width, math.Round(s.end*float64(p.Width)/viewWidth), escape(p.Title), monoFont)
	s.write(`<defs>%s%s%s%s</defs>`, s.backdropDefs(), s.beddingDefs(), s.coverDefs(), s.focalDefs())
	s.write(`<rect x=".5" y=".5" width="%.0f" height="%.0f" rx="10" fill="%s" stroke="%s"/>`, viewWidth-1, s.end-1, s.t.bg, s.t.border)
	s.backdrop()
	s.plant()
	s.groundcover()
	for _, l := range p.Find(model.LandmarkVolcano) {
		if l.Row > 0 {
			x, z := s.vent(l)
			s.plume(s.at(x, z, s.height(x, z)+coneHeight, s.drop[l.Column]), .85)
		}
	}
	s.terrain()
	s.underside()
	s.walls()
	s.dress()

	s.stratumLabels()
	s.moduleLabels()
	s.peakLabels()
	s.ruler()
	s.header()
	s.ageBar()
	s.notes()
	s.write(`</svg>`)
	return s.out.String()
}

func (s *scene) beddingDefs() string {
	var b strings.Builder
	for e, share := range s.p.EraShares {
		if share.Lines > 0 {
			fmt.Fprintf(&b, `<pattern id="%sera%d" width="26" height="14" patternUnits="userSpaceOnUse"><g fill="none" stroke="#000" stroke-width=".8">%s</g></pattern>`, s.id, e, bedding[e])
		}
	}
	if s.p.Ribbons != model.RibbonNone {
		fmt.Fprintf(&b, `<pattern id="%sgrain" width="17" height="9" patternUnits="userSpaceOnUse"><g stroke-linecap="round" stroke-width="1.1"><path stroke="#3A2A10" stroke-opacity=".36" d="M2 2h.1M7 5h.1M12 1.5h.1M15 6.5h.1M4 8h.1"/><path stroke="#fff" stroke-opacity=".55" d="M4.5 3.5h.1M10 7.5h.1M14 3.5h.1M.8 6h.1"/></g></pattern>`, s.id)
	}
	return b.String()
}

// halo keeps text readable on top of scenery.
func (s *scene) halo() string {
	return fmt.Sprintf(`stroke="%s" stroke-width="3" stroke-linejoin="round" paint-order="stroke"`, s.t.bg)
}

// stratumLabels writes era and Ribbon names where their bands are thick enough.
func (s *scene) stratumLabels() {
	type box struct{ x0, x1, y0, y1 float64 }
	var placed []box
	// place finds the thickest free stretch of bands first..last for text.
	place := func(first, last int, text string, height, unit, pad float64, steps int) (x, y float64, ok bool) {
		half, best := float64(utf8.RuneCountInString(text))*unit/2+pad, height
		for i := range steps * len(s.drop) {
			cx := (float64(i) + .5) * s.cellW / float64(steps)
			a, b := cx-half, cx+half
			if a < 2 || b > s.length-2 || s.drop[s.column(a)] != s.drop[s.column(b)] {
				continue
			}
			taken := false
			for _, r := range s.blocked {
				taken = taken || a < r.to && b > r.from
			}
			low, high := 0.0, math.Inf(1)
			for _, at := range []float64{a, cx, b} {
				low, high = max(low, s.horizon(first, at, 0)), min(high, s.horizon(last+1, at, 0))
			}
			low, high = low-s.drop[s.column(cx)], high-s.drop[s.column(cx)]
			for _, p := range placed {
				taken = taken || a < p.x1 && b > p.x0 && low < p.y1 && high > p.y0
			}
			if !taken && high-low >= best {
				best, x, y, ok = high-low, cx, (high+low)/2, true
			}
		}
		if ok {
			placed = append(placed, box{x - half, x + half, y - 5, y + 5})
		}
		return x, y, ok
	}
	s.write(`<g transform="%s" font-size="8" font-weight="700" text-anchor="middle" letter-spacing=".2">`, s.frontPlane())
	ink := func(color string) string {
		if luminance(color) > .2 {
			return "#17130f"
		}
		return "#fff"
	}
	for first := 0; first < len(s.colors); first += s.p.Strata[first].Of {
		band := s.p.Strata[first]
		era := s.p.EraShares[band.Era]
		name := strings.ToUpper(era.Name)
		for _, text := range []string{name + " " + era.Range, name, era.Range} {
			if x, y, ok := place(first, first+band.Of-1, text, 11, 5, 3, 3); ok {
				s.write(`<text x="%.1f" y="%.1f" fill="%s">%s</text>`, x, 3-y, ink(s.t.bands[band.Era]), escape(text))
				break
			}
		}
	}
	for k := len(s.colors) - 1; k >= 0; k-- {
		if !s.p.Strata[k].Ribbon {
			continue
		}
		if x, y, ok := place(k, k, s.p.Strata[k].Label, 8.6, 4.9, 3, 6); ok {
			s.write(`<text x="%.1f" y="%.1f" font-weight="600" fill="%s">%s</text>`, x, 2.8-y, ink(s.colors[k]), escape(s.p.Strata[k].Label))
		}
	}
	s.write(`</g>`)
}

func (s *scene) moduleLabels() {
	limit := min(34, int(2*(s.cellW*xx-24.5)/5.75))
	var ticks, text strings.Builder
	for i, c := range s.p.Columns {
		p := s.at(s.center(i), 0, -plinthHeight, s.drop[i])
		name := c.Name
		if cut := strings.LastIndexByte(name, '/'); cut > 0 && utf8.RuneCountInString(name) > limit {
			name = "…" + name[cut:]
		}
		fmt.Fprintf(&ticks, "M%.1f %.1fv7", p.x, p.y+1)
		fmt.Fprintf(&text, `<text x="%.1f" y="%.1f"><title>%s · %d lines · %d commits, %d fixes in 30d</title>%s</text><text x="%.1f" y="%.1f" font-size="8.5" font-weight="400" fill="%s">%s ln</text>`,
			p.x, p.y+17, escape(c.Name), c.Lines, c.Commits30d, c.Fixes30d, escape(shorten(name, limit)), p.x, p.y+27, s.t.muted, model.Abbrev(c.Lines))
	}
	s.write(`<path stroke="%s" d="%s"/><g font-size="9.5" font-weight="600" text-anchor="middle" fill="%s" %s>%s</g>`, s.t.muted, ticks.String(), s.t.text, s.halo(), text.String())

	// The side wall names the sub-Modules of the last Column.
	ticks.Reset()
	text.Reset()
	rows := s.p.Grid[len(s.p.Grid)-1]
	for unit, name := range s.p.RightDepthLabels {
		first, n := 0, 0
		for z, c := range rows {
			if c.Unit == unit {
				if n++; n == 1 {
					first = z
				}
			}
		}
		p := s.at(s.length, (float64(first)+float64(n)/2)*s.cellD, -plinthHeight, s.drop[len(s.drop)-1])
		fmt.Fprintf(&ticks, "M%.1f %.1fl5 3", p.x+1, p.y+1)
		fmt.Fprintf(&text, `<text x="%.1f" y="%.1f">%s</text>`, p.x+8, p.y+9, escape(shorten(name[strings.LastIndexByte(name, '/')+1:], int((812-p.x-9)/5))))
	}
	s.write(`<path stroke="%s" d="%s"/><g font-size="8.3" fill="%s" %s>%s</g>`, s.t.muted, ticks.String(), s.t.muted, s.halo(), text.String())
}

func (s *scene) peakLabels() {
	type label struct{ x, width, y float64 }
	var done []label
	var ticks, text strings.Builder
	for _, l := range s.p.PeakLabels {
		unit := s.p.Grid[l.Column][l.Row].Unit
		first, n := l.Row, 0
		for z, c := range s.p.Grid[l.Column] {
			if c.Unit == unit {
				first = min(first, z)
				n++
			}
		}
		p := s.surfacePoint(s.center(l.Column), (float64(first)+float64(n)/2)*s.cellD)
		lift := 20.0
		for _, m := range s.p.Landmarks {
			if m.Column != l.Column {
				continue
			}
			switch m.Kind {
			case model.LandmarkVolcano:
				if m.Row == l.Row {
					x, z := s.vent(m)
					p = s.surfacePoint(x, z)
					p.y -= coneHeight
				}
			case model.LandmarkSurveyFlag:
				if m.Row == l.Row {
					p, lift = s.surfacePoint(s.flagSite(m)), 44
				}
			case model.LandmarkGeyser:
				if l.Row < 2 { // above the steam
					lift = 104
				}
			}
		}
		content := fmt.Sprintf("%s %s", shorten(l.Text, 26), model.Abbrev(l.Lines))
		w := float64(utf8.RuneCountInString(content))*5 + 8
		x, y := min(808-w/2, max(22+w/2, p.x)), p.y-lift
		for moved := true; moved; {
			moved = false
			for _, d := range done {
				if math.Abs(x-d.x) < (w+d.width)/2+4 && math.Abs(y-d.y) < 13 {
					y = d.y - 13
					moved = true
				}
			}
		}
		y = max(s.top+12, y)
		done = append(done, label{x, w, y})
		fmt.Fprintf(&ticks, "M%.0f %.0fV%.0f", p.x, p.y-1, y+4)
		fmt.Fprintf(&text, `<text x="%.0f" y="%.0f">%s</text>`, x, y, escape(content))
	}
	if len(done) > 0 {
		s.write(`<path stroke="%s" stroke-opacity=".65" d="%s"/><g font-size="8.3" font-weight="600" text-anchor="middle" fill="%s" %s>%s</g>`, s.t.text, ticks.String(), s.t.text, s.halo(), text.String())
	}
}

// ruler compares the summit with other repositories.
func (s *scene) ruler() {
	x, top := s.ox-12, 1000
	names := []string{"1k", "10k", "100k", "1M", "10M"}
	marks := 1
	for marks < len(names) && top < s.p.TotalLines {
		top *= 10
		marks++
	}
	ticks := fmt.Sprintf("M%.1f %.1fV%.1f", x, s.oy, s.oy-ceiling(top)-4)
	var text strings.Builder
	for i, lines := 0, 1000; i < marks; i, lines = i+1, lines*10 {
		h := ceiling(lines)
		if math.Abs(h-s.summit) > 9 {
			ticks += fmt.Sprintf("M%.1f %.1fh4", x-4, s.oy-h)
			fmt.Fprintf(&text, `<text x="%.1f" y="%.1f">%s</text>`, x-6, s.oy-h+3, names[i])
		}
	}
	s.write(`<path stroke="%s" fill="none" d="%s"/><g font-size="8" text-anchor="end" fill="%s" %s>%s<text x="%.1f" y="%.1f" font-weight="700" fill="%s">%s</text></g><path fill="%s" d="M%.1f %.1fl6 3-6 3z"/>`,
		s.t.muted, ticks, s.t.text, s.halo(), text.String(), x-6, s.oy-s.summit+3, s.m.accent, model.Abbrev(s.p.TotalLines), s.m.accent, x-5, s.oy-s.summit-3)
}

func (s *scene) header() {
	t, room := s.p.Telemetry, 72
	if s.p.Diorama == model.DioramaPlayful {
		room = 52
		s.write(`<g transform="rotate(-1.5 716 32)" text-anchor="middle" fill="%s"><rect x="620" y="13" width="192" height="36" rx="4" fill="%s" stroke="%s" stroke-dasharray="4 2"/><text x="716" y="29" font-size="12" font-weight="700" letter-spacing="1">%s</text><text x="716" y="42" font-size="8.8">%s</text></g>`,
			s.m.accent, s.t.panel, s.m.accent, s.p.Biome, escape(s.p.BiomeReason))
	}
	const suffix = " — Code Strata"
	s.write(`<text x="24" y="31" font-family="%s" font-size="19" font-weight="700" fill="%s">%s%s</text>`, sansFont, s.t.text, escape(shorten(s.p.Title, room-len(suffix))), suffix)
	size := fmt.Sprintf("%s surviving lines · %s files", model.Abbrev(s.p.TotalLines), model.Abbrev(t.EligibleFiles))
	if t.ScannedFiles < t.EligibleFiles {
		size = fmt.Sprintf("~%s lines · %s/%s files sampled", model.Abbrev(s.p.TotalLines), model.Abbrev(t.ScannedFiles), model.Abbrev(t.EligibleFiles))
	}
	s.write(`<text x="24" y="48" font-size="9.6" fill="%s">%s · %s commits · %s → %s · as of %s</text>`, s.t.muted, size, model.Abbrev(t.CommitCount),
		t.FirstDate.Format("2006-01"), t.HeadDate.Format("2006-01"), t.AsOfDate.Format("2006-01-02"))
}

// ageBar is the fixed six-era scale. Absent eras stay visible but faint.
func (s *scene) ageBar() {
	const left, slot = 16.0, 133.0
	y := s.legend + 8
	s.write(`<g font-size="9" fill="%s">`, s.t.text)
	for i, e := range s.p.EraShares {
		x, color := left+float64(i)*slot, s.t.bands[e.Era]
		share, bar, ink := "none", fmt.Sprintf(` fill-opacity=".2" stroke="%s" stroke-opacity=".55" stroke-dasharray="3 2"`, color), fmt.Sprintf(` fill="%s" fill-opacity=".8"`, s.t.muted)
		if e.Lines > 0 {
			share, bar, ink = fmt.Sprintf("%.1f%%", e.Share*100), "", ""
			if e.Share < .001 {
				share = "<0.1%"
			}
		}
		s.write(`<rect x="%.1f" y="%.1f" width="%.1f" height="10" rx="1.5" fill="%s"%s/><text x="%.1f" y="%.1f" font-weight="600"%s>%s</text><text x="%.1f" y="%.1f" fill="%s" font-size="8.5">%s</text>`,
			x, y, slot-3, color, bar, x, y+21, ink, e.Name, x, y+31, s.t.muted, escape(e.Range+" · "+share))
		for k, b := range s.p.Strata {
			if b.Era != e.Era || !b.Ribbon {
				continue
			}
			w := (slot - 3) / float64(b.Of)
			at := x + float64(b.Index)*w
			s.write(`<rect x="%.1f" y="%.1f" width="%.1f" height="10" fill="%s" stroke="%s" stroke-width=".6"/>`, at, y, w, s.colors[k], s.t.bg)
			if float64(utf8.RuneCountInString(b.Label))*4.9 <= w {
				s.write(`<text x="%.1f" y="%.1f" text-anchor="middle" font-size="8">%s</text>`, at+w/2, y+42, escape(b.Label))
			}
		}
	}
	s.write(`</g>`)
}

// notes explains only what this chart shows.
func (s *scene) notes() {
	var lines, extra []string
	if s.p.Ribbons != model.RibbonNone {
		lines = append(lines, "Ribbons = "+string(s.p.Ribbons))
	}
	capped, depth := false, "Depth = sub-modules, smallest in front"
	for _, rows := range s.p.Grid {
		for _, c := range rows {
			capped = capped || c.Merged > 0
			if !c.Idle {
				depth = "Depth = sub-modules, busiest in front"
			}
		}
	}
	if capped {
		lines = append(lines, "Height = √lines (+n more: capped); summit = total lines")
	} else {
		lines = append(lines, "Height = √lines; summit = total lines")
	}
	lines = append(lines, depth)
	if s.p.Biome == model.BiomeTemperate && len(s.p.Find(model.LandmarkForest)) > 0 {
		extra = append(extra, "Trees = commits, 12mo")
	}
	seen := map[model.LandmarkKind]bool{}
	for _, l := range s.p.Landmarks {
		if text := captions[l.Kind]; text != "" && !seen[l.Kind] {
			seen[l.Kind] = true
			extra = append(extra, text)
		}
	}
	for i := 0; i < len(extra); i += 2 {
		lines = append(lines, strings.Join(extra[i:min(len(extra), i+2)], " · "))
	}
	s.write(`<g font-size="8.3" fill="%s" %s>`, s.t.muted, s.halo())
	for i, l := range lines {
		s.write(`<text x="22" y="%.1f">%s</text>`, s.legend-6-11.5*float64(len(lines)-1-i), l)
	}
	s.write(`</g>`)
}
