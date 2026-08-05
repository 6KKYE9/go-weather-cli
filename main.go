// go-weather-cli 是一个用 Go 编写的命令行天气查询工具（进阶版）。
//
// 相比基础版，进阶版新增：
//   - 多日天气预报（今天 / 明天 / 后天，可用 -days 控制天数）
//   - 多城市批量查询（可同时传入多个 -city 参数）
//   - 每日最高/最低温、天气概况
//
// 数据来自免费的 wttr.in 服务（https://wttr.in），无需 API Key。
// 适合 Go 初学者学习：HTTP 请求、JSON 解析、flag 重复参数、切片遍历、错误处理。
package main

import (
	"encoding/json" // 解析 wttr.in 返回的 JSON
	"flag"          // 解析命令行参数
	"fmt"           // 格式化输出
	"io"            // 读取 HTTP 响应体
	"net/http"      // 发起 HTTP 请求
	"net/url"       // 城市名 URL 编码
	"os"            // 退出程序、读取参数
	"strings"       // 字符串处理
	"time"          // HTTP 超时
)

// weatherResponse 对应 wttr.in JSON 接口（format=j1）中我们关心的字段。
type weatherResponse struct {
	CurrentCondition []struct {
		TempC       string `json:"temp_C"`       // 当前摄氏温度
		TempF       string `json:"temp_F"`       // 当前华氏温度
		FeelsLikeC  string `json:"FeelsLikeC"`   // 体感温度
		Humidity    string `json:"humidity"`     // 湿度
		WeatherDesc []struct {
			Value string `json:"value"` // 天气描述
		} `json:"weatherDesc"`
		WindSpeedKmph string `json:"windspeedKmph"` // 风速
	} `json:"current_condition"`

	NearestArea []struct {
		AreaName []struct {
			Value string `json:"value"` // 匹配到的真实城市名
		} `json:"areaName"`
	} `json:"nearest_area"`

	// Weather 是未来几天的预报数组（下标 0=今天，1=明天，2=后天…）。
	Weather []struct {
		Date        string `json:"date"`        // 日期，如 "2026-08-05"
		MaxtempC    string `json:"maxtempC"`    // 当日最高温
		MintempC    string `json:"mintempC"`    // 当日最低温
		Hourly      []struct {
			Time        string `json:"time"`        // 时段，如 "0","300","600"...（每 3 小时）
			TempC       string `json:"tempC"`       // 该时段温度
			WeatherDesc []struct {
				Value string `json:"value"` // 该时段天气描述
			} `json:"weatherDesc"`
		} `json:"hourly"`
	} `json:"weather"`
}

// dayLabels 按下标给出“今天/明天/后天/大后天”的中文标签。
var dayLabels = []string{"今天", "明天", "后天", "大后天"}

// queryWeather 向 wttr.in 发起请求并解析天气数据。
func queryWeather(city string) (*weatherResponse, error) {
	encodedCity := url.QueryEscape(city)
	apiURL := fmt.Sprintf("https://wttr.in/%s?format=j1", encodedCity)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("请求天气服务失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("天气服务返回错误状态码 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var w weatherResponse
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, fmt.Errorf("解析天气数据失败: %w", err)
	}

	if len(w.CurrentCondition) == 0 {
		return nil, fmt.Errorf("未找到 %q 的天气数据，请检查城市名是否正确", city)
	}

	return &w, nil
}

// matchedCityName 返回 wttr.in 实际匹配到的城市名。
func matchedCityName(w *weatherResponse, fallback string) string {
	if len(w.NearestArea) > 0 && len(w.NearestArea[0].AreaName) > 0 {
		return w.NearestArea[0].AreaName[0].Value
	}
	return fallback
}

// descOf 取天气描述数组里的第一个值。
func descOf(descs []struct{ Value string `json:"value"` }) string {
	if len(descs) > 0 {
		return descs[0].Value
	}
	return "-"
}

// dayLabel 根据下标返回“今天/明天/后天…”标签，超出范围用日期代替。
func dayLabel(i int, date string) string {
	if i >= 0 && i < len(dayLabels) {
		return dayLabels[i]
	}
	return date
}

// printCurrent 打印当前实时天气。
func printCurrent(city string, w *weatherResponse) {
	c := w.CurrentCondition[0]
	fmt.Printf("【当前实况】 %s  %s  %s°C（体感 %s°C）  湿度 %s%%  风速 %s km/h\n",
		matchedCityName(w, city), descOf(c.WeatherDesc), c.TempC, c.FeelsLikeC, c.Humidity, c.WindSpeedKmph)
}

// printForecast 打印未来 days 天的预报。
func printForecast(city string, w *weatherResponse, days int) {
	if len(w.Weather) == 0 {
		return
	}
	fmt.Println("【未来天气预报】")
	for i := 0; i < days && i < len(w.Weather); i++ {
		d := w.Weather[i]
		label := dayLabel(i, d.Date)
		midDesc := descOf(d.Hourly[midHourlyIndex(d)].WeatherDesc)
		fmt.Printf("  %s (%s): %s  %s°C ~ %s°C\n",
			label, d.Date, midDesc, d.MintempC, d.MaxtempC)
	}
}

// midHourlyIndex 取当天“中午前后”的时段索引，用于概况描述（找不到就取第一个）。
func midHourlyIndex(d struct {
	Date        string `json:"date"`
	MaxtempC    string `json:"maxtempC"`
	MintempC    string `json:"mintempC"`
	Hourly      []struct {
		Time        string `json:"time"`
		TempC       string `json:"tempC"`
		WeatherDesc []struct {
			Value string `json:"value"`
		} `json:"weatherDesc"`
	} `json:"hourly"`
}) int {
	for i, h := range d.Hourly {
		if h.Time == "1200" || h.Time == "900" {
			return i
		}
	}
	if len(d.Hourly) > 0 {
		return 0
	}
	return 0
}

func main() {
	// 支持多个 -city 参数：go run . -city 北京 -city 上海
	cities := flag.String("city", "Beijing", "要查询的城市（可多次传入，如 -city 北京 -city 上海）")
	days := flag.Int("days", 3, "预报天数：1=仅今天, 2=今天+明天, 3=今天+明天+后天")
	flag.Parse()

	// flag 不支持原生多值，这里按逗号拆分 -city，兼容 "北京,上海" 写法。
	cityList := splitCities(*cities)
	if len(cityList) == 0 {
		fmt.Fprintln(os.Stderr, "错误：城市名不能为空。使用 -city 指定，例如 -city 上海")
		os.Exit(1)
	}

	// 限制 days 在 1~3。
	if *days < 1 {
		*days = 1
	}
	if *days > 3 {
		*days = 3
	}

	for _, city := range cityList {
		fmt.Println("------------------------------------------------------")
		w, err := queryWeather(city)
		if err != nil {
			fmt.Fprintf(os.Stderr, "查询 %q 失败: %v\n", city, err)
			continue
		}
		printCurrent(city, w)
		printForecast(city, w, *days)
	}
	fmt.Println("------------------------------------------------------")
}

// splitCities 把 -city 参数按逗号/空格拆分成多个城市。
func splitCities(s string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ' ' || r == '，'
	}) {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}
