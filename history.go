package main

// history.go 负责“历史天气”功能：
//   - 用 Open-Meteo 的免费 Geocoding API 把城市名转成经纬度
//   - 用 Open-Meteo 的 Archive API 查询过去任意日期的天气
// 两个接口都无需 API Key，且在中国网络可访问。
//
// 这是相比之前版本（wttr.in 只给当前/预报）新增的能力。

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// geoResult 是 Geocoding API 返回的结构（只取需要的字段）。
type geoResult struct {
	Results []struct {
		Name      string  `json:"name"`
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
		Country   string  `json:"country"`
	} `json:"results"`
}

// archiveResult 是 Archive（历史天气）API 返回的结构。
type archiveResult struct {
	Timezone string `json:"timezone"`
	Daily    struct {
		Time        []string  `json:"time"`
		TempMax     []float64 `json:"temperature_2m_max"`
		TempMin     []float64 `json:"temperature_2m_min"`
		TempMean    []float64 `json:"temperature_2m_mean"`
		PrecipSum   []float64 `json:"precipitation_sum"`
	} `json:"daily"`
}

// HistoryPoint 是一条历史天气记录，用于对外（前端/JSON）展示。
type HistoryPoint struct {
	Date     string  `json:"date"`
	TempMax  float64 `json:"temp_max"`
	TempMin  float64 `json:"temp_min"`
	TempMean float64 `json:"temp_mean"`
	Precip   float64 `json:"precip_mm"`
}

// validateRange 校验 [start, end] 日期范围是否合法。
// 要求格式均为 "2006-01-02"，且 start <= end。
func validateRange(start, end string) error {
	const layout = "2006-01-02"
	s, err := time.Parse(layout, start)
	if err != nil {
		return fmt.Errorf("开始日期格式应为 %s，收到 %q", layout, start)
	}
	e, err := time.Parse(layout, end)
	if err != nil {
		return fmt.Errorf("结束日期格式应为 %s，收到 %q", layout, end)
	}
	if e.Before(s) {
		return fmt.Errorf("结束日期 %q 不能早于开始日期 %q", end, start)
	}
	return nil
}

// geocode 把城市名转换成经纬度与匹配到的地名。
func geocode(city string) (lat, lon float64, name string, err error) {
	api := fmt.Sprintf("https://geocoding-api.open-meteo.com/v1/search?name=%s&count=1&language=zh",
		url.QueryEscape(city))
	body, err := httpGet(api)
	if err != nil {
		return 0, 0, "", err
	}
	var g geoResult
	if err := json.Unmarshal(body, &g); err != nil {
		return 0, 0, "", fmt.Errorf("解析地理编码失败: %w", err)
	}
	if len(g.Results) == 0 {
		return 0, 0, "", fmt.Errorf("未找到城市 %q，请检查名称", city)
	}
	r := g.Results[0]
	return r.Latitude, r.Longitude, fmt.Sprintf("%s, %s", r.Name, r.Country), nil
}

// fetchHistory 查询指定城市在 [start, end] 日期范围内的历史天气。
// start/end 格式 "2006-01-02"。返回历史记录、匹配到的城市名、该城市所在时区名。
func fetchHistory(city, start, end string) ([]HistoryPoint, string, string, error) {
	if err := validateRange(start, end); err != nil {
		return nil, "", "", err
	}

	lat, lon, name, err := geocode(city)
	if err != nil {
		return nil, "", "", err
	}

	// timezone=auto 让接口按经纬度返回当地时区，否则一律返回 GMT，
	// 日界线也会按 GMT 切分，导致"某天"的数据和当地日历错位。
	api := fmt.Sprintf(
		"https://archive-api.open-meteo.com/v1/archive?latitude=%f&longitude=%f&start_date=%s&end_date=%s&daily=temperature_2m_max,temperature_2m_min,temperature_2m_mean,precipitation_sum&timezone=auto",
		lat, lon, start, end)

	body, err := httpGetRetry(api, 3)
	if err != nil {
		return nil, name, "", err
	}

	var a archiveResult
	if err := json.Unmarshal(body, &a); err != nil {
		return nil, name, "", fmt.Errorf("解析历史天气失败: %w", err)
	}
	if len(a.Daily.Time) == 0 {
		return nil, name, a.Timezone, fmt.Errorf("该日期范围内没有历史天气数据（可能接口未覆盖）")
	}

	return buildHistoryPoints(&a), name, a.Timezone, nil
}

// buildHistoryPoints 把 Archive 接口的"列式"数据转成一行行记录。
// 接口各数组理论上等长，但实测偶尔会缺项；这里对每个数组单独做长度检查，
// 缺失的字段留 0 而不是直接按 Time 的长度硬索引（那样会越界 panic）。
func buildHistoryPoints(a *archiveResult) []HistoryPoint {
	n := len(a.Daily.Time)
	points := make([]HistoryPoint, 0, n)
	at := func(s []float64, i int) float64 {
		if i < len(s) {
			return s[i]
		}
		return 0
	}
	for i := 0; i < n; i++ {
		points = append(points, HistoryPoint{
			Date:     a.Daily.Time[i],
			TempMax:  at(a.Daily.TempMax, i),
			TempMin:  at(a.Daily.TempMin, i),
			TempMean: at(a.Daily.TempMean, i),
			Precip:   at(a.Daily.PrecipSum, i),
		})
	}
	return points
}

// HistoryStats 是一段历史天气的汇总统计。
type HistoryStats struct {
	Days        int     `json:"days"`
	MaxTemp     float64 `json:"max_temp"`
	MaxTempDate string  `json:"max_temp_date"`
	MinTemp     float64 `json:"min_temp"`
	MinTempDate string  `json:"min_temp_date"`
	AvgMean     float64 `json:"avg_mean"`
	TotalPrecip float64 `json:"total_precip_mm"`
	RainyDays   int     `json:"rainy_days"`
}

// summarize 汇总一段历史记录：极值及其日期、平均气温、总降水与雨天数。
// 空输入返回零值，调用方用 Days==0 判断。
func summarize(points []HistoryPoint) HistoryStats {
	var st HistoryStats
	if len(points) == 0 {
		return st
	}
	st.Days = len(points)
	st.MaxTemp, st.MaxTempDate = points[0].TempMax, points[0].Date
	st.MinTemp, st.MinTempDate = points[0].TempMin, points[0].Date
	var sum float64
	for _, p := range points {
		if p.TempMax > st.MaxTemp {
			st.MaxTemp, st.MaxTempDate = p.TempMax, p.Date
		}
		if p.TempMin < st.MinTemp {
			st.MinTemp, st.MinTempDate = p.TempMin, p.Date
		}
		sum += p.TempMean
		st.TotalPrecip += p.Precip
		// 气象上常以 0.1mm 作为"有降水"的下限，低于此视作痕量。
		if p.Precip >= 0.1 {
			st.RainyDays++
		}
	}
	st.AvgMean = sum / float64(len(points))
	return st
}

// httpGetRetry 在 httpGet 基础上增加最多 maxRetry 次重试，缓解偶发网络抖动。
func httpGetRetry(apiURL string, maxRetry int) ([]byte, error) {
	var lastErr error
	for attempt := 1; attempt <= maxRetry; attempt++ {
		body, err := httpGet(apiURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		time.Sleep(time.Duration(attempt) * 400 * time.Millisecond)
	}
	return nil, lastErr
}

// httpGet 发起带超时的 GET 请求并返回完整响应体。
func httpGet(apiURL string) ([]byte, error) {
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("接口返回错误状态码 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}
