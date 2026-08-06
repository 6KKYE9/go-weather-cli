# go-weather-cli

天气查询工具，带命令行版和网页界面版。

- 界面版（Web UI）：浏览器打开即可查询，带历史天气表格
- 命令行版：当前天气、多日预报、逐 3 小时、JSON 输出、文件导出
- 历史天气：查过去任意日期（Open-Meteo 免费接口，无需 Key）

## 数据来源

| 功能 | 接口 | 是否需要 Key |
| ---- | ---- | ---- |
| 当前/预报天气 | wttr.in | 否 |
| 城市转坐标 | Open-Meteo Geocoding | 否 |
| 历史天气 | Open-Meteo Archive | 否 |

## 环境要求

- Go 1.21 及以上（本项目用 Go 1.26 开发）
- 可访问互联网

## 使用方法

### 1. 界面版（带图形界面）

```bash
go run . -mode web
# 或编译后运行
go build -o weather.exe .
./weather.exe -mode web
```

启动后打开浏览器访问 **http://localhost:8080**：

- 当前天气：输入城市、预报天数、逐小时条数，查询实时天气（实时查询失败时自动回退到内置演示数据，界面始终有结果）。
- 历史天气：输入城市与日期范围，查询过去任意日期的天气表格。

### 2. 命令行版

```bash
# 当前天气 + 3 天预报（默认城市 Beijing）
go run . -mode cli

# 多城市 + 今天逐 3 小时预报
go run . -city 北京,上海 -days 3 -hours 4

# JSON 模式
go run . -city 北京 -json

# 导出结果到文件
go run . -city 北京,上海 -out result.json

# 历史天气 + 区间汇总（原来只有网页版能查）
go run . -city 北京 -from 2026-07-01 -to 2026-07-05
go run . -city 北京,上海 -from 2026-07-01 -to 2026-07-05 -json -out hist.json
```

历史模式的输出末尾会附一行汇总：

```text
【历史天气】北京, 中国  (时区 Asia/Shanghai)
  2026-07-01  21.5°C ~ 31.1°C  均温 26.5°C  降水 0.3mm
  ...
【汇总】3 天  最高 38.0°C(2026-07-03)  最低 21.5°C(2026-07-01)  平均 29.0°C  总降水 2.8mm  雨天 3 天
```

## 命令行参数

| 参数 | 说明 | 默认 |
| ---- | ---- | ---- |
| `-mode` | 运行模式：`cli`=命令行, `web`=网页界面 | `cli` |
| `-city` | 查询城市，逗号/空格分隔多个 | `Beijing` |
| `-days` | 预报天数 1~3 | `3` |
| `-hours` | 显示今天逐 3 小时预报条数（0=不显示） | `0` |
| `-from` | 历史天气开始日期 `YYYY-MM-DD`（须与 `-to` 同用） | 空 |
| `-to` | 历史天气结束日期 `YYYY-MM-DD` | 空 |
| `-json` | 以 JSON 格式输出 | `false` |
| `-out` | 把结果写入指定文件（JSON 格式） | 空 |

## 代码讲解（给初学者）

- 历史天气：`history.go` 先用 Geocoding API 把城市名变成经纬度，再查 Archive API。`fetchHistory` 会先校验日期范围（格式 `2006-01-02` 且开始 ≤ 结束），并对 Archive 请求做最多 3 次重试，缓解偶发网络抖动。
- 时区修正：wttr.in 返回的逐 3 小时时段是 UTC 时间。旧版硬编码 `+8` 近似北京时间，对非北京城市会算错；现在 `localHour` 接收时区偏移参数，`tzOffsetOf` 按城市名估算偏移（兜底 +8），Web 版还会用 Geocoding 返回的 `timezone` 字段换算真实本地时间。
- Web 界面：`server.go` 用 `net/http` 起服务，`/` 返回内联 HTML 页面，`/api/history` 返回历史天气 JSON（含 `timezone` 字段），`/api/current` 返回当前/预报天气 JSON（复用命令行的 `buildReport` 逻辑，离线可用 `demoWeather` 兜底）。
- 模式分发：`main()` 用 `-mode` 决定走 CLI 还是启动 Web 服务。
- 没引入 GUI 框架（如 Fyne 需要 C 编译器），用浏览器做界面，少一层依赖。

## 几处已修的坑

- **空 `hourly` 导致崩溃**：`buildReport` 原来直接取 `d.Hourly[mid]` 当天气描述。wttr.in 偶尔某天只给温度不给时段，`hourly` 为空数组，这时索引 0 会 panic 退出。现在先判长度，取不到就显示 `-`。
- **历史数据数组不等长导致崩溃**：Archive 接口是"列式"返回（`time`/`temperature_2m_max`/... 各一个数组），原代码按 `len(time)` 去索引其他数组。一旦某个数组更短就越界 panic。现在每个数组单独判长度，缺失留 0。
- **历史天气时区错误**：Archive 请求没带 `timezone` 参数，接口默认按 GMT 返回，连"每天"的边界都是按 GMT 切的。北京 7-01 的最低温因此从 21.5°C 被算成 24.2°C。现在带上 `timezone=auto`，接口按经纬度返回当地时区（北京为 `Asia/Shanghai`）。

## 测试

命令行版的核心纯函数（时段换算、城市拆分、描述取值、报告构建）带 `weather_test.go`：

```powershell
go test ./...
```

涵盖 `localHour`（UTC→本地近似）、`splitCities`（中英文/多分隔符）、`descOf`、`buildReport`（演示数据天数/逐小时条数钳制）、`summarize`（区间汇总）等，
并为上面两个 panic 各留了一条回归测试（`TestBuildReportEmptyHourly`、`TestBuildHistoryPointsRaggedArrays`）。

## 常见问题

**Q: 界面版打不开？**
A: 确认运行了 `-mode web`，且浏览器访问 http://localhost:8080；端口被占用可改 `server.go` 里的 `:8080`。

**Q: 历史天气查不了太早的日期？**
A: Open-Meteo Archive 一般提供约 1940 年至今的数据，过老日期可能无数据。
