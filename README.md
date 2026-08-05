# go-weather-cli

一个用 Go 编写的**命令行天气查询工具（终极版）**。

无需 API Key，数据来自免费的 [wttr.in](https://wttr.in) 服务。

## 功能一览（终极版）

- 🌤 多日天气预报（今天 / 明天 / 后天，`-days` 控制）
- 🕐 **逐 3 小时精细预报**（`-hours` 显示今天各时段，近似北京时间）
- 🏙 多城市批量查询（逗号/空格分隔）
- 📦 **JSON 输出模式**（`-json`，便于脚本/其他程序消费）
- 💾 **结果导出到文件**（`-out`）
- 🌡 当前实况：温度、体感、湿度、风速
- ⏱ 自动超时保护，网络异常时给出友好提示

## 环境要求

- Go 1.21 及以上（本项目用 Go 1.26 开发）
- 可访问互联网（需能访问 wttr.in）

## 使用方法

### 直接运行（需要 Go 环境）

```bash
# 默认城市 Beijing，3 天预报
go run .

# 多城市 + 今天逐 3 小时预报（显示前 4 个时段）
go run . -city 北京,上海 -days 3 -hours 4

# JSON 模式
go run . -city 北京 -json

# 导出结果到文件
go run . -city 北京,上海 -out result.json
```

### 编译为可执行文件

```bash
go build -o weather.exe .
./weather.exe -city 北京 -days 2 -hours 8
```

## 命令行参数

| 参数     | 说明                                            | 默认值    |
| -------- | ----------------------------------------------- | --------- |
| `-city`  | 查询城市，逗号/空格分隔多个，如 `北京,上海`      | `Beijing` |
| `-days`  | 预报天数：1~3                                    | `3`       |
| `-hours` | 显示今天逐 3 小时预报条数（0=不显示）            | `0`       |
| `-json`  | 以 JSON 格式输出（便于程序消费）                 | `false`   |
| `-out`   | 把结果写入指定文件（始终为 JSON 格式）           | 空        |

## 输出示例

人类可读模式：
```
------------------------------------------------------
【当前实况】 Beijing  Sunny  31°C（体感 36°C）  湿度 60%  风速 5 km/h
【今日逐 3 小时预报】
  08:00  30°C  Sunny
  11:00  33°C  Sunny
  14:00  35°C  Sunny
  17:00  34°C  Sunny
【未来天气预报】
  今天 (2026-08-05): Sunny  25°C ~ 36°C
  明天 (2026-08-06): Smoky haze  27°C ~ 37°C
  后天 (2026-08-07): Patchy rain nearby  24°C ~ 31°C
------------------------------------------------------
```

JSON 模式（`-json`）示例：
```json
[
  {
    "city": "Beijing",
    "current": { "desc": "Sunny", "temp_c": "31", "feels_like_c": "36", "humidity": "60", "wind_kmph": "5" },
    "forecast": [
      { "label": "今天", "date": "2026-08-05", "desc": "Sunny", "min_c": "25", "max_c": "36" }
    ],
    "hourly_today": [
      { "time": "08:00", "temp_c": "30", "desc": "Sunny" }
    ]
  }
]
```

## 项目结构

```
go-weather-cli/
├── go.mod     # Go 模块定义
├── main.go    # 主程序：查询 + 多日/逐时预报 + JSON/文件输出
├── README.md  # 项目说明
└── .gitignore # 忽略编译产物
```

## 代码讲解（给初学者）

- `weatherResponse` / `cityReport`：JSON 解析用 `json` 标签；输出用独立的精简结构，避免暴露无用字段。
- `json.MarshalIndent`：把结构体转成格式化 JSON 字符串。
- `os.WriteFile`：把结果写入文件（权限 `0644`）。
- `localHour`：wttr.in 的时段是 UTC，简单 +8 近似北京时间。
- `buildReport`：把原始 API 响应「裁剪」成对外友好的结构，核心解耦思路。

## 常见问题

**Q: 提示“请求天气服务失败”？**
A: 检查网络是否能访问 wttr.in，或稍后重试。

**Q: 逐小时时间是 UTC 还是北京时间？**
A: 程序已按 +8 小时近似转换为北京时间显示（受 wttr.in 数据限制，为近似值）。
