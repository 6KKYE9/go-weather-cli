package main

import (
	"strings"
	"testing"
)

func TestLocalHour(t *testing.T) {
	cases := map[string]string{
		"0":   "08:00",
		"300": "11:00",
		"900": "17:00",
		"2100": "05:00",
	}
	for in, want := range cases {
		if got := localHour(in); got != want {
			t.Fatalf("localHour(%q)=%q, want %q", in, got, want)
		}
	}
}

func TestSplitCities(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"北京, 上海", []string{"北京", "上海"}},
		{"Beijing Shanghai", []string{"Beijing", "Shanghai"}},
		{"广州，深圳", []string{"广州", "深圳"}},
		{"   ", nil},
	}
	for _, c := range cases {
		got := splitCities(c.in)
		if len(got) != len(c.want) {
			t.Fatalf("splitCities(%q)=%v, want %v", c.in, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("splitCities(%q)[%d]=%q, want %q", c.in, i, got[i], c.want[i])
			}
		}
	}
}

func TestDescOf(t *testing.T) {
	if got := descOf(nil); got != "-" {
		t.Fatalf("descOf(nil)=%q, want -", got)
	}
	if got := descOf([]struct{ Value string `json:"value"` }{{Value: "晴"}}); got != "晴" {
		t.Fatalf("descOf=%q, want 晴", got)
	}
}

func TestBuildReportFromDemo(t *testing.T) {
	w, err := demoWeather("北京")
	if err != nil {
		t.Fatalf("demoWeather 报错: %v", err)
	}
	rep := buildReport("北京", w, 3, 8)
	if rep.City != "北京" {
		t.Fatalf("城市应为 北京, got %q", rep.City)
	}
	if rep.Current.TempC != "26" {
		t.Fatalf("当前温度应为 26, got %q", rep.Current.TempC)
	}
	if len(rep.Forecast) != 3 {
		t.Fatalf("预报天数应为 3, got %d", len(rep.Forecast))
	}
	if len(rep.HourlyToday) != 8 {
		t.Fatalf("逐小时应为 8 条, got %d", len(rep.HourlyToday))
	}
	if !strings.Contains(rep.HourlyToday[0].Time, ":00") {
		t.Fatalf("逐小时时间格式异常: %q", rep.HourlyToday[0].Time)
	}
}

func TestBuildReportDaysClamp(t *testing.T) {
	w, _ := demoWeather("上海")
	if rep := buildReport("上海", w, 99, 0); len(rep.Forecast) != 3 {
		t.Fatalf("days 超界应夹紧到 3, got %d", len(rep.Forecast))
	}
	if rep := buildReport("上海", w, 0, 0); len(rep.Forecast) != 0 {
		t.Fatalf("days=0 应返回 0 条预报, got %d", len(rep.Forecast))
	}
}
