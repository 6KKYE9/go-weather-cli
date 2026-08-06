# go-weather-cli

一个用 Go 编写的**天气工具（界面版 + 命令行版）**。

- 🖥 **界面版（Web UI）**：浏览器打开即可查询，带历史天气表格
- 💻 **命令行版**：当前天气、多日预报、逐 3 小时、JSON 输出、文件导出
- 📅 **历史天气**：查询过去任意日期（Open-Meteo 免费接口，无需 Key）

所有功能均为**纯 Go 标准库**实现，不需要任何 C 编译器（如 gcc/MinGW），开箱即跑。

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

### 1. 界面版（推荐，带图形界面）

```bash
go run . -mode web
# 或编译后运行
go build -o weather.exe .
./weather.exe -mode web
```

启动后打开浏览器访问 **http://localhost:8080**：

- **当前天气**：输入城市、预报天数、逐小时条数，查询实时天气（实时查询失败时自动回退到内置演示数据，界面始终有结果）。
- **历史天气**：输入城市与日期范围，查询过去任意日期的天气表格。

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
```

## 命令行参数

| 参数 | 说明 | 默认 |
| ---- | ---- | ---- |
| `-mode` | 运行模式：`cli`=命令行, `web`=网页界面 | `cli` |
| `-city` | 查询城市，逗号/空格分隔多个 | `Beijing` |
| `-days` | 预报天数 1~3 | `3` |
| `-hours` | 显示今天逐 3 小时预报条数（0=不显示） | `0` |
| `-json` | 以 JSON 格式输出 | `false` |
| `-out` | 把结果写入指定文件（JSON 格式） | 空 |

## 项目结构

```
go-weather-cli/
├── go.mod      # Go 模块（仅标准库）
├── main.go     # 命令行版主逻辑 + 模式分发
├── history.go  # 历史天气数据层（Open-Meteo）
├── server.go   # Web 界面（net/http + 内联前端）
├── README.md   # 项目说明
└── .gitignore  # 忽略编译产物
```

## 代码讲解（给初学者）

- **历史天气**：`history.go` 先用 Geocoding API 把城市名变成经纬度，再查 Archive API。
- **Web 界面**：`server.go` 用 `net/http` 起服务，`/` 返回内联 HTML 页面，`/api/history` 返回历史天气 JSON，`/api/current` 返回当前/预报天气 JSON（复用命令行的 `buildReport` 逻辑，离线可用 `demoWeather` 兜底）。
- **模式分发**：`main()` 用 `-mode` 决定走 CLI 还是启动 Web 服务。
- **纯标准库**：本项目刻意不引入 GUI 框架（如 Fyne 需要 C 编译器），用浏览器做界面，零额外依赖。

## 测试

命令行版的核心纯函数（时段换算、城市拆分、描述取值、报告构建）带 `weather_test.go`：

```powershell
go test ./...
```

涵盖 `localHour`（UTC→本地近似）、`splitCities`（中英文/多分隔符）、`descOf`、`buildReport`（演示数据天数/逐小时条数钳制）等。

## 常见问题

**Q: 界面版打不开？**
A: 确认运行了 `-mode web`，且浏览器访问 http://localhost:8080；端口被占用可改 `server.go` 里的 `:8080`。

**Q: 历史天气查不了太早的日期？**
A: Open-Meteo Archive 一般提供约 1940 年至今的数据，过老日期可能无数据。
