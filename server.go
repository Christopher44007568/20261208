// HTML 内联脚本风险报告器 —— Go 接口模拟器。
// 提供 /api/scan、/api/fix、/api/health 接口，并支持通过
// ?simulate=degraded|fail|timeout 触发异常流程备选数据。
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

// Risk 表示一条内联脚本风险，保留标签、事件与 URL 上下文。
type Risk struct {
	ID        string `json:"id"`
	Type      string `json:"type"` // event-attribute | unsafe-url | dynamic-style | hidden-iframe
	Tag       string `json:"tag"`
	Attribute string `json:"attribute,omitempty"`
	Value     string `json:"value,omitempty"`
	Context   string `json:"context"` // 原始上下文片段（前端仅按文本渲染）
	Line      int    `json:"line"`
	Start     int    `json:"start"` // 命中片段在原文中的字节偏移
	End       int    `json:"end"`
	AttrStart int    `json:"attrStart"` // 属性片段偏移（移除属性用）
	AttrEnd   int    `json:"attrEnd"`
}

type scanRequest struct {
	HTML string `json:"html"`
}

type scanResponse struct {
	Status   string `json:"status"` // ok | degraded | error
	Fallback bool   `json:"fallback"`
	Message  string `json:"message,omitempty"`
	Risks    []Risk `json:"risks"`
}

type fixAction struct {
	ID       string `json:"id"`
	Strategy string `json:"strategy"` // remove-attribute | remove-element | neutralize-url
}

type fixRequest struct {
	HTML    string      `json:"html"`
	Actions []fixAction `json:"actions"`
}

type fixResponse struct {
	Status  string   `json:"status"`
	HTML    string   `json:"html"`
	Applied int      `json:"applied"`
	Skipped []string `json:"skipped,omitempty"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/health", handleHealth)
	mux.HandleFunc("/api/scan", handleScan)
	mux.HandleFunc("/api/fix", handleFix)
	mux.Handle("/", http.FileServer(http.Dir("static")))

	addr := ":" + getenv("PORT", "8090")
	log.Printf("内联脚本风险报告器接口模拟器已启动: http://localhost%s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// fallbackRisks 异常流程备选数据：主扫描不可用时返回的静态样例，
// 始终带明确 status，便于前端区分降级结果。
func fallbackRisks() []Risk {
	sample := `<a href="javascript:alert(1)" onclick="track()">demo</a>` +
		`<iframe src="https://evil.example" style="display:none"></iframe>`
	risks := scanHTML(sample)
	for i := range risks {
		risks[i].ID = fmt.Sprintf("fb%d", i)
	}
	return risks
}

func handleScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, scanResponse{Status: "error", Message: "仅支持 POST"})
		return
	}
	var req scanRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, scanResponse{Status: "error", Message: "请求体不是合法 JSON"})
		return
	}

	switch r.URL.Query().Get("simulate") {
	case "degraded":
		writeJSON(w, http.StatusOK, scanResponse{
			Status: "degraded", Fallback: true,
			Message: "扫描引擎降级：返回内置备选数据",
			Risks:   fallbackRisks(),
		})
		return
	case "fail":
		writeJSON(w, http.StatusInternalServerError, scanResponse{
			Status: "error", Fallback: true,
			Message: "扫描引擎异常：已附备选数据",
			Risks:   fallbackRisks(),
		})
		return
	case "timeout":
		time.Sleep(3 * time.Second)
		writeJSON(w, http.StatusGatewayTimeout, scanResponse{
			Status: "error", Fallback: true,
			Message: "扫描引擎超时：已附备选数据",
			Risks:   fallbackRisks(),
		})
		return
	}

	risks := scanHTML(req.HTML)
	if risks == nil {
		risks = []Risk{}
	}
	writeJSON(w, http.StatusOK, scanResponse{Status: "ok", Risks: risks})
}

// handleFix 对选中的风险按策略修复：remove-attribute 移除属性、
// remove-element 移除整个标签、neutralize-url 将 URL 置为 #。
// 服务端重新扫描以定位风险，保证只作用于提交的选中项。
func handleFix(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, fixResponse{Status: "error"})
		return
	}
	var req fixRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, fixResponse{Status: "error"})
		return
	}

	risks := scanHTML(req.HTML)
	byID := map[string]Risk{}
	for _, risk := range risks {
		byID[risk.ID] = risk
	}

	type edit struct {
		start, end int
		repl       string
	}
	var edits []edit
	var skipped []string
	for _, action := range req.Actions {
		risk, ok := byID[action.ID]
		if !ok {
			skipped = append(skipped, action.ID)
			continue
		}
		switch action.Strategy {
		case "remove-attribute":
			if risk.Attribute == "" {
				skipped = append(skipped, action.ID)
				continue
			}
			start := risk.AttrStart
			for start > risk.Start && req.HTML[start-1] == ' ' {
				start--
			}
			edits = append(edits, edit{start, risk.AttrEnd, ""})
		case "remove-element":
			end := risk.End
			if risk.Tag == "iframe" {
				closing := "</iframe>"
				rest := strings.ToLower(req.HTML[end:])
				if idx := strings.Index(rest, closing); idx >= 0 && idx < 4096 {
					end += idx + len(closing)
				}
			}
			edits = append(edits, edit{risk.Start, end, ""})
		case "neutralize-url":
			if risk.Type != "unsafe-url" {
				skipped = append(skipped, action.ID)
				continue
			}
			edits = append(edits, edit{risk.AttrStart, risk.AttrEnd, risk.Attribute + `="#"`})
		default:
			skipped = append(skipped, action.ID)
		}
	}

	sort.Slice(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	out := req.HTML
	applied := 0
	lastStart := len(out) + 1
	for _, e := range edits {
		if e.end > lastStart { // 与已应用的编辑重叠，跳过
			continue
		}
		out = out[:e.start] + e.repl + out[e.end:]
		lastStart = e.start
		applied++
	}
	writeJSON(w, http.StatusOK, fixResponse{Status: "ok", HTML: out, Applied: applied, Skipped: skipped})
}
