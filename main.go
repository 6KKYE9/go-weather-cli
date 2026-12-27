// go-weather-cli 是一个用 Go 编写的命令行天气查询工具（终极版）。
//
// 在进阶版基础上新增：
//   - 逐 3 小时精细预报（-hours 显示当天逐时段）
//   - JSON 输出模式（-json），方便被其他程序/脚本消费
//   - 结果导出到文件（-out 文件名）
//
// 数据来自免费的 wttr.in 服务（https://wttr.in），无需 API Key。
// 适合 Go 初学者学习：HTTP 请求、JSON 解析、flag 参数、切片遍历、
// 结构体与 JSON 互转（Marshal/Unmarshal）、文件写入。
package main

import (
	"encoding/json" // JSON 解析与生成
	"flag"          // 命令行参数
	"fmt"           // 格式化输出
	"io"            // 读取 HTTP 响应体
	"net/http"      // HTTP 请求
	"net/url"       // 城市名 URL 编码
	"os"            // 退出、写文件
	"strings"       // 字符串处理
	"time"          // HTTP 超时
)

// ---------- 数据结构 ----------

// weatherResponse 对应 wttr.in JSON 接口（format=j1）中关心的字段。
type weatherResponse struct {
	CurrentCondition []struct {
		TempC       string `json:"temp_C"`
		TempF       string `json:"temp_F"`
		FeelsLikeC  string `json:"FeelsLikeC"`
		Humidity    string `json:"humidity"`
		WeatherDesc []struct {
			Value string `json:"value"`
		} `json:"weatherDesc"`
		WindSpeedKmph string `json:"windspeedKmph"`
	} `json:"current_condition"`

	NearestArea []struct {
		AreaName []struct {
			Value string `json:"value"`
		} `json:"areaName"`
	} `json:"nearest_area"`

	// Weather 是未来几天预报；Weather[0].Hourly 是当天逐 3 小时数据。
	Weather []struct {
		Date     string `json:"date"`
		MaxtempC string `json:"maxtempC"`
		MintempC string `json:"mintempC"`
		Hourly   []struct {
			Time        string `json:"time"` // "0","300","600"...900...表示 UTC 时段
			TempC       string `json:"tempC"`
			WeatherDesc []struct {
				Value string `json:"value"`
			} `json:"weatherDesc"`
		} `json:"hourly"`
	} `json:"weather"`
}

// 给 JSON 模式用的精简输出结构（只暴露关键字段，便于消费）。
type cityReport struct {
	City        string        `json:"city"`
	Current     currentReport `json:"current"`
	Forecast    []dayReport   `json:"forecast"`
	HourlyToday []hourReport  `json:"hourly_today,omitempty"`
}

type currentReport struct {
	Desc      string `json:"desc"`
	TempC     string `json:"temp_c"`
	FeelsLike string `json:"feels_like_c"`
	Humidity  string `json:"humidity"`
	WindKmph  string `json:"wind_kmph"`
}

type dayReport struct {
	Label string `json:"label"`
	Date  string `json:"date"`
	Desc  string `json:"desc"`
	MinC  string `json:"min_c"`
	MaxC  string `json:"max_c"`
}

type hourReport struct {
	Time  string `json:"time"` // 本地时段，如 "00:00"
	TempC string `json:"temp_c"`
	Desc  string `json:"desc"`
}

// ---------- 查询 ----------

// queryWeather 向 wttr.in 发起请求并解析天气数据。
// 内置最多 3 次重试，规避偶发的网络连接中断。
func queryWeather(city string) (*weatherResponse, error) {
	encodedCity := url.QueryEscape(city)
	apiURL := fmt.Sprintf("https://wttr.in/%s?format=j1", encodedCity)

	client := &http.Client{Timeout: 15 * time.Second}

	const maxRetry = 3
	var lastErr error
	for attempt := 1; attempt <= maxRetry; attempt++ {
		resp, err := client.Get(apiURL)
		if err != nil {
			lastErr = fmt.Errorf("请求天气服务失败: %w", err)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond) // 退避后重试
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close() // 立即关闭，避免重试时资源堆积
		if err != nil {
			lastErr = fmt.Errorf("读取响应失败: %w", err)
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
			continue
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
	return nil, lastErr
}

// ---------- 辅助函数 ----------

// demoWeather 返回一份内置的样例天气数据，仅用于 -demo 离线模式，
// 让没有网络时也能完整跑通解析、排版、JSON 输出这套流程。
func demoWeather(city string) (*weatherResponse, error) {
	raw := `{
  "current_condition": [{
    "temp_C": "26", "temp_F": "79", "FeelsLikeC": "28", "humidity": "65",
    "weatherDesc": [{"value": "局部多云"}], "windspeedKmph": "12"
  }],
  "nearest_area": [{"areaName": [{"value": "` + city + `"}]}],
  "weather": [
    {"date": "2026-08-06", "mintempC": "24", "maxtempC": "31",
     "hourly": [
       {"time": "0", "tempC": "25", "weatherDesc": [{"value": "晴"}]},
       {"time": "300", "tempC": "24", "weatherDesc": [{"value": "晴"}]},
       {"time": "600", "tempC": "25", "weatherDesc": [{"value": "多云"}]},
       {"time": "900", "tempC": "28", "weatherDesc": [{"value": "局部多云"}]},
       {"time": "1200", "tempC": "30", "weatherDesc": [{"value": "局部多云"}]},
       {"time": "1500", "tempC": "31", "weatherDesc": [{"value": "晴"}]},
       {"time": "1800", "tempC": "29", "weatherDesc": [{"value": "晴"}]},
       {"time": "2100", "tempC": "27", "weatherDesc": [{"value": "多云"}]}
     ]},
    {"date": "2026-08-07", "mintempC": "25", "maxtempC": "33",
     "hourly": [{"time": "1200", "tempC": "33", "weatherDesc": [{"value": "晴"}]}]},
    {"date": "2026-08-08", "mintempC": "26", "maxtempC": "34",
     "hourly": [{"time": "1200", "tempC": "34", "weatherDesc": [{"value": "晴"}]}]}
  ]
}`
	var w weatherResponse
	if err := json.Unmarshal([]byte(raw), &w); err != nil {
		return nil, err
	}
	return &w, nil
}

var dayLabels = []string{"今天", "明天", "后天", "大后天"}

func matchedCityName(w *weatherResponse, fallback string) string {
	if len(w.NearestArea) > 0 && len(w.NearestArea[0].AreaName) > 0 {
		return w.NearestArea[0].AreaName[0].Value
	}
	return fallback
}

func descOf(descs []struct {
	Value string `json:"value"`
}) string {
	if len(descs) > 0 {
		return descs[0].Value
	}
	return "-"
}

func dayLabel(i int, date string) string {
	if i >= 0 && i < len(dayLabels) {
		return dayLabels[i]
	}
	return date
}

// localHour 把 wttr.in 的 UTC 时段（如 "300"=03:00 UTC）按指定时区偏移 offset（小时）
// 转换成当地时间字符串。offset 由调用方根据城市所在时区传入（如北京为 +8）。
func localHour(utc string, offset int) string {
	h := 0
	fmt.Sscanf(utc, "%d", &h)
	h = (h/100 + offset) % 24
	if h < 0 {
		h += 24
	}
	return fmt.Sprintf("%02d:00", h)
}

// tzOffsetOf 根据城市名（中文或英文）估算相对 UTC 的时区偏移小时数。
// 覆盖常见城市；查不到时兜底返回 +8（北京时间），保证逐小时时段显示合理。
func tzOffsetOf(city string) int {
	switch strings.ToLower(strings.TrimSpace(city)) {
	case "北京", "beijing", "上海", "shanghai", "广州", "guangzhou",
		"深圳", "shenzhen", "成都", "chengdu", "重庆", "chongqing",
		"杭州", "hangzhou", "武汉", "wuhan", "西安", "xian", "xi'an",
		"香港", "hong kong", "台北", "taipei", "singapore", "新加坡":
		return 8
	case "东京", "tokyo", "首尔", "seoul":
		return 9
	case "曼谷", "bangkok", "雅加达", "jakarta":
		return 7
	case "新德里", "new delhi", "孟买", "mumbai", "kolkata":
		return 5
	case "莫斯科", "moscow":
		return 3
	case "伦敦", "london", "里斯本", "lisbon":
		return 0
	case "巴黎", "paris", "柏林", "berlin", "罗马", "rome", "马德里", "madrid":
		return 1
	case "纽约", "new york", "多伦多", "toronto", "华盛顿", "washington":
		return -5
	case "洛杉矶", "los angeles", "旧金山", "san francisco", "seattle":
		return -8
	case "悉尼", "sydney", "墨尔本", "melbourne":
		return 10
	}
	return 8
}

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

// buildReport 把原始响应转换成给 JSON 模式用的精简结构。
// tzOffset 为城市所在时区相对 UTC 的偏移小时数（如北京 +8），用于逐小时时段换算。
func buildReport(city string, w *weatherResponse, days, hours, tzOffset int) cityReport {
	c := w.CurrentCondition[0]
	r := cityReport{
		City: matchedCityName(w, city),
		Current: currentReport{
			Desc:      descOf(c.WeatherDesc),
			TempC:     c.TempC,
			FeelsLike: c.FeelsLikeC,
			Humidity:  c.Humidity,
			WindKmph:  c.WindSpeedKmph,
		},
	}
	for i := 0; i < days && i < len(w.Weather); i++ {
		d := w.Weather[i]
		// 取正午前后的时段代表当天天气；Hourly 可能为空（接口偶尔只给温度不给时段），
		// 这种情况下不能索引取值，否则会越界 panic，退化成 "-" 即可。
		desc := "-"
		if len(d.Hourly) > 0 {
			mid := 0
			for j, hh := range d.Hourly {
				if hh.Time == "1200" || hh.Time == "900" {
					mid = j
				}
			}
			desc = descOf(d.Hourly[mid].WeatherDesc)
		}
		r.Forecast = append(r.Forecast, dayReport{
			Label: dayLabel(i, d.Date),
			Date:  d.Date,
			Desc:  desc,
			MinC:  d.MintempC,
			MaxC:  d.MaxtempC,
		})
	}
	if hours > 0 && len(w.Weather) > 0 {
		for i, hh := range w.Weather[0].Hourly {
			if i >= hours {
				break
			}
			r.HourlyToday = append(r.HourlyToday, hourReport{
				Time:  localHour(hh.Time, tzOffset),
				TempC: hh.TempC,
				Desc:  descOf(hh.WeatherDesc),
			})
		}
	}
	return r
}

// ---------- 输出 ----------

func printHuman(report cityReport) {
	fmt.Printf("【当前实况】 %s  %s  %s°C（体感 %s°C）  湿度 %s%%  风速 %s km/h\n",
		report.City, report.Current.Desc, report.Current.TempC,
		report.Current.FeelsLike, report.Current.Humidity, report.Current.WindKmph)
	if len(report.HourlyToday) > 0 {
		fmt.Println("【今日逐 3 小时预报】")
		for _, h := range report.HourlyToday {
			fmt.Printf("  %s  %s°C  %s\n", h.Time, h.TempC, h.Desc)
		}
	}
	if len(report.Forecast) > 0 {
		fmt.Println("【未来天气预报】")
		for _, d := range report.Forecast {
			fmt.Printf("  %s (%s): %s  %s°C ~ %s°C\n", d.Label, d.Date, d.Desc, d.MinC, d.MaxC)
		}
	}
}

func printJSON(reports []cityReport) error {
	data, err := json.MarshalIndent(reports, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

// historyOutput 是 -from/-to 历史模式的输出结构。
type historyOutput struct {
	City   string         `json:"city"`
	TZ     string         `json:"timezone,omitempty"`
	Points []HistoryPoint `json:"points"`
	Stats  HistoryStats   `json:"stats"`
}

// runHistory 查询若干城市的历史天气并输出（文本或 JSON）。
// 单个城市失败不影响其他城市，全部失败才返回错误。
func runHistory(cities []string, start, end string, asJSON bool, outPath string) error {
	if len(cities) == 0 {
		return fmt.Errorf("错误：城市名不能为空")
	}
	if err := validateRange(start, end); err != nil {
		return err
	}

	var results []historyOutput
	for _, city := range cities {
		points, name, tz, err := fetchHistory(city, start, end)
		if err != nil {
			fmt.Fprintf(os.Stderr, "查询 %q 历史天气失败: %v\n", city, err)
			continue
		}
		res := historyOutput{City: name, TZ: tz, Points: points, Stats: summarize(points)}
		results = append(results, res)
		if !asJSON {
			printHistory(res)
		}
	}
	if len(results) == 0 {
		return fmt.Errorf("所有城市的历史天气查询均失败")
	}

	if asJSON {
		data, err := json.MarshalIndent(results, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(data))
	}
	if outPath != "" {
		data, err := json.MarshalIndent(results, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(outPath, data, 0644); err != nil {
			return fmt.Errorf("写文件失败: %w", err)
		}
		fmt.Printf("已导出 %d 个城市的历史数据到 %s\n", len(results), outPath)
	}
	return nil
}

func printHistory(h historyOutput) {
	fmt.Printf("【历史天气】%s", h.City)
	if h.TZ != "" {
		fmt.Printf("  (时区 %s)", h.TZ)
	}
	fmt.Println()
	for _, p := range h.Points {
		fmt.Printf("  %s  %.1f°C ~ %.1f°C  均温 %.1f°C  降水 %.1fmm\n",
			p.Date, p.TempMin, p.TempMax, p.TempMean, p.Precip)
	}
	s := h.Stats
	fmt.Printf("【汇总】%d 天  最高 %.1f°C(%s)  最低 %.1f°C(%s)  平均 %.1f°C  总降水 %.1fmm  雨天 %d 天\n",
		s.Days, s.MaxTemp, s.MaxTempDate, s.MinTemp, s.MinTempDate, s.AvgMean, s.TotalPrecip, s.RainyDays)
}

// ---------- 主流程 ----------

func main() {
	mode := flag.String("mode", "cli", "运行模式：cli=命令行, web=网页界面")
	cities := flag.String("city", "Beijing", "要查询的城市（可逗号/空格分隔多个）")
	days := flag.Int("days", 3, "预报天数 1~3")
	hours := flag.Int("hours", 0, "显示今天逐 3 小时预报条数（0=不显示）")
	asJSON := flag.Bool("json", false, "以 JSON 格式输出（便于程序消费）")
	out := flag.String("out", "", "把结果写入指定文件（如 result.json），不写则只打印")
	demo := flag.Bool("demo", false, "离线演示模式：用内置样例数据，不联网也能跑通完整流程")
	histStart := flag.String("from", "", "历史天气开始日期 YYYY-MM-DD（与 -to 一起用）")
	histEnd := flag.String("to", "", "历史天气结束日期 YYYY-MM-DD")
	flag.Parse()

	// 历史天气模式：之前只有网页版能查，命令行没有入口，这里补上。
	if *histStart != "" || *histEnd != "" {
		if *histStart == "" || *histEnd == "" {
			fmt.Fprintln(os.Stderr, "错误：-from 和 -to 需要同时指定")
			os.Exit(1)
		}
		if err := runHistory(splitCities(*cities), *histStart, *histEnd, *asJSON, *out); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			os.Exit(1)
		}
		return
	}

	// web 模式：启动图形化网页界面（纯标准库，无需 C 编译器）。
	if *mode == "web" {
		addr := ":8080"
		if err := StartServer(addr); err != nil {
			fmt.Fprintf(os.Stderr, "启动 Web 服务失败: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// demo 模式：直接用内置样例 JSON 解析，方便没有网络时验证程序本身。
	if *demo {
		var reports []cityReport
		cityList := splitCities(*cities)
		if len(cityList) == 0 {
			cityList = []string{"北京"}
		}
		for _, city := range cityList {
			w, err := demoWeather(city)
			if err != nil {
				fmt.Fprintf(os.Stderr, "演示数据错误: %v\n", err)
				continue
			}
			rep := buildReport(city, w, *days, *hours, tzOffsetOf(city))
			reports = append(reports, rep)
			if !*asJSON {
				printHuman(rep)
			}
		}
		if *asJSON {
			if err := printJSON(reports); err != nil {
				fmt.Fprintf(os.Stderr, "生成 JSON 失败: %v\n", err)
				os.Exit(1)
			}
		}
		if *out != "" {
			data, _ := json.MarshalIndent(reports, "", "  ")
			if err := os.WriteFile(*out, data, 0644); err != nil {
				fmt.Fprintf(os.Stderr, "写文件失败: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("已写入 %s\n", *out)
		}
		return
	}

	cityList := splitCities(*cities)
	if len(cityList) == 0 {
		fmt.Fprintln(os.Stderr, "错误：城市名不能为空。使用 -city 指定，例如 -city 上海")
		os.Exit(1)
	}
	if *days < 1 {
		*days = 1
	}
	if *days > 3 {
		*days = 3
	}

	var reports []cityReport
	for _, city := range cityList {
		fmt.Println("------------------------------------------------------")
		w, err := queryWeather(city)
		if err != nil {
			fmt.Fprintf(os.Stderr, "查询 %q 失败: %v\n", city, err)
			continue
		}
		rep := buildReport(city, w, *days, *hours, tzOffsetOf(city))
		reports = append(reports, rep)
		if !*asJSON {
			printHuman(rep)
		}
	}
	fmt.Println("------------------------------------------------------")

	// JSON 模式：所有城市结果一次性输出。
	if *asJSON {
		if err := printJSON(reports); err != nil {
			fmt.Fprintf(os.Stderr, "生成 JSON 失败: %v\n", err)
			os.Exit(1)
		}
	}

	// 导出到文件（JSON 模式更易被消费，这里始终导出 JSON）。
	if *out != "" {
		data, err := json.MarshalIndent(reports, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "导出失败: %v\n", err)
			os.Exit(1)
		}
		if err := os.WriteFile(*out, data, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "写文件失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("已导出 %d 个城市的结果到 %s\n", len(reports), *out)
	}
}
