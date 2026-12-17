package svgrender

import (
	"fmt"
	"math"
	"strconv"

	"github.com/hashi-yu/git-strata/internal/model"
)

// material colours the faceted ground: low flats, hot or high ground, bare rock.
type material struct{ low, high, rock, ice string }

type mood struct {
	sky           [3]string // zenith to horizon
	haze          [2]string // far and near backdrop ridges
	accent, crust string
	ground        material
}

type theme struct {
	night                         bool
	bg, panel, border             string
	text, muted                   string
	lava, glow, hot, basalt, dike string
	fossil, plinth, shadow        string
	contact                       float64 // opacity of the lines between Strata
	tone                          float64 // lightness swing between Ribbons; more would reach another era's colour
	bands                         [model.EraCount]string
	moods                         map[model.Biome]mood
}

// pick returns the colour for daylight or night scenery.
func (t theme) pick(day, night string) string {
	if t.night {
		return night
	}
	return day
}

var themes = map[model.ThemeName]theme{
	model.ThemeEarth: {
		bg: "#F7F3EA", panel: "#EFE8D8", border: "#D6C8B2", text: "#2B2118", muted: "#6E5D4F",
		lava: "#E85D2A", glow: "#FFB04E", hot: "#FFE9A8", basalt: "#54464A", dike: "#1F1A1D",
		fossil: "#E9DFCC", plinth: "#8C7B68", shadow: "#5B4636", contact: .28, tone: .11,
		bands: [model.EraCount]string{"#32373E", "#5E483A", "#96522F", "#CF8549", "#EBC67C", "#C6CF7C"},
		moods: map[model.Biome]mood{
			model.BiomeVolcanic:  {[3]string{"#A98A86", "#DDAE92", "#F6D9B0"}, [2]string{"#C39A8C", "#A67C74"}, "#B5301C", "#3E3532", material{low: "#86855A", high: "#5E504B", rock: "#4B403E"}},
			model.BiomeTemperate: {[3]string{"#8FC3EA", "#C4E1F3", "#EAF4EF"}, [2]string{"#A9CCD2", "#86B5AC"}, "#2F6B3A", "#3F6B2E", material{low: "#94C560", high: "#5F9F49", rock: "#8C9066"}},
			model.BiomeAlpine:    {[3]string{"#6F9FD3", "#A9C9E8", "#E6F0F8"}, [2]string{"#B3C8DF", "#8FACCB"}, "#2B5C94", "#5B6672", material{low: "#93A77C", high: "#F6FAFD", rock: "#848E9B", ice: "#BFE1EE"}},
			model.BiomeArid:      {[3]string{"#E9A45F", "#F5C88B", "#FBE6BE"}, [2]string{"#E3AC7B", "#CF8A5C"}, "#A8481C", "#8A4B27", material{low: "#E2A968", high: "#D9945A", rock: "#B9683A"}},
			model.BiomeMeadow:    {[3]string{"#8ED3F7", "#CBECFA", "#FFF8D6"}, [2]string{"#BFE3B4", "#9BD08A"}, "#3E8E2F", "#5BA03A", material{low: "#A6D95E", high: "#8ACB4B", rock: "#86BE52"}},
		},
	},
	model.ThemeObsidian: {
		night: true,
		bg:    "#0D1117", panel: "#161B22", border: "#30363D", text: "#E6EDF3", muted: "#9AA5B1",
		lava: "#FF5A26", glow: "#FFB84D", hot: "#FFF0B8", basalt: "#4A3D42", dike: "#0B080A",
		fossil: "#D2DFEE", plinth: "#3A414C", shadow: "#000000", contact: .28, tone: .088,
		bands: [model.EraCount]string{"#232B3A", "#2B4F6E", "#2E7474", "#B4602F", "#E5A34B", "#DDDF7C"},
		moods: map[model.Biome]mood{
			model.BiomeVolcanic:  {[3]string{"#150B10", "#3A1518", "#6A281C"}, [2]string{"#4A1D1C", "#2F1317"}, "#FF6B3A", "#F0653A", material{low: "#555338", high: "#43363A", rock: "#2E2529"}},
			model.BiomeTemperate: {[3]string{"#071427", "#0E2A45", "#1B4B5E"}, [2]string{"#1C4757", "#143744"}, "#5FD08A", "#6FCB8A", material{low: "#4F8F4E", high: "#2F6E48", rock: "#47604E"}},
			model.BiomeAlpine:    {[3]string{"#0B1037", "#1D2C66", "#4A68A6"}, [2]string{"#3B5294", "#293C78"}, "#8FB8FF", "#C9D8F0", material{low: "#49685F", high: "#CFDDF2", rock: "#56647F", ice: "#6FB4DE"}},
			model.BiomeArid:      {[3]string{"#1B1030", "#5A2A3E", "#B45C38"}, [2]string{"#7E3B3A", "#4E2430"}, "#FFA35C", "#E79A5C", material{low: "#B8703F", high: "#A66036", rock: "#74392A"}},
			model.BiomeMeadow:    {[3]string{"#10304E", "#2B6C86", "#E3B778"}, [2]string{"#3F7F72", "#2E6658"}, "#9BE36A", "#A8E070", material{low: "#6DB04C", high: "#529A48", rock: "#4C8A44"}},
		},
	},
	model.ThemeAtlas: {
		bg: "#FFFFFF", panel: "#F6F8FA", border: "#C9D1D9", text: "#1B2530", muted: "#56636F",
		lava: "#D9532C", glow: "#F3A24F", hot: "#FFEDB8", basalt: "#7D7276", dike: "#2C2A30",
		fossil: "#FFFFFF", plinth: "#8D97A1", shadow: "#8593A0", contact: .5, tone: .08,
		bands: [model.EraCount]string{"#55667F", "#7F9CB9", "#8DBDBB", "#DB9468", "#F2D28C", "#C9D78F"},
		moods: map[model.Biome]mood{
			model.BiomeVolcanic:  {[3]string{"#EFDFD9", "#F8EEE9", "#FFFFFF"}, [2]string{"#E3CFC8", "#D3B9B0"}, "#A63A1E", "#3A3A40", material{low: "#C6C2A0", high: "#A39894", rock: "#8A807C"}},
			model.BiomeTemperate: {[3]string{"#D5E7F1", "#EBF4F8", "#FFFFFF"}, [2]string{"#D3E2E4", "#BCD3D0"}, "#2C6E49", "#3C6E47", material{low: "#C5DDA4", high: "#93BE86", rock: "#B8B79E"}},
			model.BiomeAlpine:    {[3]string{"#CFDEED", "#E7EFF7", "#FFFFFF"}, [2]string{"#CDD9E6", "#B4C6D9"}, "#2A5D8F", "#4E5D6C", material{low: "#C0CFAE", high: "#F7FAFD", rock: "#A9B2BD", ice: "#C6E4F0"}},
			model.BiomeArid:      {[3]string{"#F4DFC5", "#FAF0E1", "#FFFFFF"}, [2]string{"#EBD0B2", "#DDB894"}, "#9A4A1E", "#7E4B2C", material{low: "#EBCB9E", high: "#E0B684", rock: "#C99468"}},
			model.BiomeMeadow:    {[3]string{"#CDEAF7", "#E8F6FB", "#FFFFFF"}, [2]string{"#D3EBCB", "#B9DDAE"}, "#3B8132", "#55943E", material{low: "#CBE79E", high: "#B0D982", rock: "#A9CE88"}},
		},
	},
}

type rgb [3]float64

func parse(c string) rgb {
	n, _ := strconv.ParseUint(c[1:], 16, 32)
	return rgb{float64(n >> 16), float64(n >> 8 & 255), float64(n & 255)}
}

func (c rgb) String() string {
	var v [3]int
	for i, x := range c {
		v[i] = int(math.Round(min(255, max(0, x))))
	}
	return fmt.Sprintf("#%02x%02x%02x", v[0], v[1], v[2])
}

func mix(a, b string, f float64) string {
	x, y := parse(a), parse(b)
	for i := range x {
		x[i] += (y[i] - x[i]) * f
	}
	return x.String()
}

// shade darkens below 1 and lightens above it.
func shade(c string, f float64) string {
	if f <= 1 {
		return mix("#000000", c, f)
	}
	return mix(c, "#ffffff", min(1, (f-1)*1.6))
}

func luminance(c string) float64 {
	v := parse(c)
	return .2126*math.Pow(v[0]/255, 2.2) + .7152*math.Pow(v[1]/255, 2.2) + .0722*math.Pow(v[2]/255, 2.2)
}

// toLab and fromLab convert to OKLab, where equal steps look equal in every hue.
func toLab(c string) (l, a, b float64) {
	v := parse(c)
	for i, x := range v {
		if x /= 255; x <= .04045 {
			v[i] = x / 12.92
		} else {
			v[i] = math.Pow((x+.055)/1.055, 2.4)
		}
	}
	p := math.Cbrt(.4122214708*v[0] + .5363325363*v[1] + .0514459929*v[2])
	q := math.Cbrt(.2119034982*v[0] + .6806995451*v[1] + .1073969566*v[2])
	r := math.Cbrt(.0883024619*v[0] + .2817188376*v[1] + .6299787005*v[2])
	return .2104542553*p + .7936177850*q - .0040720468*r, 1.9779984951*p - 2.4285922050*q + .4505937099*r, .0259040371*p + .7827717662*q - .8086757660*r
}

func fromLab(l, a, b float64) string {
	cube := func(x float64) float64 { return x * x * x }
	p, q, r := cube(l+.3963377774*a+.2158037573*b), cube(l-.1055613458*a-.0638541728*b), cube(l-.0894841775*a-1.2914855480*b)
	v := rgb{4.0767416621*p - 3.3077115913*q + .2309699292*r, -1.2684380046*p + 2.6097574011*q - .3413193965*r, -.0041960863*p - .7034186147*q + 1.7076147010*r}
	for i, x := range v {
		if x <= .0031308 {
			v[i] = 255 * 12.92 * x
		} else {
			v[i] = 255 * (1.055*math.Pow(x, 1/2.4) - .055)
		}
	}
	return v.String()
}

// bandColor varies an era's colour over its bands: alternating steps for
// Ribbons, a quiet gradient for the unlabelled bedding of mature repositories.
func (t theme) bandColor(b model.StratumBand) string {
	base := t.bands[b.Era]
	if b.Of < 2 {
		return base
	}
	u := 2*float64(b.Index)/float64(b.Of-1) - 1 // -1 oldest, 1 youngest
	if !b.Ribbon {
		if u > 0 {
			return mix(base, "#ffffff", .13*u)
		}
		return mix(base, "#000000", -.15*u)
	}
	step := -1.0
	if (b.Of-1-b.Index)%2 == 0 {
		step = 1
	}
	drift := 0.0 // hue turns from ochre to fresh green as Ribbons get younger
	switch {
	case b.Era == model.EraTopsoil && u > 0:
		drift = 13 * u
	case b.Era == model.EraTopsoil:
		drift = -4 * u
	case u > 0:
		drift = 6 * u
	default:
		drift = -u
	}
	l, x, y := toLab(base)
	chroma, hue := math.Hypot(x, y), math.Atan2(y, x)+drift*math.Pi/180
	l = min(l, .95/(1+t.tone)) * (1 + t.tone*(.45*u+.55*step))
	return fromLab(l, chroma*math.Cos(hue), chroma*math.Sin(hue))
}
