package model

import (
	"fmt"
	"runtime"
	"time"
)

type ScaleMode string

const (
	ScaleElevation     ScaleMode = "elevation"
	ScaleStratigraphic ScaleMode = "stratigraphic"
)

func ParseScaleMode(s string) (ScaleMode, error) {
	switch v := ScaleMode(s); v {
	case ScaleElevation, ScaleStratigraphic:
		return v, nil
	}
	return "", fmt.Errorf("invalid ScaleMode %q", s)
}

type SortOrder string

const (
	OrderSize   SortOrder = "size"
	OrderOldest SortOrder = "oldest"
	OrderName   SortOrder = "name"
)

func ParseSortOrder(s string) (SortOrder, error) {
	switch v := SortOrder(s); v {
	case OrderSize, OrderOldest, OrderName:
		return v, nil
	}
	return "", fmt.Errorf("invalid SortOrder %q", s)
}

type BucketMode string

const (
	BucketAuto    BucketMode = "auto"
	BucketYear    BucketMode = "year"
	BucketQuarter BucketMode = "quarter"
	BucketMonth   BucketMode = "month"
	BucketWeek    BucketMode = "week"
)

func ParseBucketMode(s string) (BucketMode, error) {
	switch v := BucketMode(s); v {
	case BucketAuto, BucketYear, BucketQuarter, BucketMonth, BucketWeek:
		return v, nil
	}
	return "", fmt.Errorf("invalid BucketMode %q", s)
}

type ThemeName string

const (
	ThemeEarth    ThemeName = "earth"
	ThemeObsidian ThemeName = "obsidian"
	ThemeAtlas    ThemeName = "atlas"
)

func ParseThemeName(s string) (ThemeName, error) {
	switch v := ThemeName(s); v {
	case ThemeEarth, ThemeObsidian, ThemeAtlas:
		return v, nil
	}
	return "", fmt.Errorf("invalid ThemeName %q", s)
}

type DioramaMode string

const (
	DioramaPlayful DioramaMode = "playful"
	DioramaMinimal DioramaMode = "minimal"
)

func ParseDioramaMode(s string) (DioramaMode, error) {
	switch v := DioramaMode(s); v {
	case DioramaPlayful, DioramaMinimal:
		return v, nil
	}
	return "", fmt.Errorf("invalid DioramaMode %q", s)
}

type LandmarkKind string

const (
	LandmarkVolcano      LandmarkKind = "volcano"
	LandmarkMagmaChamber LandmarkKind = "magma-chamber"
	LandmarkFault        LandmarkKind = "fault"
	LandmarkFossil       LandmarkKind = "fossil"
	LandmarkSurveyRig    LandmarkKind = "survey-rig"
	LandmarkPineGrove    LandmarkKind = "pine-grove"
	LandmarkCloud        LandmarkKind = "cloud"
	LandmarkGlacier      LandmarkKind = "glacier"
)

type RepoClassification string

const (
	ClassActiveVolcano      RepoClassification = "ACTIVE VOLCANO"
	ClassRapidSedimentation RepoClassification = "RAPID SEDIMENTATION"
	ClassSteadySediment     RepoClassification = "STEADY SEDIMENT"
	ClassAncientGranite     RepoClassification = "ANCIENT GRANITE"
	ClassFrozenGlacier      RepoClassification = "FROZEN GLACIER"
)

type Config struct {
	Repo       string
	Output     string
	Title      string
	Scale      ScaleMode
	Order      SortOrder
	Buckets    BucketMode
	Theme      ThemeName
	Diorama    DioramaMode
	MaxFiles   int
	Workers    int
	MaxFileKB  int
	WindowDays int
	Width      int
	Exact      bool
	Exclude    []string
}

func DefaultConfig() Config {
	return Config{
		Repo:       ".",
		Scale:      ScaleElevation,
		Order:      OrderSize,
		Buckets:    BucketAuto,
		Theme:      ThemeEarth,
		Diorama:    DioramaPlayful,
		MaxFiles:   2000,
		Workers:    min(runtime.NumCPU()*2, 16),
		MaxFileKB:  256,
		WindowDays: 14,
		Width:      960,
	}
}

func (c Config) Validate() error {
	if _, err := ParseScaleMode(string(c.Scale)); err != nil {
		return err
	}
	if _, err := ParseSortOrder(string(c.Order)); err != nil {
		return err
	}
	if _, err := ParseBucketMode(string(c.Buckets)); err != nil {
		return err
	}
	if _, err := ParseThemeName(string(c.Theme)); err != nil {
		return err
	}
	if _, err := ParseDioramaMode(string(c.Diorama)); err != nil {
		return err
	}
	switch {
	case c.Repo == "":
		return fmt.Errorf("--repo requires a path")
	case c.MaxFiles < 0:
		return fmt.Errorf("--max-files must be nonnegative")
	case c.WindowDays < 1 || c.WindowDays > 365000:
		return fmt.Errorf("--window-days must be between 1 and 365000")
	case c.Workers < 1:
		return fmt.Errorf("--workers must be positive")
	case c.MaxFileKB < 1:
		return fmt.Errorf("--max-kb must be positive")
	case c.Width < 1:
		return fmt.Errorf("--width must be positive")
	}
	return nil
}

type Telemetry struct {
	HeadSHA        string
	HeadDate       time.Time
	CommitCount    int
	RecentCommits  int
	EligibleFiles  int
	ScannedFiles   int
	UsedIgnoreRevs bool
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

type ModuleSummary struct {
	Name          string
	Files         int
	ScannedFiles  int
	RecentCommits int
	RecentFixes   int
	Lines         map[time.Time]int // UTC author day
	Fossil        FossilCandidate
}

type Bucket struct {
	Label string
	Lines int
}

type Column struct {
	Name           string
	Values         []int
	TotalLines     int
	Files          int
	RecentCommits  int
	RecentFixes    int
	ChurnIntensity float64
	FixRatio       float64
	Fossil         FossilCandidate
}

type Landmark struct {
	Kind      LandmarkKind
	Column    int
	Trilobite bool
}

type ChartPlan struct {
	Title            string
	Scale            ScaleMode
	Theme            ThemeName
	Diorama          DioramaMode
	Width            int
	WindowDays       int
	TotalLines       int
	Earliest, Latest time.Time
	Telemetry        Telemetry
	Classification   RepoClassification
	Buckets          []Bucket
	Columns          []Column
	Landmarks        []Landmark
}
