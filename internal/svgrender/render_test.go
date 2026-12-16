package svgrender

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"

	"github.com/hashimoto/git-strata/internal/geology"
	"github.com/hashimoto/git-strata/internal/model"
)

func TestRender(t *testing.T) {
	s := model.Snapshot{RepoName: "a&<b>\x01"}
	d := time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, name := range []string{"cloud", "tests", "a&b", "hot", "fault"} {
		s.Modules = append(s.Modules, model.ModuleSummary{Name: name, RecentCommits: []int{1, 1, 0, 40, 10}[i], RecentFixes: []int{0, 0, 0, 0, 6}[i], Fossil: model.FossilCandidate{Path: name, Date: d}, Lines: map[time.Time]int{d: 2, d.AddDate(0, 2, 0): 3, d.AddDate(0, 3, 0): 4}})
	}
	cfg := model.DefaultConfig()
	for _, theme := range []model.ThemeName{model.ThemeEarth, model.ThemeObsidian, model.ThemeAtlas} {
		for _, scale := range []model.ScaleMode{model.ScaleElevation, model.ScaleStratigraphic} {
			for _, mode := range []model.DioramaMode{model.DioramaPlayful, model.DioramaMinimal} {
				cfg.Theme = theme
				cfg.Scale = scale
				cfg.Diorama = mode
				p := geology.BuildPlan(s, cfg)
				svg := Render(p)
				var root struct {
					XMLName xml.Name `xml:"http://www.w3.org/2000/svg svg"`
				}
				if err := xml.Unmarshal([]byte(svg), &root); err != nil {
					t.Fatal(theme, scale, mode, err)
				}
				if svg != Render(p) || strings.Contains(svg, "%!") || strings.Contains(svg, "NaN") {
					t.Fatal("invalid or unstable output")
				}
				for _, marker := range []string{"diorama-volcano", "diorama-magma-chamber", "diorama-fault", "diorama-fossil", "diorama-glacier", "diorama-survey-rig", "diorama-cloud", "diorama-pine-grove", "rotate(-1.5", "width=\"354\""} {
					if strings.Contains(svg, marker) != (mode == model.DioramaPlayful) {
						t.Fatal(mode, marker)
					}
				}
			}
		}
	}
}
