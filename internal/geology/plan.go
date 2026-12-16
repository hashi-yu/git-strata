package geology

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/hashimoto/git-strata/internal/model"
)

func key(day time.Time, mode model.BucketMode) string {
	switch mode {
	case model.BucketYear:
		return day.Format("2006")
	case model.BucketQuarter:
		return fmt.Sprintf("%04d-Q%d", day.Year(), (day.Month()-1)/3+1)
	case model.BucketWeek:
		y, w := day.ISOWeek()
		return fmt.Sprintf("%04d-W%02d", y, w)
	default:
		return day.Format("2006-01")
	}
}

func buckets(days map[time.Time]int, mode model.BucketMode, total int) ([]model.Bucket, map[time.Time]int) {
	counts := map[string]int{}
	for d, n := range days {
		counts[key(d, mode)] += n
	}
	auto := mode == model.BucketAuto
	if auto && len(counts) < 6 {
		mode = model.BucketWeek
		clear(counts)
		for d, n := range days {
			counts[key(d, mode)] += n
		}
	}
	keys := slices.Sorted(maps.Keys(counts))
	var out []model.Bucket
	indices := map[string]int{}
	emit := func(chunk []string) {
		label := chunk[0]
		if len(chunk) > 1 {
			end := chunk[len(chunk)-1]
			if label[:4] == end[:4] {
				end = end[5:]
			}
			label += "–" + end
		}
		bucket := model.Bucket{Label: label}
		for _, k := range chunk {
			indices[k] = len(out)
			bucket.Lines += counts[k]
		}
		out = append(out, bucket)
	}
	if auto && len(keys) > 0 {
		// Reserve at least the newest half when forming Bedrock.
		end := 1
		if mode != model.BucketWeek {
			sum := counts[keys[0]]
			for end < len(keys)/2 && float64(sum) < .018*float64(total) {
				sum += counts[keys[end]]
				end++
			}
		}
		emit(keys[:end])
		keys = keys[end:]
		// Bound the README legend while preserving the four most recent periods.
		if len(keys) > 8 {
			older := len(keys) - 4
			for chunk := range 4 {
				emit(keys[chunk*older/4 : (chunk+1)*older/4])
			}
			keys = keys[older:]
		}
	}
	for _, k := range keys {
		emit([]string{k})
	}
	byDay := map[time.Time]int{}
	for d := range days {
		byDay[d] = indices[key(d, mode)]
	}
	return out, byDay
}

func BuildPlan(s model.Snapshot, cfg model.Config) model.ChartPlan {
	p := model.ChartPlan{Title: cmp.Or(cfg.Title, s.RepoName), Width: cfg.Width, Theme: cfg.Theme, Scale: cfg.Scale, Diorama: cfg.Diorama, Telemetry: s.Telemetry, WindowDays: cfg.WindowDays}
	days := map[time.Time]int{}
	totals := map[string]int{}
	recent, ancient := 0, 0
	head := s.Telemetry.HeadDate.UTC().Truncate(24 * time.Hour)
	recentStart, ancientEnd := head.AddDate(0, -2, 0), head.AddDate(-2, 0, 0)
	for _, m := range s.Modules {
		for d, n := range m.Lines {
			days[d] += n
			totals[m.Name] += n
			p.TotalLines += n
			if p.Earliest.IsZero() || d.Before(p.Earliest) {
				p.Earliest = d
			}
			if d.After(p.Latest) {
				p.Latest = d
			}
			if !d.Before(recentStart) {
				recent += n
			}
			if d.Before(ancientEnd) {
				ancient += n
			}
		}
	}
	bs, index := buckets(days, cfg.Buckets, p.TotalLines)
	p.Buckets = bs
	mods := slices.Clone(s.Modules)
	slices.SortFunc(mods, func(a, b model.ModuleSummary) int {
		name := cmp.Compare(a.Name, b.Name)
		size := cmp.Compare(totals[b.Name], totals[a.Name])
		switch cfg.Order {
		case model.OrderName:
			return name
		case model.OrderOldest:
			return cmp.Or(a.Fossil.Date.Compare(b.Fossil.Date), size, name)
		default:
			return cmp.Or(size, name)
		}
	})
	const limit = 9
	peak := 1
	for i, m := range mods {
		if i <= limit {
			name := m.Name
			if i == limit {
				name = "other"
			}
			p.Columns = append(p.Columns, model.Column{Name: name, Values: make([]int, len(bs))})
		}
		c := &p.Columns[min(i, limit)]
		c.TotalLines += totals[m.Name]
		c.Files += m.Files
		c.RecentCommits += m.RecentCommits
		c.RecentFixes += m.RecentFixes
		peak = max(peak, m.RecentCommits)
		if c.Fossil.Path == "" || m.Fossil.Date.Before(c.Fossil.Date) {
			c.Fossil = m.Fossil
		}
		for d, n := range m.Lines {
			c.Values[index[d]] += n
		}
	}
	for i := range p.Columns {
		c := &p.Columns[i]
		c.ChurnIntensity = min(1, float64(c.RecentCommits)/float64(peak))
		c.FixRatio = float64(c.RecentFixes) / float64(max(1, c.RecentCommits))
	}
	p.Classification = classify(s.Telemetry.RecentCommits, p.TotalLines, recent, ancient)
	if p.Diorama == model.DioramaPlayful {
		p.Landmarks = landmarks(p.Columns)
	}
	return p
}

// Classification uses surviving lines from the past two months and over two years ago.
func classify(commits, total, recent, ancient int) model.RepoClassification {
	switch {
	case commits >= 50 && recent*4 >= total:
		return model.ClassActiveVolcano
	case commits <= 1 && recent == 0:
		return model.ClassFrozenGlacier
	case ancient*2 >= total:
		return model.ClassAncientGranite
	case commits >= 5 && recent*2 >= total:
		return model.ClassRapidSedimentation
	default:
		return model.ClassSteadySediment
	}
}

func surface(c model.Column) []model.LandmarkKind {
	if c.ChurnIntensity >= .5 && c.RecentCommits >= 5 {
		return []model.LandmarkKind{model.LandmarkVolcano}
	}
	for _, part := range strings.Split(strings.ToLower(c.Name), "/") {
		switch part {
		case "test", "tests", "spec", "e2e", "__tests__":
			return []model.LandmarkKind{model.LandmarkSurveyRig}
		case "cloud", "infra", "k8s", "deploy":
			return []model.LandmarkKind{model.LandmarkCloud, model.LandmarkPineGrove}
		}
	}
	if c.RecentCommits == 0 {
		return []model.LandmarkKind{model.LandmarkGlacier}
	}
	return []model.LandmarkKind{model.LandmarkPineGrove}
}

func landmarks(cols []model.Column) []model.Landmark {
	var out []model.Landmark
	var fossils []int
	add := func(k model.LandmarkKind, i int) { out = append(out, model.Landmark{Kind: k, Column: i}) }
	primary, fault := -1, -1
	for i, c := range cols {
		for _, kind := range surface(c) {
			add(kind, i)
			if kind == model.LandmarkVolcano && (primary < 0 || c.RecentCommits > cols[primary].RecentCommits) {
				primary = i
			}
		}
		if c.Fossil.Path != "" {
			fossils = append(fossils, i)
		}
	}
	if primary >= 0 {
		add(model.LandmarkMagmaChamber, primary)
	}
	for i, c := range cols {
		if i != primary && c.RecentCommits >= 10 && c.FixRatio >= .55 && (fault < 0 || c.FixRatio > cols[fault].FixRatio) {
			fault = i
		}
	}
	if fault >= 0 {
		add(model.LandmarkFault, fault)
	}
	slices.SortFunc(fossils, func(i, j int) int {
		a, b := cols[i].Fossil, cols[j].Fossil
		return cmp.Or(a.Date.Compare(b.Date), cmp.Compare(a.Path, b.Path))
	})
	for rank, i := range fossils[:min(2, len(fossils))] {
		out = append(out, model.Landmark{Kind: model.LandmarkFossil, Column: i, Trilobite: rank == 1})
	}
	return out
}
