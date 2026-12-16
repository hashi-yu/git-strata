package model

import "testing"

func check[T ~string](t *testing.T, parse func(string) (T, error), values ...T) {
	t.Helper()
	for _, v := range values {
		if got, err := parse(string(v)); err != nil || got != v {
			t.Fatalf("%v %v", got, err)
		}
	}
	for _, bad := range []string{"", "bad"} {
		if _, err := parse(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestParsing(t *testing.T) {
	check(t, ParseScaleMode, ScaleElevation, ScaleStratigraphic)
	check(t, ParseThemeName, ThemeEarth, ThemeObsidian, ThemeAtlas)
	check(t, ParseBucketMode, BucketAuto, BucketYear, BucketQuarter, BucketMonth, BucketWeek)
	check(t, ParseSortOrder, OrderSize, OrderOldest, OrderName)
	check(t, ParseDioramaMode, DioramaMinimal, DioramaPlayful)
	c := DefaultConfig()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c.Workers = 0
	if c.Validate() == nil {
		t.Fatal("accepted zero workers")
	}
}
