package svgrender

import (
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hashi-yu/git-strata/internal/model"
)

func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func number(n int) string {
	switch {
	case n >= 1000000:
		return fmt.Sprintf("%.2fM", float64(n)/1e6)
	case n >= 10000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	case n >= 1000:
		return fmt.Sprintf("%d,%03d", n/1000, n%1000)
	default:
		return strconv.Itoa(n)
	}
}

func shorten(s string, limit int) string {
	for i, r := range s {
		limit--
		if r > 255 {
			limit--
		}
		if limit < 0 {
			return s[:i] + "…"
		}
	}
	return s
}

func (t theme) header(p model.ChartPlan, w int) string {
	a := p.Telemetry
	if p.Diorama == model.DioramaMinimal {
		return fmt.Sprintf(`<rect x="%d" y="20" width="148" height="24" rx="12" fill="%s" stroke="%s"/><text x="%d" y="36" text-anchor="middle" font-size="10" fill="%s">git-strata · %s</text>`, w-174, t.panelBg, t.border, w-100, t.accent, escape(a.HeadSHA))
	}
	return fmt.Sprintf(`<g transform="translate(%d 15) rotate(-1.5 101 21)" text-anchor="middle">
<rect width="202" height="42" rx="6" fill="%s" stroke="%s" stroke-width="1.5" stroke-dasharray="4 2"/>
<text x="101" y="18" font-size="10.5" font-weight="800" letter-spacing=".06em" fill="%s">%s</text>
<text x="101" y="33" font-size="8.6" fill="%s">%s commits/%dd · %s</text></g>`, w-228, t.panelBg, t.accent, t.accent, p.Classification, t.muted, number(a.RecentCommits), p.WindowDays, escape(a.HeadSHA))
}

// scope prefixes ids so different charts can share one HTML page.
func scope(p model.ChartPlan) string {
	return fmt.Sprintf("gs-%s-%s-%s-", p.Theme, string(p.Scale)[:4], string(p.Diorama)[:1])
}

// newScene lays out the Strata, lets Landmarks deform them, then draws the
// Landmarks against the deformed ground.
func newScene(p model.ChartPlan, plot box, relief float64) *scene {
	n := len(p.Columns)
	ground := &section{left: plot.x0, top: plot.y0, right: plot.x1, bottom: plot.y1, step: (plot.x1 - plot.x0) / float64(max(1, n))}
	ground.knots = make([]float64, n+2)
	ground.rest = make([][]float64, len(p.Buckets)+1)
	for k := range ground.rest {
		ground.rest[k] = make([]float64, n+2)
	}
	peak := 1
	for _, c := range p.Columns {
		peak = max(peak, c.TotalLines)
	}
	for i, c := range p.Columns {
		x := float64(i)
		wave := math.Sin(x*1.25+.5)*.038 + math.Cos(x*.72)*.024
		fraction := .90 + wave
		if p.Scale == model.ScaleElevation {
			fraction = min(.98, .24+.70*math.Sqrt(float64(c.TotalLines)/float64(peak))+.75*wave)
		}
		ground.knots[i+1] = ground.left + (x+.5)*ground.step
		lines := 0
		for k, v := range c.Values {
			lines += v
			ground.rest[k+1][i+1] = fraction * relief * float64(lines) / float64(c.TotalLines)
		}
	}
	ground.knots[0], ground.knots[n+1] = ground.left, ground.right
	for _, row := range ground.rest {
		row[0], row[n+1] = row[1], row[n]
	}
	t := themes[p.Theme]
	s := &scene{section: ground, theme: t, ink: t.tones(), cal: active, id: scope(p)}
	s.deform(p)
	for _, l := range p.Landmarks {
		s.landmark(l, p)
	}
	return s
}

// labelSpot finds the thickest place on a Stratum where text fits without
// touching a Landmark, trying Column centers before their flanks.
func (s *scene) labelSpot(k int, text string) (x, y, best float64) {
	half := float64(utf8.RuneCountInString(text))*3 + 4
	for _, center := range s.knots[1 : len(s.knots)-1] {
		for _, dx := range [...]float64{0, .24, -.24, .34, -.34} {
			cx := center + dx*s.step
			if cx-half < s.left || cx+half > s.right {
				continue
			}
			top, floor := s.top, s.bottom
			for _, at := range [...]float64{-1, -.5, 0, .5, 1} {
				top = max(top, s.at(k+1, cx+at*half))
				floor = min(floor, s.at(k, cx+at*half))
			}
			mid := (top + floor) / 2
			room := (floor - top) * (1 - math.Abs(dx)/2)
			if floor-top >= 17 && room > best && s.clear(cx-half, mid-7, cx+half, mid+7) {
				best, x, y = room, cx, mid+3.5
			}
		}
	}
	return
}

func Render(p model.ChartPlan) string {
	t := themes[p.Theme]
	play := p.Diorama == model.DioramaPlayful
	w := max(p.Width, 960)
	left, radius := 64, 6
	if p.Theme == model.ThemeAtlas {
		left, radius = 84, 0
	}
	height, headroom := 310, 16
	if play {
		height, headroom = 344, 62
	}
	bottom := 84 + height
	pw := w - left - 26
	perRow := min(5, max(1, len(p.Buckets)))
	for _, bucket := range p.Buckets {
		if len(bucket.Label) > 12 {
			perRow = min(perRow, 4)
		}
	}
	h := bottom + 70 + 30*((len(p.Buckets)+perRow-1)/perRow)
	var b strings.Builder
	write := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	label := func(x, y, size float64, anchor, color, text string) {
		write(`<text x="%.1f" y="%.1f" text-anchor="%s" font-size="%g" fill="%s">%s</text>`, x, y, anchor, size, color, escape(text))
	}
	title := p.Title + " — Code Strata"
	write(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" width="%d" height="%.0f" role="img" aria-label="%s" font-family="ui-monospace, SFMono-Regular, Menlo, monospace">`, w, h, p.Width, float64(h)*float64(p.Width)/float64(w), escape(title))
	id := scope(p)
	b.WriteString(t.defs(id))
	if play {
		b.WriteString(t.volcanoDefs(id))
	}
	write(`<rect width="%d" height="%d" rx="12" fill="%s" stroke="%s"/><text x="%d" y="34" font-family="system-ui,sans-serif" font-size="20" font-weight="750" fill="%s">%s</text>`, w, h, t.bg, t.border, left, t.text, escape(shorten(p.Title, (w-left-410)/14)+" — Code Strata"))
	a := p.Telemetry
	summary := fmt.Sprintf("%s surviving lines across %s files", number(p.TotalLines), number(a.ScannedFiles))
	if a.ScannedFiles < a.EligibleFiles {
		summary = fmt.Sprintf("~%s est. lines (%s/%s files sampled)", number(p.TotalLines), number(a.ScannedFiles), number(a.EligibleFiles))
	}
	label(float64(left), 54, 11, "start", t.muted, fmt.Sprintf("%s · %s commits · %s → %s", summary, number(a.CommitCount), p.Earliest.Format("2006-01-02"), p.Latest.Format("2006-01-02")))
	b.WriteString(t.header(p, w))
	plot := fmt.Sprintf(`<rect x="%d" y="84" width="%d" height="%d" rx="%d"`, left, pw, height, radius)
	write(`<clipPath id="%splot">%s/></clipPath>%s fill="url(#%ssky)"/><g clip-path="url(#%splot)">`, id, plot, plot, id, id)
	s := newScene(p, box{float64(left), 84, float64(w - 26), float64(bottom)}, float64(height-headroom))
	b.WriteString(s.layers[sky].String())
	// Youngest first: each Stratum fills down to the floor and the next older
	// one covers it, so shared bedding planes leave no seams.
	for k := len(p.Buckets) - 1; k >= 0; k-- {
		texture := "sandstone"
		if k == 0 {
			texture = "bedrock"
		} else if k%3 == 1 {
			texture = "shale"
		}
		color, _ := t.colors(k, len(p.Buckets))
		path := fmt.Sprintf("M%.1f %.1fL%sH%.1fV%.1fH%.1fZ", s.left-4, s.at(k+1, s.left), s.trace(k + 1)[1:], s.right+4, s.bottom+4, s.left-4)
		write(`<g class="stratum-band" data-lines="%d"><path d="%s" fill="%s" stroke="%s" stroke-opacity="%g"/><path d="%s" fill="url(#%s%s)"/></g>`, p.Buckets[k].Lines, path, color, t.contour, t.contourOpacity, path, id, texture)
	}
	for _, x := range s.knots[1 : len(s.knots)-1] {
		if s.clear(x-1, s.bottom-8, x+1, s.bottom) {
			write(`<path d="M%.1f %.1fV%d" stroke="%s" opacity=".15" stroke-dasharray="3 4"/>`, x, s.ground(x), bottom, t.contour)
		}
	}
	for _, l := range []layer{edifice, underground, surface} {
		b.WriteString(s.layers[l].String())
	}
	write(`<path class="groundline" d="%s" fill="none" stroke="%s" stroke-width="%g" opacity=".92" stroke-linejoin="round"/>`, s.trace(len(p.Buckets)), t.groundline, t.groundWidth)
	b.WriteString(s.layers[crater].String())
	var legend strings.Builder
	for k, bucket := range p.Buckets {
		tag, text := "", bucket.Label
		if k == 0 {
			tag, text = " · bedrock", "BEDROCK · "+text
		} else if k == len(p.Buckets)-1 {
			tag = " · surface"
		}
		color, ink := t.colors(k, len(p.Buckets))
		x, y, room := s.labelSpot(k, text)
		if cx, cy, better := s.labelSpot(k, strings.Split(text, " · ")[0]); better > 1.5*room {
			text, x, y, room = strings.Split(text, " · ")[0], cx, cy, better
		}
		if room > 0 {
			label(x, y, 10, "middle", ink, text)
		}
		lx, ly := left+(k%perRow)*pw/perRow, bottom+58+(k/perRow)*30
		fmt.Fprintf(&legend, `<rect x="%d" y="%d" width="12" height="12" rx="2" fill="%s"/><text x="%d" y="%d" font-size="10.5" font-weight="600" fill="%s">%s</text><text x="%d" y="%d" font-size="9" fill="%s">%s (%.1f%%)</text>`, lx, ly, color, lx+17, ly+10, t.text, escape(bucket.Label+tag), lx+17, ly+21, t.muted, number(bucket.Lines), 100*float64(bucket.Lines)/float64(p.TotalLines))
	}
	if play {
		write(`<g transform="translate(%d 94)"><rect width="354" height="22" rx="11" fill="%s" fill-opacity=".82" stroke="%s"/><text x="177" y="14.5" text-anchor="middle" font-size="9" fill="%s">Volcano = %dd churn · Fault = high fix%% · Fossils = oldest</text></g>`, w-390, t.bg, t.border, t.muted, p.WindowDays)
	}
	write(`</g>%s fill="none" stroke="%s"/>`, plot, t.border)
	for i, c := range p.Columns {
		x := s.knots[i+1]
		write(`<g data-col="%s"><title>%s · %d lines · %d commits · %d fixes</title>`, escape(c.Name), escape(c.Name), c.TotalLines, c.RecentCommits, c.RecentFixes)
		label(x, float64(bottom+18), 11, "middle", t.text, shorten(c.Name, int(s.step/7)))
		label(x, float64(bottom+33), 9.5, "middle", t.muted, number(c.TotalLines)+" ln")
		b.WriteString("</g>")
	}
	axis := float64(left - 16)
	write(`<path d="M%d %d V%d M%d %d H%d" stroke="%s"/>`, left-10, 84+headroom, bottom-4, left, bottom+50, w-26, t.border)
	label(axis, float64(90+headroom), 9.5, "end", t.muted, "NEW")
	label(axis, float64(102+headroom), 8.5, "end", t.muted, p.Latest.Format("2006-01"))
	label(axis, float64(bottom-14), 9.5, "end", t.accent, "OLD")
	label(axis, float64(bottom-2), 8.5, "end", t.muted, p.Earliest.Format("2006-01"))
	scale := "√LOC"
	if p.Scale == model.ScaleStratigraphic {
		scale = "100%"
	}
	label(axis, float64(84+headroom+bottom)/2, 8.5, "end", t.muted, scale)
	b.WriteString(legend.String())
	b.WriteString("</svg>")
	return b.String()
}
