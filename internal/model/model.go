package model

import (
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"time"
)

type ThemeName string

const (
	ThemeEarth    ThemeName = "earth"
	ThemeObsidian ThemeName = "obsidian"
	ThemeAtlas    ThemeName = "atlas"
)

type DioramaMode string

const (
	DioramaPlayful DioramaMode = "playful"
	DioramaMinimal DioramaMode = "minimal"
)

// AsOf selects the reference date: "" or "today", "head", or "YYYY-MM-DD".
type AsOf string

const (
	AsOfToday AsOf = "today"
	AsOfHead  AsOf = "head"
)

// Resolve returns the reference day at midnight UTC.
func (a AsOf) Resolve(now, head time.Time) (time.Time, error) {
	switch a {
	case "", AsOfToday:
		return Day(now), nil
	case AsOfHead:
		return Day(head), nil
	}
	d, err := time.Parse(time.DateOnly, string(a))
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid --as-of %q (today, head or YYYY-MM-DD)", string(a))
	}
	return d, nil
}

// Day truncates t to midnight UTC.
func Day(t time.Time) time.Time { return t.UTC().Truncate(24 * time.Hour) }

type Config struct {
	Repo      string
	Output    string
	Title     string
	Theme     ThemeName
	Diorama   DioramaMode
	AsOf      AsOf
	MaxFiles  int
	Workers   int
	MaxFileKB int
	Width     int
	Exact     bool
	Exclude   []string
}

func DefaultConfig() Config {
	return Config{
		Repo:      ".",
		Theme:     ThemeEarth,
		Diorama:   DioramaPlayful,
		AsOf:      AsOfToday,
		MaxFiles:  2000,
		Workers:   min(runtime.NumCPU()*2, 16),
		MaxFileKB: 256,
		Width:     830,
	}
}

func (c Config) Validate() error {
	if _, err := c.AsOf.Resolve(time.Time{}, time.Time{}); err != nil {
		return err
	}
	switch {
	case !slices.Contains([]ThemeName{ThemeEarth, ThemeObsidian, ThemeAtlas}, c.Theme):
		return fmt.Errorf("invalid --theme %q (earth, obsidian or atlas)", c.Theme)
	case !slices.Contains([]DioramaMode{DioramaPlayful, DioramaMinimal}, c.Diorama):
		return fmt.Errorf("invalid diorama mode %q", c.Diorama)
	case c.Repo == "":
		return fmt.Errorf("--repo requires a path")
	case c.MaxFiles < 0:
		return fmt.Errorf("--max-files must be nonnegative")
	case c.Workers < 1:
		return fmt.Errorf("--workers must be positive")
	case c.MaxFileKB < 1:
		return fmt.Errorf("--max-kb must be positive")
	case c.Width < 1:
		return fmt.Errorf("--width must be positive")
	}
	return nil
}

// The terrain grid: at most MaxColumns Modules along X and GridDepth
// sub-Modules along Z. Whatever does not fit is folded into one cell.
const (
	MaxColumns = 9
	GridDepth  = 4
)

type Telemetry struct {
	HeadSHA         string
	HeadDate        time.Time
	AsOfDate        time.Time // midnight UTC
	FirstDate       time.Time // earliest author day in history
	CommitCount     int
	Commits30d      int
	Commits90d      int
	ActiveMonths12m int
	EligibleFiles   int
	ScannedFiles    int
	UsedIgnoreRevs  bool
}

type Snapshot struct {
	RepoName  string
	Telemetry Telemetry
	Modules   []ModuleSummary
}

type FossilCandidate struct {
	Path string
	Date time.Time
}

// Summary describes the surviving code and the activity of one set of files.
// A commit that touches several of the files counts once.
type Summary struct {
	Name       string
	Merged     int // how many smaller units were folded into this one; 0 for a real unit
	Files      int
	Lines      map[time.Time]int // UTC author day
	Commits30d int
	Commits90d int
	Commits12m int
	Fixes30d   int
	Oldest     FossilCandidate
}

func (s Summary) TotalLines() int {
	total := 0
	for _, n := range s.Lines {
		total += n
	}
	return total
}

// SubCellSummary is one second-level directory or file inside a Module.
type SubCellSummary = Summary

type ModuleSummary struct {
	Summary
	SubCells []SubCellSummary // largest first; a merged cell comes last
}

type Biome string

const (
	BiomeVolcanic  Biome = "ACTIVE VOLCANO"
	BiomeTemperate Biome = "TEMPERATE FOREST"
	BiomeAlpine    Biome = "ALPINE HIGHLAND"
	BiomeArid      Biome = "ARID BADLANDS"
	BiomeMeadow    Biome = "YOUNG MEADOW"
)

// AgeEra is a fixed age range shared by every chart, oldest first.
type AgeEra int

const (
	EraPrecambrian AgeEra = iota
	EraMetamorphic
	EraMidShale
	EraSedimentary
	EraYoungSandstone
	EraTopsoil
	EraCount
)

type EraSummary struct {
	Era   AgeEra
	Name  string
	Range string
	Lines int
	Share float64
}

type LandmarkKind string

const (
	LandmarkVolcano      LandmarkKind = "volcano"
	LandmarkMagmaChamber LandmarkKind = "magma-chamber"
	LandmarkFault        LandmarkKind = "fault"
	LandmarkGeyser       LandmarkKind = "geyser"
	LandmarkSurveyRig    LandmarkKind = "survey-rig"
	LandmarkCornerstone  LandmarkKind = "cornerstone"
	LandmarkFossil       LandmarkKind = "fossil"
	LandmarkSurveyFlag   LandmarkKind = "survey-flag"
	LandmarkGlacier      LandmarkKind = "glacier"
	LandmarkCacti        LandmarkKind = "cacti"
	LandmarkForest       LandmarkKind = "forest"
	LandmarkSaplings     LandmarkKind = "saplings"
	LandmarkSprouts      LandmarkKind = "sprouts"
)

// Landmark marks grid cell (Column, Row). Groundcover spans the whole terrain
// and ignores both, except a Glacier, which covers one idle cell.
type Landmark struct {
	Kind      LandmarkKind
	Column    int
	Row       int
	Trilobite bool
}

// StratumBand is one drawn layer. Ribbons split an era into real weeks or months.
type StratumBand struct {
	Era       AgeEra
	Label     string
	Lines     int
	Ribbon    bool
	Index, Of int // position among the bands of the same era, oldest first
}

type RibbonMode string

const (
	RibbonNone   RibbonMode = ""
	RibbonWeeks  RibbonMode = "ISO weeks"
	RibbonMonths RibbonMode = "2 weeks, then months"
)

// TerrainCell is one grid cell. Row 0 is the front cutaway wall.
type TerrainCell struct {
	Name       string
	Unit       int // index of the sub-Module within its Column; a deep unit fills several rows
	Merged     int
	Lines      int
	Height     float64   // 0..1 of the summit
	Horizons   []float64 // cumulative share at each Stratum boundary, 0 first, 1 last
	Commits30d int
	Heat       float64 // 0..1 of the busiest cell, 30 days
	Growth     float64 // 0..1 of the busiest cell, 12 months
	Idle       bool    // no commits in 12 months
	Oldest     FossilCandidate
}

type Column struct {
	Name       string
	Merged     int
	Lines      int
	Commits30d int
	Fixes30d   int
	FixRatio   float64
	Oldest     FossilCandidate
}

type PeakLabel struct {
	Column, Row int
	Text        string
	Lines       int
}

type ChartPlan struct {
	RepoName         string // seeds the scenery, so each repository keeps its own world
	Title            string
	Theme            ThemeName
	Diorama          DioramaMode
	Width            int
	Telemetry        Telemetry
	TotalLines       int
	SpanDays         int
	IdleDays         int
	Biome            Biome
	BiomeReason      string
	EraShares        [EraCount]EraSummary
	Ribbons          RibbonMode
	Strata           []StratumBand   // oldest first
	Grid             [][]TerrainCell // [X][Z], GridDepth rows per Column
	Columns          []Column
	RightDepthLabels []string // sub-Modules of the last Column, front first
	Landmarks        []Landmark
	PeakLabels       []PeakLabel
}

// Abbrev shortens a count to at most three or four digits.
func Abbrev(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.2fM", float64(n)/1e6)
	case n >= 100_000:
		return fmt.Sprintf("%.0fk", float64(n)/1e3)
	case n >= 10_000:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	case n >= 1000:
		return fmt.Sprintf("%d,%03d", n/1000, n%1000)
	}
	return strconv.Itoa(n)
}

// Find returns the Landmarks of one kind in plan order.
func (p ChartPlan) Find(kind LandmarkKind) []Landmark {
	var out []Landmark
	for _, l := range p.Landmarks {
		if l.Kind == kind {
			out = append(out, l)
		}
	}
	return out
}
