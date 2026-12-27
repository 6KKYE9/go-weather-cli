package main

// server.go 提供 Web 界面（纯标准库 net/http，无需任何 CGO / 前端框架）：
//   - GET /            返回天气查询页面（城市 + 日期范围）
//   - GET /api/history 返回历史天气 JSON，给前端用
//
// 这样既有“界面”，又不需要 gcc/MinGW 等 C 编译器，开箱即跑。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// historyAPI 处理 /api/history?city=北京&start=2026-07-01&end=2026-07-07
func historyAPI(w http.ResponseWriter, r *http.Request) {
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	start := r.URL.Query().Get("start")
	end := r.URL.Query().Get("end")

	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if city == "" || start == "" || end == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "缺少 city / start / end 参数"})
		return
	}

	points, name, tz, err := fetchHistory(city, start, end)
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	json.NewEncoder(w).Encode(map[string]interface{}{
		"city":     name,
		"timezone": tz,
		"start":    start,
		"end":      end,
		"points":   points,
	})
}

// indexPage 返回查询页面 HTML（内联 CSS/JS，单文件即可运行）。
func indexPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, indexHTML)
}

// currentAPI 处理 /api/current?city=北京&days=3&hours=0
// 复用命令行的解析/排版逻辑，离线可用 demoWeather 兜底。
func currentAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	if city == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": "缺少 city 参数"})
		return
	}
	days := 3
	if d := r.URL.Query().Get("days"); d != "" {
		fmt.Sscanf(d, "%d", &days)
	}
	hours := 0
	if h := r.URL.Query().Get("hours"); h != "" {
		fmt.Sscanf(h, "%d", &hours)
	}
	if days < 1 {
		days = 1
	}
	if days > 3 {
		days = 3
	}

	// 优先实时查询；失败则回退到内置演示数据（保证界面永远有结果）。
	var wth *weatherResponse
	var err error
	if wth, err = queryWeather(city); err != nil {
		wth, _ = demoWeather(city)
	}
	// 用 Open-Meteo 地理编码推断城市所在时区，让逐小时时段更准。
	offset := tzOffsetOf(city)
	if _, _, tz, gerr := geocode(city); gerr == nil && tz != "" {
		if loc, lerr := time.LoadLocation(tz); lerr == nil {
			_, offSec := time.Now().In(loc).Zone()
			offset = offSec / 3600
		}
	}
	rep := buildReport(city, wth, days, hours, offset)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"city":   rep.City,
		"demo":   err != nil,
		"report": rep,
	})
}

// StartServer 启动 Web 服务，监听 addr（如 ":8080"）。
func StartServer(addr string) error {
	http.HandleFunc("/", indexPage)
	http.HandleFunc("/api/history", historyAPI)
	http.HandleFunc("/api/current", currentAPI)
	fmt.Printf("天气查询界面已启动： http://localhost%s\n", addr)
	srv := &http.Server{Addr: addr, ReadHeaderTimeout: 10 * time.Second}
	return srv.ListenAndServe()
}

// indexHTML 是前端页面。纯原生 JS，调用 /api/history 渲染表格。
const indexHTML = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>天气历史查询</title>
<style>
  * { box-sizing: border-box; }
  body { font-family: -apple-system, "Microsoft YaHei", sans-serif; margin: 0;
         background: linear-gradient(135deg,#1e3c72,#2a5298); color: #fff; min-height: 100vh; }
  .wrap { max-width: 880px; margin: 0 auto; padding: 32px 16px; }
  h1 { font-size: 26px; margin-bottom: 4px; }
  .sub { opacity: .8; margin-bottom: 24px; }
  .card { background: rgba(255,255,255,.1); border-radius: 12px; padding: 20px;
          backdrop-filter: blur(6px); }
  .row { display: flex; gap: 12px; flex-wrap: wrap; }
  .row > div { flex: 1; min-width: 160px; }
  label { display: block; font-size: 13px; opacity: .85; margin-bottom: 6px; }
  input { width: 100%; padding: 10px 12px; border: none; border-radius: 8px;
          font-size: 14px; }
  button { margin-top: 16px; width: 100%; padding: 12px; border: none; border-radius: 8px;
           background: #ffd166; color: #1e3c72; font-size: 16px; font-weight: 700; cursor: pointer; }
  button:hover { background: #ffc233; }
  #status { margin-top: 14px; font-size: 14px; min-height: 20px; }
  table { width: 100%; border-collapse: collapse; margin-top: 18px; font-size: 14px; }
  th, td { padding: 9px 10px; text-align: center; border-bottom: 1px solid rgba(255,255,255,.15); }
  th { background: rgba(255,255,255,.15); }
  .err { color: #ffb3b3; }
  .ok { color: #b9f6ca; }
  .cur { font-size: 16px; margin-top: 14px; padding: 12px;
         background: rgba(255,255,255,.12); border-radius: 8px; }
  .sub2 { margin-top: 12px; opacity: .85; font-size: 13px; }
  .hours { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 6px; }
  .hours span { background: rgba(255,255,255,.1); padding: 6px 10px; border-radius: 8px;
                font-size: 13px; }

</style>
</head>
<body>
<div class="wrap">
  <h1>🌤 天气历史查询</h1>
  <div class="sub">数据来源：Open-Meteo（免费，无需 Key）。可查询过去任意日期的天气。</div>
  <div class="card">
    <div class="row">
      <div>
        <label>城市</label>
        <input id="city" value="北京" placeholder="如 北京 / Shanghai">
      </div>
      <div>
        <label>开始日期</label>
        <input id="start" type="date" value="2026-07-01">
      </div>
      <div>
        <label>结束日期</label>
        <input id="end" type="date" value="2026-07-07">
      </div>
    </div>
    <button onclick="query()">查询历史天气</button>
    <div id="status"></div>
    <div id="result"></div>
  </div>

  <div class="card" style="margin-top:18px">
    <div class="row">
      <div>
        <label>城市（当前天气）</label>
        <input id="curCity" value="北京" placeholder="如 北京 / Shanghai">
      </div>
      <div style="flex:0 0 140px">
        <label>预报天数</label>
        <input id="curDays" type="number" min="1" max="3" value="3">
      </div>
      <div style="flex:0 0 140px">
        <label>逐小时条数</label>
        <input id="curHours" type="number" min="0" max="8" value="0">
      </div>
    </div>
    <button onclick="queryCurrent()">查询当前天气</button>
    <div id="curStatus"></div>
    <div id="curResult"></div>
  </div>
</div>
<script>
function query() {
  const city = document.getElementById('city').value.trim();
  const start = document.getElementById('start').value;
  const end = document.getElementById('end').value;
  const status = document.getElementById('status');
  const result = document.getElementById('result');
  status.textContent = '查询中…'; status.className = '';
  result.innerHTML = '';
  if (!city || !start || !end) { status.textContent = '请填完整城市与日期'; status.className = 'err'; return; }
  fetch('/api/history?city=' + encodeURIComponent(city) + '&start=' + start + '&end=' + end)
    .then(r => r.json().then(d => ({ok: r.ok, d})))
    .then(({ok, d}) => {
      if (!ok) { status.textContent = '出错：' + d.error; status.className = 'err'; return; }
      status.textContent = '✅ ' + d.city + '：' + d.start + ' ~ ' + d.end + '，共 ' + d.points.length + ' 天';
      status.className = 'ok';
      let html = '<table><thead><tr><th>日期</th><th>最高温(°C)</th><th>最低温(°C)</th><th>平均温(°C)</th><th>降水量(mm)</th></tr></thead><tbody>';
      d.points.forEach(p => {
        html += '<tr><td>' + p.date + '</td><td>' + p.temp_max.toFixed(1) + '</td><td>' +
                p.temp_min.toFixed(1) + '</td><td>' + p.temp_mean.toFixed(1) + '</td><td>' +
                p.precip_mm.toFixed(1) + '</td></tr>';
      });
      html += '</tbody></table>';
      result.innerHTML = html;
    })
    .catch(e => { status.textContent = '请求失败：' + e; status.className = 'err'; });
}

function queryCurrent() {
  const city = document.getElementById('curCity').value.trim();
  const days = document.getElementById('curDays').value || 3;
  const hours = document.getElementById('curHours').value || 0;
  const status = document.getElementById('curStatus');
  const result = document.getElementById('curResult');
  status.textContent = '查询中…'; status.className = '';
  result.innerHTML = '';
  if (!city) { status.textContent = '请填写城市'; status.className = 'err'; return; }
  fetch('/api/current?city=' + encodeURIComponent(city) + '&days=' + days + '&hours=' + hours)
    .then(r => r.json().then(d => ({ok: r.ok, d})))
    .then(({ok, d}) => {
      if (!ok) { status.textContent = '出错：' + d.error; status.className = 'err'; return; }
      if (d.demo) status.textContent = '✅ ' + d.city + '（演示数据，实时查询失败已自动回退）';
      else status.textContent = '✅ ' + d.city;
      status.className = 'ok';
      const c = d.report.current;
      let html = '<div class="cur">🌡 ' + d.city + '：' + c.desc + ' ' + c.temp_c +
                 '°C（体感 ' + c.feels_like_c + '°C） 湿度 ' + c.humidity +
                 '% 风速 ' + c.wind_kmph + ' km/h</div>';
      if (d.report.hourly_today && d.report.hourly_today.length) {
        html += '<div class="sub2">今日逐 3 小时：</div><div class="hours">';
        d.report.hourly_today.forEach(h => {
          html += '<span>' + h.time + ' ' + h.temp_c + '°C ' + h.desc + '</span>';
        });
        html += '</div>';
      }
      if (d.report.forecast && d.report.forecast.length) {
        html += '<table><thead><tr><th>日期</th><th>天气</th><th>最低</th><th>最高</th></tr></thead><tbody>';
        d.report.forecast.forEach(f => {
          html += '<tr><td>' + f.label + '(' + f.date + ')</td><td>' + f.desc +
                  '</td><td>' + f.min_c + '°C</td><td>' + f.max_c + '°C</td></tr>';
        });
        html += '</tbody></table>';
      }
      result.innerHTML = html;
    })
    .catch(e => { status.textContent = '请求失败：' + e; status.className = 'err'; });
}
</script>
</body>
</html>`
