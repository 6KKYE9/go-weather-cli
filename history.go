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

	api := fmt.Sprintf(
		"https://archive-api.open-meteo.com/v1/archive?latitude=%f&longitude=%f&start_date=%s&end_date=%s&daily=temperature_2m_max,temperature_2m_min,temperature_2m_mean,precipitation_sum",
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

	n := len(a.Daily.Time)
	points := make([]HistoryPoint, 0, n)
	for i := 0; i < n; i++ {
		points = append(points, HistoryPoint{
			Date:     a.Daily.Time[i],
			TempMax:  a.Daily.TempMax[i],
			TempMin:  a.Daily.TempMin[i],
			TempMean: a.Daily.TempMean[i],
			Precip:   a.Daily.PrecipSum[i],
		})
	}
	return points, name, a.Timezone, nil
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
