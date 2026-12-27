package main

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestLocalHour(t *testing.T) {
	// (utc, offset) -> 本地时间
	cases := []struct {
		utc    string
		offset int
		want   string
	}{
		{"0", 8, "08:00"},
		{"300", 8, "11:00"},
		{"900", 8, "17:00"},
		{"2100", 8, "05:00"},
		{"0", 0, "00:00"},
		{"2100", -5, "16:00"},
		{"0", -8, "16:00"},
	}
	for _, c := range cases {
		if got := localHour(c.utc, c.offset); got != c.want {
			t.Fatalf("localHour(%q,%d)=%q, want %q", c.utc, c.offset, got, c.want)
		}
	}
}

func TestTzOffsetOf(t *testing.T) {
	cases := map[string]int{
		"北京":          8,
		"Beijing":     8,
		"上海":          8,
		"Tokyo":       9,
		"London":      0,
		"纽约":          -5,
		"纽约 ":         -5,
		"UnknownCity": 8, // 兜底 +8
	}
	for in, want := range cases {
		if got := tzOffsetOf(in); got != want {
			t.Fatalf("tzOffsetOf(%q)=%d, want %d", in, got, want)
		}
	}
}

func TestValidateRange(t *testing.T) {
	cases := []struct {
		start, end string
		wantErr    bool
	}{
		{"2026-07-01", "2026-07-07", false},
		{"2026-07-07", "2026-07-01", true},  // 结束早于开始
		{"2026/07/01", "2026-07-07", true},  // 格式错误
		{"2026-07-01", "bad", true},         // 格式错误
		{"2026-07-01", "2026-07-01", false}, // 同一天合法
	}
	for _, c := range cases {
		err := validateRange(c.start, c.end)
		if (err != nil) != c.wantErr {
			t.Fatalf("validateRange(%q,%q) err=%v, wantErr=%v", c.start, c.end, err, c.wantErr)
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
	if got := descOf([]struct {
		Value string `json:"value"`
	}{{Value: "晴"}}); got != "晴" {
		t.Fatalf("descOf=%q, want 晴", got)
	}
}

func TestBuildReportFromDemo(t *testing.T) {
	w, err := demoWeather("北京")
	if err != nil {
		t.Fatalf("demoWeather 报错: %v", err)
	}
	rep := buildReport("北京", w, 3, 8, 8)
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
	if rep := buildReport("上海", w, 99, 0, 8); len(rep.Forecast) != 3 {
		t.Fatalf("days 超界应夹紧到 3, got %d", len(rep.Forecast))
	}
	if rep := buildReport("上海", w, 0, 0, 8); len(rep.Forecast) != 0 {
		t.Fatalf("days=0 应返回 0 条预报, got %d", len(rep.Forecast))
	}
}

// 回归测试：某天的 hourly 为空数组时，buildReport 曾按下标 0 取值导致 panic。
func TestBuildReportEmptyHourly(t *testing.T) {
	raw := `{
  "current_condition": [{"temp_C":"26","FeelsLikeC":"28","humidity":"65","weatherDesc":[{"value":"晴"}],"windspeedKmph":"12"}],
  "nearest_area": [{"areaName":[{"value":"测试市"}]}],
  "weather": [{"date":"2026-08-06","mintempC":"24","maxtempC":"31","hourly":[]}]
}`
	var w weatherResponse
	if err := json.Unmarshal([]byte(raw), &w); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	rep := buildReport("测试市", &w, 3, 0, 8)
	if len(rep.Forecast) != 1 {
		t.Fatalf("应有 1 天预报, got %d", len(rep.Forecast))
	}
	if rep.Forecast[0].Desc != "-" {
		t.Fatalf("无 hourly 时描述应退化为 -, got %q", rep.Forecast[0].Desc)
	}
	if rep.Forecast[0].MaxC != "31" {
		t.Fatalf("最高温应仍为 31, got %q", rep.Forecast[0].MaxC)
	}
}

// 回归测试：Archive 接口各数组长度不一致时不应越界 panic。
func TestBuildHistoryPointsRaggedArrays(t *testing.T) {
	var a archiveResult
	a.Daily.Time = []string{"2026-07-01", "2026-07-02", "2026-07-03"}
	a.Daily.TempMax = []float64{30, 31} // 故意比 Time 短
	a.Daily.TempMin = []float64{20}
	a.Daily.TempMean = nil
	a.Daily.PrecipSum = []float64{1.5, 0, 2.0}

	pts := buildHistoryPoints(&a)
	if len(pts) != 3 {
		t.Fatalf("应按 Time 长度产出 3 条, got %d", len(pts))
	}
	if pts[2].TempMax != 0 || pts[1].TempMin != 0 || pts[0].TempMean != 0 {
		t.Fatalf("缺失字段应留 0, got %+v", pts)
	}
	if pts[0].TempMax != 30 || pts[2].Precip != 2.0 {
		t.Fatalf("已有字段应正确填充, got %+v", pts)
	}
}

func TestSummarize(t *testing.T) {
	pts := []HistoryPoint{
		{Date: "2026-07-01", TempMax: 30, TempMin: 20, TempMean: 25, Precip: 0},
		{Date: "2026-07-02", TempMax: 35, TempMin: 24, TempMean: 29, Precip: 5.2},
		{Date: "2026-07-03", TempMax: 28, TempMin: 18, TempMean: 23, Precip: 0.05},
	}
	s := summarize(pts)
	if s.Days != 3 {
		t.Fatalf("天数应为 3, got %d", s.Days)
	}
	if s.MaxTemp != 35 || s.MaxTempDate != "2026-07-02" {
		t.Fatalf("最高温应为 35(07-02), got %.1f(%s)", s.MaxTemp, s.MaxTempDate)
	}
	if s.MinTemp != 18 || s.MinTempDate != "2026-07-03" {
		t.Fatalf("最低温应为 18(07-03), got %.1f(%s)", s.MinTemp, s.MinTempDate)
	}
	if math.Abs(s.AvgMean-25.6666) > 0.01 {
		t.Fatalf("平均气温应约 25.67, got %.4f", s.AvgMean)
	}
	if math.Abs(s.TotalPrecip-5.25) > 0.001 {
		t.Fatalf("总降水应为 5.25, got %.3f", s.TotalPrecip)
	}
	// 0.05mm 属痕量，不计入雨天
	if s.RainyDays != 1 {
		t.Fatalf("雨天应为 1 天, got %d", s.RainyDays)
	}
}

func TestSummarizeEmpty(t *testing.T) {
	if s := summarize(nil); s.Days != 0 {
		t.Fatalf("空输入应返回零值, got %+v", s)
	}
}
