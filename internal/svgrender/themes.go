package svgrender

import (
	"fmt"
	"math"
	"strconv"

	"github.com/hashi-yu/git-strata/internal/model"
)

type theme struct {
	bg             string
	panelBg        string
	skyTop         string
	skyBottom      string
	text           string
	muted          string
	border         string
	contour        string
	accent         string
	lava           string
	lavaGlow       string
	smoke          string
	treeDark       string
	treeLight      string
	fossilStroke   string
	cloudFill      string
	ice            string
	groundline     string
	groundWidth    float64
	contourOpacity float64
	palette        [8]int
}

var themes = map[model.ThemeName]theme{
	model.ThemeEarth: {
		bg:             "#F7F3EA",
		panelBg:        "#EFE8D8",
		skyTop:         "#DCE7EE",
		skyBottom:      "#F5EFE2",
		text:           "#2B2118",
		muted:          "#6E5D4F",
		border:         "#D6C8B2",
		contour:        "#2B2118",
		contourOpacity: 0.3,
		accent:         "#B5421C",
		lava:           "#E85D2A",
		lavaGlow:       "#FF9E44",
		smoke:          "#78716C",
		treeDark:       "#3F6238",
		treeLight:      "#5C824D",
		fossilStroke:   "#F4EBD9",
		cloudFill:      "#FFFFFF",
		ice:            "#A8C6D4",
		groundline:     "#566E3D",
		groundWidth:    2.4,
		palette:        [8]int{0x32373E, 0x4F443F, 0x7A4F3A, 0xA85D3B, 0xC97F49, 0xDFA465, 0xE8C589, 0xB9C48B},
	},
	model.ThemeObsidian: {
		bg:             "#0D1117",
		panelBg:        "#161B22",
		skyTop:         "#0A101B",
		skyBottom:      "#131A26",
		text:           "#E6EDF3",
		muted:          "#8B949E",
		border:         "#30363D",
		contour:        "#E6EDF3",
		contourOpacity: 0.22,
		accent:         "#F0883E",
		lava:           "#FF5A26",
		lavaGlow:       "#FFB84D",
		smoke:          "#8B949E",
		treeDark:       "#2E6F5E",
		treeLight:      "#4EA88F",
		fossilStroke:   "#D2DFEE",
		cloudFill:      "#303A4A",
		ice:            "#7FA6C9",
		groundline:     "#F0883E",
		groundWidth:    2.0,
		palette:        [8]int{0x1E2430, 0x273549, 0x244C5A, 0x2D6A6A, 0x7A5638, 0xB86431, 0xE08E45, 0xF2C166},
	},
	model.ThemeAtlas: {
		bg:             "#FFFFFF",
		panelBg:        "#F3F4F6",
		skyTop:         "#EEF4FA",
		skyBottom:      "#FFFFFF",
		text:           "#111827",
		muted:          "#4B5563",
		border:         "#9CA3AF",
		contour:        "#111827",
		contourOpacity: 0.68,
		accent:         "#1D4ED8",
		lava:           "#DC2626",
		lavaGlow:       "#F97316",
		smoke:          "#6B7280",
		treeDark:       "#2F5D50",
		treeLight:      "#4C8472",
		fossilStroke:   "#F9FAFB",
		cloudFill:      "#E5ECF4",
		ice:            "#A3BFDA",
		groundline:     "#1D4ED8",
		groundWidth:    2.0,
		palette:        [8]int{0x1F2937, 0x334E68, 0x486581, 0x627D98, 0xC07A4B, 0xD9A05B, 0xE9C98E, 0xDDE5D7},
	},
}

const darkInk = "#1F2937"

func (t theme) colors(i, n int) (string, string) {
	x := float64(i*7) / float64(max(1, n-1))
	j := min(int(x), 6)
	channel := func(shift int) int {
		a, b := t.palette[j]>>shift&255, t.palette[j+1]>>shift&255
		return a + int(math.Round(float64(b-a)*(x-float64(j))))
	}
	r, g, b := channel(16), channel(8), channel(0)
	ink := darkInk
	if 299*r+587*g+114*b < 145000 {
		ink = "#F9FAFB"
	}
	return fmt.Sprintf("#%02X%02X%02X", r, g, b), ink
}

// blend mixes two #RRGGBB colors; f is the share of b.
func blend(a, b string, f float64) string {
	x, _ := strconv.ParseInt(a[1:], 16, 32)
	y, _ := strconv.ParseInt(b[1:], 16, 32)
	var out int64
	for shift := 16; shift >= 0; shift -= 8 {
		p, q := float64(x>>shift&255), float64(y>>shift&255)
		out = out<<8 | int64(math.Round(p+(q-p)*f))
	}
	return fmt.Sprintf("#%06X", out)
}

// tones are Landmark colors mixed from the theme, so rock, wood and ice stay in
// the same family as the Strata they touch.
type tones struct {
	basalt, dike, seam, bark, iceLight, iceShade string
}

func (t theme) tones() tones {
	hex := func(i int) string { return fmt.Sprintf("#%06X", t.palette[i]) }
	return tones{
		basalt:   blend(hex(1), hex(2), .15),
		dike:     blend(hex(0), "#000000", .3),
		seam:     blend(blend(hex(0), "#000000", .3), t.lava, .2),
		bark:     blend(hex(1), hex(2), .6),
		iceLight: blend(t.ice, "#FFFFFF", .72),
		iceShade: blend(t.ice, hex(1), .35),
	}
}

func stop(offset int, color string, opacity float64) string {
	return fmt.Sprintf(`<stop offset="%d%%" stop-color="%s" stop-opacity="%g"/>`, offset, color, opacity)
}

func (t theme) defs(id string) string {
	basalt := t.tones().basalt
	return `<defs>` +
		`<linearGradient id="` + id + `sky" x1="0" y1="0" x2="0" y2="1">` + stop(0, t.skyTop, 1) + stop(100, t.skyBottom, 1) + `</linearGradient>` +
		`<radialGradient id="` + id + `magma">` + stop(0, t.lavaGlow, .9) + stop(45, t.lava, .5) + stop(100, t.lava, 0) + `</radialGradient>` +
		`<linearGradient id="` + id + `flank">` + stop(0, basalt, 0) + stop(24, basalt, 1) + stop(76, basalt, 1) + stop(100, basalt, 0) + `</linearGradient>` +
		`<radialGradient id="` + id + `smoke">` + stop(0, t.smoke, .4) + stop(55, t.smoke, .24) + stop(100, t.smoke, 0) + `</radialGradient>` +
		`<linearGradient id="` + id + `cloud" x1="0" y1="0" x2="0" y2="1">` + stop(0, t.cloudFill, .95) + stop(100, t.cloudFill, .25) + `</linearGradient>` +
		fmt.Sprintf(`<pattern id="%[1]sbedrock" width="12" height="12" patternUnits="userSpaceOnUse" patternTransform="rotate(35)"><path d="M0 6H12M6 0V12" stroke="%[2]s" stroke-opacity=".16" stroke-width=".9"/></pattern>`+
			`<pattern id="%[1]ssandstone" width="14" height="10" patternUnits="userSpaceOnUse"><g fill="%[2]s"><circle cx="3" cy="3" r=".8" fill-opacity=".16"/><circle cx="10" cy="7" r=".7" fill-opacity=".14"/><circle cx="7" cy="2" r=".6" fill-opacity=".11"/></g></pattern>`+
			`<pattern id="%[1]sshale" width="16" height="6" patternUnits="userSpaceOnUse"><g stroke="%[2]s"><path d="M1 3H9" stroke-opacity=".15" stroke-width=".8"/><path d="M12 5H15" stroke-opacity=".12" stroke-width=".7"/></g></pattern>`, id, t.contour) + `</defs>`
}

// volcanoDefs are only worth their bytes in charts that draw Landmarks.
func (t theme) volcanoDefs(id string) string {
	ink := t.tones()
	basalt, hot := ink.basalt, blend(t.lavaGlow, "#FFFFFF", .6)
	return `<defs>` +
		// The far crater wall is lit from below, the cone from the west.
		`<linearGradient id="` + id + `wall" x1="0" y1="0" x2="0" y2="1">` + stop(0, blend(basalt, t.lava, .12), 1) + stop(35, blend(ink.dike, t.lava, .3), 1) + stop(62, blend(ink.dike, t.lava, .75), 1) + stop(100, t.lavaGlow, 1) + `</linearGradient>` +
		`<linearGradient id="` + id + `cone">` + stop(0, blend(basalt, "#FFFFFF", .2), 1) + stop(44, blend(basalt, "#FFFFFF", .13), 1) + stop(54, blend(basalt, ink.dike, .4), 1) + stop(100, blend(basalt, ink.dike, .58), 1) + `</linearGradient>` +
		// Lava cools from the lake down the tongue. The conduit core is hottest at both ends.
		`<linearGradient id="` + id + `melt" x1="0" y1="0" x2="0" y2="1">` + stop(0, hot, 1) + stop(40, t.lavaGlow, 1) + stop(100, t.lava, 1) + `</linearGradient>` +
		`<linearGradient id="` + id + `tongue">` + stop(0, hot, 1) + stop(28, t.lavaGlow, 1) + stop(60, t.lava, 1) + stop(100, blend(t.lava, ink.dike, .5), 1) + `</linearGradient>` +
		`<linearGradient id="` + id + `heat" x1="0" y1="0" x2="0" y2="1">` + stop(0, t.lavaGlow, 0) + stop(9, t.lavaGlow, .8) + stop(35, t.lavaGlow, .4) + stop(65, t.lavaGlow, .55) + stop(100, t.lavaGlow, .9) + `</linearGradient>` +
		// Pores and flecks come from basalt, not contour, which is pale in dark themes.
		fmt.Sprintf(`<pattern id="%sscoria" width="13" height="11" patternUnits="userSpaceOnUse"><g fill="none" stroke-linecap="round"><path d="M2 2.4l.7.2M6.8 1.3h.1M10.6 3.7l.6-.4M4.6 5.5h.1M8.3 6.9l.8.3M1.3 8.1l.4-.5M11.8 8.9h.1M5.7 9.6l.7-.2" stroke="%[2]s" stroke-opacity=".8"/><path d="M3 3.5l.5.1M7.6 2.2h.1M11.3 4.6h.1M5.3 6.4l.4.1M9.4 8.1h.1M2.1 9.1h.1" stroke="%[3]s" stroke-width=".7" stroke-opacity=".6"/><path d="M6.2 3.4l1.3.9 1.2-.2M.6 5.6l1.3.6" stroke="%[2]s" stroke-width=".5" stroke-opacity=".7"/></g></pattern></defs>`, id, ink.dike, blend(basalt, "#FFFFFF", .55))
}
