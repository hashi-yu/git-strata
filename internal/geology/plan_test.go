package geology

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/hashimoto/git-strata/internal/model"
)

func TestBuckets(t *testing.T) {
	days := map[time.Time]int{}
	for i, n := range []int{1, 17, 1, 1, 1, 979} {
		days[time.Date(2021, time.Month(1+i), 1, 0, 0, 0, 0, time.UTC)] = n
	}
	for mode, want := range map[model.BucketMode]model.Bucket{
		model.BucketAuto: {Label: "2021-01–02", Lines: 18}, model.BucketYear: {Label: "2021", Lines: 1000}, model.BucketQuarter: {Label: "2021-Q1", Lines: 19}, model.BucketMonth: {Label: "2021-01", Lines: 1}, model.BucketWeek: {Label: "2020-W53", Lines: 1},
	} {
		bs, _ := buckets(days, mode, 1000)
		if bs[0] != want || mode == model.BucketAuto && len(bs) != 5 {
			t.Fatal(mode, bs)
		}
	}
	b, _ := buckets(map[time.Time]int{time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC): 1}, model.BucketAuto, 1)
	if b[0].Label != "2020-W53" {
		t.Fatal(b)
	}
}

func TestOrder(t *testing.T) {
	s := model.Snapshot{}
	for i := range 11 {
		d := time.Date(2000, 1, 1+(i+1)%11, 0, 0, 0, 0, time.UTC)
		name := fmt.Sprintf("%02d", i)
		s.Modules = append(s.Modules, model.ModuleSummary{Name: name, Fossil: model.FossilCandidate{Path: name, Date: d}, Lines: map[time.Time]int{d: 1 + (i+2)%11}})
	}
	cfg := model.DefaultConfig()
	for order, first := range map[model.SortOrder]string{model.OrderName: "00", model.OrderSize: "08", model.OrderOldest: "10"} {
		cfg.Order = order
		p := BuildPlan(s, cfg)
		if len(p.Columns) != 10 || p.Columns[0].Name != first || p.Columns[9].Name != "other" || p.TotalLines != 66 || !reflect.DeepEqual(p, BuildPlan(s, cfg)) {
			t.Fatal(order, p)
		}
		if order == model.OrderSize && p.Columns[9].TotalLines != 3 {
			t.Fatal(p.Columns)
		}
	}
}

func TestLandmarks(t *testing.T) {
	cols := []model.Column{
		{Name: "test", RecentCommits: 40, ChurnIntensity: 1, FixRatio: 1},
		{Name: "api", RecentCommits: 20, ChurnIntensity: .5, FixRatio: .55},
		{Name: "src/tests", Fossil: model.FossilCandidate{Path: "b"}},
		{Name: "infra", RecentCommits: 2, Fossil: model.FossilCandidate{Path: "a"}},
		{Name: "dormant"},
		{Name: "contest", RecentCommits: 4, ChurnIntensity: 1, FixRatio: 1},
	}
	got := landmarks(cols)
	want := []model.Landmark{
		{Kind: model.LandmarkVolcano, Column: 0}, {Kind: model.LandmarkVolcano, Column: 1},
		{Kind: model.LandmarkSurveyRig, Column: 2}, {Kind: model.LandmarkCloud, Column: 3}, {Kind: model.LandmarkPineGrove, Column: 3},
		{Kind: model.LandmarkGlacier, Column: 4}, {Kind: model.LandmarkPineGrove, Column: 5},
		{Kind: model.LandmarkMagmaChamber, Column: 0}, {Kind: model.LandmarkFault, Column: 1},
		{Kind: model.LandmarkFossil, Column: 3}, {Kind: model.LandmarkFossil, Column: 2, Trilobite: true},
	}
	if !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

func TestClassification(t *testing.T) {
	for _, tc := range []struct {
		commits int
		recent  int
		ancient int
		want    model.RepoClassification
	}{
		{50, 25, 0, model.ClassActiveVolcano}, {5, 50, 0, model.ClassRapidSedimentation}, {2, 0, 50, model.ClassAncientGranite}, {1, 0, 100, model.ClassFrozenGlacier}, {4, 60, 0, model.ClassSteadySediment},
	} {
		if got := classify(tc.commits, 100, tc.recent, tc.ancient); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestLongHistoryAuto(t *testing.T) {
	days := map[time.Time]int{}
	for i := range 120 {
		days[time.Date(2010, time.Month(i+1), 1, 0, 0, 0, 0, time.UTC)] = 1
	}
	bs, index := buckets(days, model.BucketAuto, 120)
	if len(bs) != 9 || bs[0].Lines != 3 || bs[5].Label != "2019-09" || bs[8].Label != "2019-12" {
		t.Fatal(bs)
	}
	counts := make([]int, len(bs))
	for d, n := range days {
		counts[index[d]] += n
	}
	for i, b := range bs {
		if counts[i] != b.Lines {
			t.Fatal(i, b, counts)
		}
	}
}
