package svgrender

import (
	"fmt"
	"math"

	"github.com/hashimoto/git-strata/internal/model"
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
		palette:        [8]int{0x1F2937, 0x334E68, 0x486581, 0x627D98, 0xC07A4B, 0xD9A05B, 0xE9C98E, 0xDDE5D7},
	},
}

func (t theme) colors(i, n int) (string, string) {
	x := float64(i*7) / float64(max(1, n-1))
	j := min(int(x), 6)
	channel := func(shift int) int {
		a, b := t.palette[j]>>shift&255, t.palette[j+1]>>shift&255
		return a + int(math.Round(float64(b-a)*(x-float64(j))))
	}
	r, g, b := channel(16), channel(8), channel(0)
	ink := "#1F2937"
	if 299*r+587*g+114*b < 145000 {
		ink = "#F9FAFB"
	}
	return fmt.Sprintf("#%02X%02X%02X", r, g, b), ink
}

func (t theme) defs() string {
	return fmt.Sprintf(`
  <defs>
    <linearGradient id="gs-sky" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0%%" stop-color="%s"/>
      <stop offset="100%%" stop-color="%s"/>
    </linearGradient>
    <radialGradient id="gs-magma" cx="50%%" cy="85%%" r="60%%">
      <stop offset="0%%" stop-color="%s" stop-opacity="0.92"/>
      <stop offset="45%%" stop-color="%s" stop-opacity="0.62"/>
      <stop offset="100%%" stop-color="%s" stop-opacity="0"/>
    </radialGradient>
    <pattern id="gs-bedrock" width="12" height="12" patternUnits="userSpaceOnUse" patternTransform="rotate(35)">
      <path d="M 0 6 L 12 6 M 6 0 L 6 12" stroke="%s" stroke-opacity="0.16" stroke-width="0.9"/>
    </pattern>
    <pattern id="gs-sandstone" width="14" height="10" patternUnits="userSpaceOnUse">
      <circle cx="3" cy="3" r="0.8" fill="%s" fill-opacity="0.16"/>
      <circle cx="10" cy="7" r="0.7" fill="%s" fill-opacity="0.14"/>
      <circle cx="7" cy="2" r="0.6" fill="%s" fill-opacity="0.11"/>
    </pattern>
    <pattern id="gs-shale" width="16" height="6" patternUnits="userSpaceOnUse">
      <line x1="1" y1="3" x2="9" y2="3" stroke="%s" stroke-opacity="0.15" stroke-width="0.8"/>
      <line x1="12" y1="5" x2="15" y2="5" stroke="%s" stroke-opacity="0.12" stroke-width="0.7"/>
    </pattern>
  </defs>`, t.skyTop, t.skyBottom, t.lavaGlow, t.lava, t.lava, t.contour, t.contour, t.contour, t.contour, t.contour, t.contour)
}
