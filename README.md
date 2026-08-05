# go-weather-cli

一个用 Go 编写的**命令行天气查询工具**，输入城市名即可在终端查看当前天气。

无需任何 API Key，数据来自免费的 [wttr.in](https://wttr.in) 服务。

适合 Go 初学者学习：HTTP 请求、JSON 解析、`flag` 命令行参数、错误处理。

## 功能

- 查询任意城市的当前天气（支持中文城市名，如 `北京`、`上海`）
- 显示温度、体感温度、天气描述、湿度、风速
- 自动超时保护，网络异常时给出友好提示

## 环境要求

- Go 1.21 及以上（本项目使用 Go 1.26 开发）
- 可访问互联网（需要能访问 wttr.in）

## 使用方法

### 1. 直接运行（需要 Go 环境）

```bash
# 查询默认城市 Beijing
go run .

# 查询指定城市
go run . -city 北京
go run . -city Shanghai
go run . -city Tokyo
```

### 2. 编译为可执行文件后运行

```bash
# 编译（Windows 生成 weather.exe，Linux/Mac 生成 weather）
go build -o weather .

# 运行
./weather -city 上海
```

### 命令行参数

| 参数     | 说明                       | 默认值   |
| -------- | -------------------------- | -------- |
| `-city`  | 要查询天气的城市名         | `Beijing`|

## 输出示例

```
==================== 天气查询结果 ====================
城市:         Beijing
天气:         Sunny
当前温度:     26°C (78.8°F)
体感温度:     26°C
湿度:         40%
风速:         11 km/h
====================================================
```

## 项目结构

```
go-weather-cli/
├── go.mod     # Go 模块定义
├── main.go    # 主程序：天气查询逻辑
├── README.md  # 项目说明
└── .gitignore # 忽略编译产物
```

## 代码讲解（给初学者）

- `queryWeather`：用 `http.Client` 发 GET 请求，读取响应体并 `json.Unmarshal` 解析。
- `weatherResponse` 结构体：用 `json:"字段名"` 标签把 JSON 字段映射到 Go 字段。
- `flag.String`：解析 `-city` 命令行参数。
- `defer resp.Body.Close()`：确保响应体被关闭，避免资源泄漏。
- `os.Exit(1)`：查询失败时以非零状态码退出，方便脚本判断。

## 常见问题

**Q: 提示“请求天气服务失败”？**
A: 检查网络是否能访问 wttr.in，或稍后重试。

**Q: 提示“未找到城市天气数据”？**
A: 城市名拼写可能有误，尝试用英文或更准确地名，例如 `北京` 或 `Beijing`。
