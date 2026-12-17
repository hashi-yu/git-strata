package geology

import (
	"cmp"
	"fmt"
	"slices"
	"time"

	"github.com/hashi-yu/git-strata/internal/model"
)

// layer is a run of adjacent age units inside one era.
type layer struct {
	era      model.AgeEra
	from, to int // unit keys, older first
	lines    int
	days     []time.Time
}

// scale cuts ages into units. A smaller key is older.
type scale struct {
	key   func(day time.Time, age int) int
	label func(from, to int) string
}

// mature adds quiet bedding inside the old eras. It is not labelled.
var mature = edges(0, 7, 30, 61, 92, 183, 365, 548, 730, 1096, 1461, 1826, 2191, 2922, 3653)

// edges builds a scale from the youngest age of every unit.
func edges(starts ...int) scale {
	return scale{key: func(_ time.Time, age int) int {
		i := len(starts) - 1
		for age < starts[i] {
			i--
		}
		return -i
	}}
}

var whole = scale{key: func(time.Time, int) int { return 0 }}

// weeks uses calendar weeks, keyed by their Monday.
var weeks = scale{
	key: func(day time.Time, _ int) int {
		return int(day.Unix()/86400) - (int(day.Weekday())+6)%7
	},
	label: func(from, to int) string {
		week := func(monday int) int {
			_, w := time.Unix(int64(monday)*86400, 0).UTC().ISOWeek()
			return w
		}
		if from == to {
			return fmt.Sprintf("W%02d", week(from))
		}
		return fmt.Sprintf("W%02d–%02d", week(from), week(to))
	},
}

// months uses two-week units for Topsoil and months for Young sandstone.
var months = func() scale {
	starts := []int{0, 15, 30, 61, 92, 122, 152, 183}
	names := []string{"0", "2", "1", "2", "3", "4", "5", "6"} // where each unit starts: weeks, then months
	s := edges(starts...)
	s.label = func(from, to int) string {
		older, newer := -from, -to
		if newer < 2 {
			return names[newer] + "–" + []string{"2", "4"}[older] + "w"
		}
		return names[newer] + "–" + names[older+1]
	}
	return s
}()

// strata cuts the surviving lines into bands, oldest first, and maps every day
// to its band. Only young repositories get labelled Ribbons, and only from real
// dates: when everything was written within a week there is one honest band.
func strata(days map[time.Time]int, asOf time.Time, span int) (model.RibbonMode, []model.StratumBand, map[time.Time]int) {
	var first, last time.Time
	total := 0
	for d, n := range days {
		if first.IsZero() || d.Before(first) {
			first = d
		}
		if d.After(last) {
			last = d
		}
		total += n
	}
	mode, s := model.RibbonNone, mature
	switch {
	case span > 365:
	case daysBetween(first, last) < 7:
		s = whole
	case span <= 56:
		mode, s = model.RibbonWeeks, weeks
	default:
		mode, s = model.RibbonMonths, months
	}

	var layers []layer
	index := map[[2]int]int{}
	for d, n := range days {
		age := daysBetween(d, asOf)
		e := eraOf(age)
		k := [2]int{int(e), s.key(d, age)}
		i, ok := index[k]
		if !ok {
			i = len(layers)
			index[k] = i
			layers = append(layers, layer{era: e, from: k[1], to: k[1]})
		}
		layers[i].lines += n
		layers[i].days = append(layers[i].days, d)
	}
	slices.SortFunc(layers, func(a, b layer) int { return cmp.Or(cmp.Compare(a.era, b.era), cmp.Compare(a.from, b.from)) })
	layers = thicken(layers, total)

	count := [model.EraCount]int{}
	for _, l := range layers {
		count[l.era]++
	}
	if count[model.EraYoungSandstone] < 2 && count[model.EraTopsoil] < 2 {
		mode = model.RibbonNone
	}
	var bands []model.StratumBand
	byDay := map[time.Time]int{}
	seen := [model.EraCount]int{}
	for i, l := range layers {
		b := model.StratumBand{Era: l.era, Label: eras[l.era].span, Lines: l.lines, Index: seen[l.era], Of: count[l.era]}
		if mode != model.RibbonNone && b.Of > 1 {
			b.Ribbon, b.Label = true, s.label(l.from, l.to)
		}
		seen[l.era]++
		bands = append(bands, b)
		for _, d := range l.days {
			byDay[d] = i
		}
	}
	return mode, bands, byDay
}

// thicken merges layers too thin to see into a neighbour of the same era.
func thicken(layers []layer, total int) []layer {
	for {
		thin := -1
		for i, l := range layers {
			mate := i > 0 && layers[i-1].era == l.era || i+1 < len(layers) && layers[i+1].era == l.era
			if mate && float64(l.lines) < .012*float64(total) && (thin < 0 || l.lines < layers[thin].lines) {
				thin = i
			}
		}
		if thin < 0 {
			return layers
		}
		a := thin - 1
		if a < 0 || layers[a].era != layers[thin].era || thin+1 < len(layers) && layers[thin+1].era == layers[thin].era && layers[thin+1].lines > layers[a].lines {
			a = thin
		}
		layers[a].to = layers[a+1].to
		layers[a].lines += layers[a+1].lines
		layers[a].days = append(layers[a].days, layers[a+1].days...)
		layers = slices.Delete(layers, a+1, a+2)
	}
}
