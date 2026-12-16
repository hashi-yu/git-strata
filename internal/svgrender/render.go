package svgrender

import (
	"encoding/xml"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hashimoto/git-strata/internal/model"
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

type point struct{ x, y float64 }

func curve(start string, points []point) string {
	var b strings.Builder
	prev := points[0]
	fmt.Fprintf(&b, "%s%.1f %.1f", start, prev.x, prev.y)
	for _, p := range points[1:] {
		mid := (prev.x + p.x) / 2
		fmt.Fprintf(&b, " C%.1f %.1f %.1f %.1f %.1f %.1f", mid, prev.y, mid, p.y, p.x, p.y)
		prev = p
	}
	return b.String()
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

func Render(p model.ChartPlan) string {
	t := themes[p.Theme]
	play := p.Diorama == model.DioramaPlayful
	w := max(p.Width, 960)
	left, radius := 64, 6
	if p.Theme == model.ThemeAtlas {
		left, radius = 84, 0
	}
	height, sky := 310, 16
	if play {
		height, sky = 344, 62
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
	b.WriteString(t.defs())
	write(`<rect width="%d" height="%d" rx="12" fill="%s" stroke="%s"/><text x="%d" y="34" font-family="system-ui,sans-serif" font-size="20" font-weight="750" fill="%s">%s</text>`, w, h, t.bg, t.border, left, t.text, escape(shorten(p.Title, (w-left-410)/14)+" — Code Strata"))
	a := p.Telemetry
	summary := fmt.Sprintf("%s surviving lines across %s files", number(p.TotalLines), number(a.ScannedFiles))
	if a.ScannedFiles < a.EligibleFiles {
		summary = fmt.Sprintf("~%s est. lines (%s/%s files sampled)", number(p.TotalLines), number(a.ScannedFiles), number(a.EligibleFiles))
	}
	label(float64(left), 54, 11, "start", t.muted, fmt.Sprintf("%s · %s commits · %s → %s", summary, number(a.CommitCount), p.Earliest.Format("2006-01-02"), p.Latest.Format("2006-01-02")))
	b.WriteString(t.header(p, w))
	plot := fmt.Sprintf(`<rect x="%d" y="84" width="%d" height="%d" rx="%d"`, left, pw, height, radius)
	write(`<clipPath id="gs-plot">%s/></clipPath>%s fill="url(#gs-sky)"/><g clip-path="url(#gs-plot)">`, plot, plot)
	n := len(p.Columns)
	step := float64(pw) / float64(max(1, n))
	peak := 1
	for _, c := range p.Columns {
		peak = max(peak, c.TotalLines)
	}
	base := make([]point, n+2)
	heights := make([]float64, n)
	for i, c := range p.Columns {
		x := float64(i)
		wave := math.Sin(x*1.25+.5)*.038 + math.Cos(x*.72)*.024
		fraction := .90 + wave
		if p.Scale == model.ScaleElevation {
			fraction = min(.98, .24+.70*math.Sqrt(float64(c.TotalLines)/float64(peak))+.75*wave)
		}
		heights[i] = fraction * float64(height-sky)
		base[i+1] = point{float64(left) + (x+.5)*step, float64(bottom)}
	}
	base[0] = point{float64(left), float64(bottom)}
	base[n+1] = point{float64(w - 26), float64(bottom)}
	cumulative := make([]int, n)
	var legend strings.Builder
	for k, bucket := range p.Buckets {
		top := slices.Clone(base)
		best, thick := 0, 0.
		for i, c := range p.Columns {
			cumulative[i] += c.Values[k]
			fraction := float64(cumulative[i]) / float64(c.TotalLines)
			y := float64(bottom) - heights[i]*fraction
			top[i+1].y = y
			if d := base[i+1].y - y; d > thick {
				best, thick = i+1, d
			}
		}
		top[0].y = top[1].y
		top[n+1].y = top[n].y
		slices.Reverse(base)
		path := curve("M", top) + curve("L", base) + "Z"
		slices.Reverse(base)
		texture, tag := "sandstone", ""
		if k == 0 {
			texture = "bedrock"
			tag = " · bedrock"
		} else if k%3 == 1 {
			texture = "shale"
		}
		if k > 0 && k == len(p.Buckets)-1 {
			tag = " · surface"
		}
		color, ink := t.colors(k, len(p.Buckets))
		write(`<g class="stratum-band" data-lines="%d"><path d="%s" fill="%s" stroke="%s" stroke-opacity="%g"/><path d="%s" fill="url(#gs-%s)"/></g>`, bucket.Lines, path, color, t.contour, t.contourOpacity, path, texture)
		if thick >= 24 {
			text := bucket.Label
			if k == 0 {
				text = "BEDROCK · " + text
			}
			if float64(len(text)*6) > step {
				text = bucket.Label
				if k == 0 {
					text = "BEDROCK"
				}
			}
			label(top[best].x, (top[best].y+base[best].y)/2+4, 10, "middle", ink, text)
		}
		base = top
		x, y := left+(k%perRow)*pw/perRow, bottom+58+(k/perRow)*30
		fmt.Fprintf(&legend, `<rect x="%d" y="%d" width="12" height="12" rx="2" fill="%s"/><text x="%d" y="%d" font-size="10.5" font-weight="600" fill="%s">%s</text><text x="%d" y="%d" font-size="9" fill="%s">%s (%.1f%%)</text>`, x, y, color, x+17, y+10, t.text, escape(bucket.Label+tag), x+17, y+21, t.muted, number(bucket.Lines), 100*float64(bucket.Lines)/float64(p.TotalLines))
	}
	for _, q := range base[1 : n+1] {
		write(`<path d="M%.1f %.1f V%d" stroke="%s" opacity=".15" stroke-dasharray="3 4"/>`, q.x, q.y, bottom, t.contour)
	}
	stroke, weight := t.accent, 1.7
	if p.Theme == model.ThemeEarth {
		stroke, weight = "#566E3D", 2.6
	}
	write(`<path d="%s" fill="none" stroke="%s" stroke-width="%g" opacity=".88"/>`, curve("M", base), stroke, weight)
	if play {
		for _, l := range p.Landmarks {
			q := base[l.Column+1]
			b.WriteString(t.landmark(l, q.x, q.y, float64(bottom), p.Columns[l.Column].ChurnIntensity))
		}
		write(`<g transform="translate(%d 94)"><rect width="354" height="22" rx="11" fill="%s" fill-opacity=".82" stroke="%s"/><text x="177" y="14.5" text-anchor="middle" font-size="9" fill="%s">Volcano = %dd churn · Fault = high fix%% · Fossils = oldest</text></g>`, w-390, t.bg, t.border, t.muted, p.WindowDays)
	}
	write(`</g>%s fill="none" stroke="%s"/>`, plot, t.border)
	for i, c := range p.Columns {
		x := base[i+1].x
		write(`<g data-col="%s"><title>%s · %d lines · %d commits · %d fixes</title>`, escape(c.Name), escape(c.Name), c.TotalLines, c.RecentCommits, c.RecentFixes)
		label(x, float64(bottom+18), 11, "middle", t.text, shorten(c.Name, int(step/7)))
		label(x, float64(bottom+33), 9.5, "middle", t.muted, number(c.TotalLines)+" ln")
		b.WriteString("</g>")
	}
	axis := float64(left - 16)
	write(`<path d="M%d %d V%d M%d %d H%d" stroke="%s"/>`, left-10, 84+sky, bottom-4, left, bottom+50, w-26, t.border)
	label(axis, float64(90+sky), 9.5, "end", t.muted, "NEW")
	label(axis, float64(102+sky), 8.5, "end", t.muted, p.Latest.Format("2006-01"))
	label(axis, float64(bottom-14), 9.5, "end", t.accent, "OLD")
	label(axis, float64(bottom-2), 8.5, "end", t.muted, p.Earliest.Format("2006-01"))
	scale := "√LOC"
	if p.Scale == model.ScaleStratigraphic {
		scale = "100%"
	}
	label(axis, float64(84+sky+bottom)/2, 8.5, "end", t.muted, scale)
	b.WriteString(legend.String())
	b.WriteString("</svg>")
	return b.String()
}
