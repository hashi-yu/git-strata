package svgrender

import (
	"encoding/xml"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hashi-yu/git-strata/internal/geology"
	"github.com/hashi-yu/git-strata/internal/model"
)

func TestRender(t *testing.T) {
	s := model.Snapshot{RepoName: "a&<b>\x01"}
	d := time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, name := range []string{"cloud", "tests", "a&b", "hot", "fault"} {
		s.Modules = append(s.Modules, model.ModuleSummary{Name: name, RecentCommits: []int{1, 1, 0, 40, 10}[i], RecentFixes: []int{0, 0, 0, 0, 6}[i], Fossil: model.FossilCandidate{Path: name, Date: d}, Lines: map[time.Time]int{d: 2, d.AddDate(0, 2, 0): 3, d.AddDate(0, 3, 0): 4}})
	}
	cfg := model.DefaultConfig()
	owner := map[string]string{}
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
				name := strings.Join([]string{string(theme), string(scale), string(mode)}, "-")
				defined := map[string]bool{}
				for _, m := range regexp.MustCompile(` id="([^"]*)"`).FindAllStringSubmatch(svg, -1) {
					if by, taken := owner[m[1]]; taken {
						t.Errorf("%s reuses id %s from %s", name, m[1], by)
					}
					owner[m[1]], defined[m[1]] = name, true
					if !strings.HasPrefix(m[1], "gs-"+string(theme)+"-") {
						t.Errorf("%s has unscoped id %s", name, m[1])
					}
				}
				for _, m := range regexp.MustCompile(`url\(#([^)]*)\)`).FindAllStringSubmatch(svg, -1) {
					if !defined[m[1]] {
						t.Errorf("%s points at missing id %s", name, m[1])
					}
				}
				volcanoes := strings.Join(group(svg, model.LandmarkVolcano), "")
				for _, def := range []string{"scoria", "cone", "wall", "melt", "heat", "tongue"} {
					if strings.Contains(volcanoes, "url(#"+scope(p)+def+")") != (mode == model.DioramaPlayful && (def != "tongue" || active.flows)) {
						t.Errorf("%s: Volcano fill %s", name, def)
					}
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

// steep puts every grounded Landmark beside a cliff. Bedrock is thick in
// "peak" and "ice", and about 1% of "rig" and "trees".
func steep(t *testing.T, landmarks ...model.Landmark) model.ChartPlan {
	t.Helper()
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	p := model.ChartPlan{Title: "steep", Theme: model.ThemeEarth, Scale: model.ScaleElevation, Diorama: model.DioramaPlayful, Width: 960, WindowDays: 14, Earliest: day, Latest: day, Landmarks: landmarks}
	for _, c := range []model.Column{
		{Name: "peak", Values: []int{3000, 3000, 4000}},
		{Name: "rig", Values: []int{2, 60, 90}},
		{Name: "wall", Values: []int{100, 5000, 3000}, ChurnIntensity: 1},
		{Name: "trees", Values: []int{1, 40, 59}},
		{Name: "mesa", Values: []int{500, 0, 6000}},
		{Name: "ice", Values: []int{200, 0, 0}},
	} {
		for _, v := range c.Values {
			c.TotalLines += v
		}
		p.TotalLines += c.TotalLines
		p.Columns = append(p.Columns, c)
	}
	for k, name := range []string{"2024", "2025", "2026"} {
		b := model.Bucket{Label: name}
		for _, c := range p.Columns {
			b.Lines += c.Values[k]
		}
		p.Buckets = append(p.Buckets, b)
	}
	return p
}

var (
	pathData = regexp.MustCompile(`(?:^| )d="([^"]*)"`)
	pathStep = regexp.MustCompile(`([MLCHVZ])([^A-Za-z]*)`)
	decimal  = regexp.MustCompile(`-?[0-9]*\.?[0-9]+`)
)

func floats(t *testing.T, s string) []float64 {
	t.Helper()
	var out []float64
	for _, f := range decimal.FindAllString(s, -1) {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

// flatten walks absolute path data as short segments. jumps holds the straight
// steps taken with L.
func flatten(t *testing.T, d string) (line []point, jumps [][2]point) {
	t.Helper()
	var at point
	for _, m := range pathStep.FindAllStringSubmatch(d, -1) {
		v := floats(t, m[2])
		switch m[1] {
		case "M", "L":
			to := point{v[0], v[1]}
			if m[1] == "L" {
				jumps = append(jumps, [2]point{at, to})
			}
			at = to
			line = append(line, at)
		case "H":
			at.x = v[0]
			line = append(line, at)
		case "V":
			at.y = v[0]
			line = append(line, at)
		case "C":
			for ; len(v) >= 6; v = v[6:] {
				p0 := at
				for i := 1.; i <= 16; i++ {
					u := i / 16
					a, b, c, e := (1-u)*(1-u)*(1-u), 3*u*(1-u)*(1-u), 3*u*u*(1-u), u*u*u
					at = point{a*p0.x + b*v[0] + c*v[2] + e*v[4], a*p0.y + b*v[1] + c*v[3] + e*v[5]}
					line = append(line, at)
				}
			}
		}
	}
	return line, jumps
}

// group returns the markup of each Landmark group of one kind.
func group(svg string, kind model.LandmarkKind) []string {
	var out []string
	open := `<g class="diorama-` + string(kind) + `">`
	for _, part := range strings.Split(svg, open)[1:] {
		depth, end := 1, 0
		for depth > 0 {
			i, j := strings.Index(part[end:], "<g"), strings.Index(part[end:], "</g>")
			if i >= 0 && i < j {
				depth, end = depth+1, end+i+2
			} else {
				depth, end = depth-1, end+j+4
			}
		}
		out = append(out, part[:end-4])
	}
	return out
}

// horizonsOf reads the drawn top edge of every Stratum, oldest first, with the
// groundline last.
func horizonsOf(t *testing.T, svg string) (lines [][]point, jumps [][][2]point) {
	t.Helper()
	bands := strings.Split(svg, `class="stratum-band"`)[1:]
	for i := len(bands) - 1; i >= 0; i-- {
		d := pathData.FindStringSubmatch(bands[i])[1]
		d = d[strings.Index(d, "C"):strings.LastIndex(d, "H")]
		line, jump := flatten(t, d[:strings.LastIndex(d, "H")])
		lines, jumps = append(lines, line[1:]), append(jumps, jump)
	}
	ground := strings.SplitN(svg, `class="groundline"`, 2)[1]
	line, jump := flatten(t, pathData.FindStringSubmatch(ground)[1])
	return append(lines, line), append(jumps, jump)
}

func yAt(line []point, x float64) float64 {
	for i := 1; i < len(line); i++ {
		a, b := line[i-1], line[i]
		if a.x <= x && x <= b.x && b.x > a.x {
			return a.y + (b.y-a.y)*(x-a.x)/(b.x-a.x)
		}
	}
	return math.NaN()
}

func eachCalibration(t *testing.T, run func(t *testing.T)) {
	t.Helper()
	before := active
	defer func() { active = before }()
	for name, c := range calibrations {
		active = c
		t.Run(name, run)
	}
}

func TestFaultOffsetsStrata(t *testing.T) {
	eachCalibration(t, func(t *testing.T) {
		_, whole := horizonsOf(t, Render(steep(t)))
		for k, jumps := range whole {
			if len(jumps) != 0 {
				t.Fatalf("horizon %d breaks without a Fault", k)
			}
		}
		_, broken := horizonsOf(t, Render(steep(t, model.Landmark{Kind: model.LandmarkFault, Column: 2})))
		var plane []point
		for k, jumps := range broken {
			if len(jumps) != 1 {
				t.Fatalf("horizon %d has %d breaks, want 1", k, len(jumps))
			}
			j := jumps[0]
			// Beds hard against the floor are pinned to it.
			if floor := 428 - 30.; j[0].y < floor && math.Abs(j[1].y-j[0].y) < 4 {
				t.Errorf("horizon %d steps only %.1f px", k, j[1].y-j[0].y)
			}
			plane = append(plane, j[0], j[1])
			for _, q := range j {
				if q.x < 354 || q.x > 499 {
					t.Errorf("horizon %d breaks at x %.1f, outside the Fault's Column", k, q.x)
				}
			}
		}
		// Every break lies on one inclined plane.
		a, b := plane[0], plane[len(plane)-1]
		if math.Abs(a.x-b.x) < 5 {
			t.Errorf("plane is vertical: %v to %v", a, b)
		}
		for _, p := range plane {
			if x := a.x + (b.x-a.x)*(p.y-a.y)/(b.y-a.y); math.Abs(x-p.x) > .5 {
				t.Errorf("break at %v is %.1f px off the plane", p, x-p.x)
			}
		}
	})
}

func TestHorizonsNeverCross(t *testing.T) {
	every := []model.Landmark{{Kind: model.LandmarkVolcano, Column: 0}, {Kind: model.LandmarkVolcano, Column: 2}, {Kind: model.LandmarkVolcano, Column: 5}, {Kind: model.LandmarkMagmaChamber, Column: 0}}
	eachCalibration(t, func(t *testing.T) {
		for column := range 6 {
			p := steep(t, append(every[:4:4], model.Landmark{Kind: model.LandmarkFault, Column: column})...)
			// Thin beds leave no slack for a deformation that reorders them.
			const split = 40
			for i, c := range p.Columns {
				var thin []int
				for _, v := range c.Values {
					for range split {
						thin = append(thin, v)
					}
				}
				p.Columns[i].Values, p.Columns[i].TotalLines = thin, c.TotalLines*split
			}
			p.Buckets = make([]model.Bucket, split*len(p.Buckets))
			s := newScene(p, box{64, 84, 934, 428}, 282)
			for x := s.left; x <= s.right; x += 4 {
				for _, side := range []block{west, east} {
					for k := range p.Buckets {
						if top, floor := s.on(k+1, x, side), s.on(k, x, side); top > floor+1e-9 || floor > s.bottom+1e-9 {
							t.Fatalf("fault %d, x %.0f: horizon %d at %.2f is below %d at %.2f", column, x, k+1, top, k, floor)
						}
					}
				}
			}
			// Each bed meets the plane once, so no band folds over itself.
			for k := range s.rest {
				for _, side := range []block{west, east} {
					crossings, left := 0, true
					for x := s.left; x <= s.right; x += 2 {
						if now := x < s.fault.plane(s.on(k, x, side)); now != left {
							crossings, left = crossings+1, now
						}
					}
					if crossings != 1 {
						t.Errorf("fault %d: horizon %d meets the plane %d times", column, k, crossings)
					}
				}
			}
		}
	})
}

func TestFossilStaysInBedrock(t *testing.T) {
	eachCalibration(t, func(t *testing.T) {
		for column := range 6 {
			for _, trilobite := range []bool{false, true} {
				svg := Render(steep(t, model.Landmark{Kind: model.LandmarkVolcano, Column: 2}, model.Landmark{Kind: model.LandmarkMagmaChamber, Column: 2}, model.Landmark{Kind: model.LandmarkFossil, Column: column, Trilobite: trilobite}))
				lines, _ := horizonsOf(t, svg)
				shell := group(svg, model.LandmarkFossil)
				if len(shell) != 1 || strings.Contains(shell[0], "<circle") {
					t.Fatalf("column %d: unexpected Fossil markup %q", column, shell)
				}
				v := floats(t, regexp.MustCompile(`translate[^"]*`).FindString(shell[0]))
				dx, dy, sx, sy := v[0], v[1], v[3], v[4]
				sin, cos := math.Sincos(v[2] * math.Pi / 180)
				if center := 64 + (float64(column)+.5)*145; math.Abs(dx-center) > 145./2 {
					t.Errorf("column %d: Fossil at x %.1f left its Column", column, dx)
				}
				for _, m := range pathData.FindAllStringSubmatch(shell[0], -1) {
					outline, _ := flatten(t, m[1])
					for _, q := range outline {
						x, y := dx+q.x*sx*cos-q.y*sy*sin, dy+q.x*sx*sin+q.y*sy*cos
						if top := yAt(lines[0], x); y < top-.05 || y > 428 {
							t.Fatalf("column %d: shell point (%.1f, %.1f) is outside Bedrock [%.1f, 428]", column, x, y, top)
						}
					}
				}
			}
		}
	})
}

func TestSurfaceLandmarksFollowSlope(t *testing.T) {
	grounded := func(t *testing.T, line []point, what string, p point, sink float64) {
		t.Helper()
		if y := yAt(line, p.x); math.Abs(p.y-sink-y) > .5 {
			t.Errorf("%s at x %.1f stands at %.1f, ground is %.1f", what, p.x, p.y-sink, y)
		}
	}
	svg := Render(steep(t, model.Landmark{Kind: model.LandmarkSurveyRig, Column: 1}, model.Landmark{Kind: model.LandmarkPineGrove, Column: 3}, model.Landmark{Kind: model.LandmarkGlacier, Column: 5}))
	lines, _ := horizonsOf(t, svg)
	ground := lines[len(lines)-1]

	roots := regexp.MustCompile(`translate\(([0-9.]+) ([0-9.]+)\) rotate`).FindAllStringSubmatch(group(svg, model.LandmarkPineGrove)[0], -1)
	low, high := math.Inf(1), math.Inf(-1)
	for _, r := range roots {
		v := floats(t, r[1]+" "+r[2])
		grounded(t, ground, "tree", point{v[0], v[1]}, 0)
		low, high = min(low, v[1]), max(high, v[1])
	}
	if len(roots) != active.trees || high-low < 2 {
		t.Errorf("%d trees rooted between %.1f and %.1f, want separate heights on this slope", len(roots), low, high)
	}

	rig := group(svg, model.LandmarkSurveyRig)
	legs, _ := flatten(t, pathData.FindStringSubmatch(rig[len(rig)-1])[1])
	grounded(t, ground, "west leg", legs[0], 1)
	grounded(t, ground, "east leg", legs[len(legs)-1], 1)
	bore := floats(t, pathData.FindStringSubmatch(rig[0])[1])
	if top := yAt(lines[0], bore[0]); bore[2] < top-4 {
		t.Errorf("borehole ends at %.1f, above Bedrock at %.1f", bore[2], top)
	}

	ice, _ := flatten(t, pathData.FindStringSubmatch(group(svg, model.LandmarkGlacier)[0])[1])
	turn := 0
	for i, p := range ice {
		if p.x > ice[turn].x {
			turn = i
		}
	}
	low, high = math.Inf(1), math.Inf(-1)
	for _, p := range ice[turn:] {
		grounded(t, ground, "ice base", p, 0)
		low, high = min(low, p.y), max(high, p.y)
	}
	if high-low < 5 {
		t.Errorf("ice base spans %.1f px, want it to follow the slope", high-low)
	}
}

func TestVolcanoIsCutFromRock(t *testing.T) {
	eachCalibration(t, func(t *testing.T) {
		for column := range 6 {
			svg := Render(steep(t, model.Landmark{Kind: model.LandmarkVolcano, Column: column}, model.Landmark{Kind: model.LandmarkMagmaChamber, Column: column}))
			lines, _ := horizonsOf(t, svg)
			ground := lines[len(lines)-1]
			center := 64 + (float64(column)+.5)*145
			tongues := 0
			// The topmost group holds everything seen inside the crater.
			parts := group(svg, model.LandmarkVolcano)
			for _, path := range strings.Split(parts[len(parts)-1], "<path")[1:] {
				line, _ := flatten(t, pathData.FindStringSubmatch(path)[1])
				// A lava surface drawn with a ruler reads as a pasted-on bar.
				for i := 1; i < len(line); i++ {
					if a, b := line[i-1], line[i]; math.Abs(a.y-b.y) < .05 && math.Abs(a.x-b.x) > .6*active.caldera {
						t.Errorf("column %d: flat %.1f px bar at (%.1f, %.1f)", column, math.Abs(a.x-b.x), a.x, a.y)
					}
				}
				if !strings.Contains(path, "tongue)") {
					continue
				}
				tongues++
				toe := 0.
				for _, p := range line {
					near := math.Inf(1)
					for _, g := range ground {
						near = min(near, math.Hypot(p.x-g.x, p.y-g.y))
					}
					if p.x > center+1.2*active.caldera && near > 5 {
						t.Errorf("column %d: lava at (%.1f, %.1f) is %.1f px off the flank", column, p.x, p.y, near)
					}
					toe = max(toe, p.x)
				}
				if toe < center+1.5*active.caldera {
					t.Errorf("column %d: lava stops at x %.1f, before the flank", column, toe)
				}
			}
			if want := map[bool]int{true: 1}[active.flows]; tongues != want {
				t.Errorf("column %d: %d lava tongues, want %d", column, tongues, want)
			}
		}
	})
}
