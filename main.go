// go-weather-cli 是一个用 Go 编写的命令行天气查询工具。
//
// 它调用免费的 wttr.in 服务（https://wttr.in）获取指定城市的当前天气，
// 不需要任何 API Key，适合 Go 初学者学习：HTTP 请求、JSON 解析、flag 参数、错误处理。
package main

import (
	"encoding/json" // 用于解析 wttr.in 返回的 JSON
	"flag"          // 用于解析命令行参数
	"fmt"           // 用于格式化输出
	"io"            // 用于读取 HTTP 响应体
	"net/http"      // 用于发起 HTTP 请求
	"net/url"       // 用于对城市名进行 URL 编码
	"os"            // 用于退出程序、读取命令行参数
	"strings"       // 用于字符串处理
	"time"          // 用于设置 HTTP 超时
)

// weatherResponse 对应 wttr.in JSON 接口里我们关心的字段。
// JSON 字段名通过 `json:"..."` 标签映射，方便直接解析。
type weatherResponse struct {
	CurrentCondition []struct {
		TempC           string `json:"temp_C"`           // 当前摄氏温度
		TempF           string `json:"temp_F"`           // 当前华氏温度
		FeelsLikeC      string `json:"FeelsLikeC"`       // 体感温度（摄氏）
		Humidity        string `json:"humidity"`         // 湿度
		WeatherDesc     []struct {
			Value string `json:"value"` // 天气描述，如 "Sunny"
		} `json:"weatherDesc"`
		WindSpeedKmph string `json:"windspeedKmph"` // 风速（公里/小时）
	} `json:"current_condition"`
	NearestArea []struct {
		AreaName []struct {
			Value string `json:"value"` // 匹配到的城市名
		} `json:"areaName"`
	} `json:"nearest_area"`
}

// queryWeather 向 wttr.in 发起请求并解析返回的天气数据。
// city 是需要查询的城市名；返回解析后的结构体与可能的错误。
func queryWeather(city string) (*weatherResponse, error) {
	// 对城市名做 URL 编码，支持中文、空格等特殊字符。
	encodedCity := url.QueryEscape(city)

	// wttr.in 的 JSON 接口地址：/?format=j1
	apiURL := fmt.Sprintf("https://wttr.in/%s?format=j1", encodedCity)

	// 创建带超时的 HTTP 客户端，避免网络卡住时一直等待。
	client := &http.Client{Timeout: 15 * time.Second}

	// 发起 GET 请求。
	resp, err := client.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("请求天气服务失败: %w", err)
	}
	// 无论成功失败，都要关闭响应体，防止资源泄漏。
	defer resp.Body.Close()

	// 读取完整的响应内容。
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}

	// 状态码非 200 时给出友好提示。
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("天气服务返回错误状态码 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	// 解析 JSON 到结构体。
	var w weatherResponse
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, fmt.Errorf("解析天气数据失败: %w", err)
	}

	// 简单校验，确保关键数据存在。
	if len(w.CurrentCondition) == 0 {
		return nil, fmt.Errorf("未找到 %q 的天气数据，请检查城市名是否正确", city)
	}

	return &w, nil
}

// printWeather 将天气数据格式化打印到终端。
func printWeather(city string, w *weatherResponse) {
	c := w.CurrentCondition[0]

	// 优先显示 wttr.in 返回的真实匹配城市名。
	matched := city
	if len(w.NearestArea) > 0 && len(w.NearestArea[0].AreaName) > 0 {
		matched = w.NearestArea[0].AreaName[0].Value
	}

	desc := ""
	if len(c.WeatherDesc) > 0 {
		desc = c.WeatherDesc[0].Value
	}

	fmt.Println("==================== 天气查询结果 ====================")
	fmt.Printf("城市:         %s\n", matched)
	fmt.Printf("天气:         %s\n", desc)
	fmt.Printf("当前温度:     %s°C (%.1f°F)\n", c.TempC, toFloat(c.TempF))
	fmt.Printf("体感温度:     %s°C\n", c.FeelsLikeC)
	fmt.Printf("湿度:         %s%%\n", c.Humidity)
	fmt.Printf("风速:         %s km/h\n", c.WindSpeedKmph)
	fmt.Println("====================================================")
}

// toFloat 把字符串安全地转成 float64，解析失败返回 0。
func toFloat(s string) float64 {
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}

func main() {
	// 定义命令行参数：-city 指定城市，默认 "Beijing"。
	city := flag.String("city", "Beijing", "要查询天气的城市名（支持中文，如 北京）")
	flag.Parse()

	if strings.TrimSpace(*city) == "" {
		fmt.Fprintln(os.Stderr, "错误：城市名不能为空。使用 -city 参数指定，例如 -city 上海")
		os.Exit(1)
	}

	// 查询天气。
	w, err := queryWeather(*city)
	if err != nil {
		fmt.Fprintf(os.Stderr, "查询失败: %v\n", err)
		os.Exit(1)
	}

	// 打印结果。
	printWeather(*city, w)
}
