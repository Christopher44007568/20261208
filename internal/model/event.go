// Package model defines the immutable violation event and import parsing.
package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Event is one imported CSP violation report. Events are immutable: replay
// results are appended as separate Run records and never mutate an event.
type Event struct {
	ID                 string         `json:"id"`
	BatchID            string         `json:"batchId"`
	SourceName         string         `json:"sourceName,omitempty"`
	ImportedAt         string         `json:"importedAt"`
	ReportReceivedAt   string         `json:"reportReceivedAt,omitempty"`
	PageURI            string         `json:"pageUri"`
	PageHost           string         `json:"pageHost"`
	Referrer           string         `json:"referrer,omitempty"`
	BlockedURI         string         `json:"blockedUri"`
	ResourceHost       string         `json:"resourceHost"`
	Directive          string         `json:"directive"`
	RawDirective       string         `json:"rawDirective,omitempty"`
	OriginalPolicy     string         `json:"originalPolicy,omitempty"`
	CapturedPolicyHash string         `json:"capturedPolicyHash,omitempty"`
	CapturedPolicyVer  string         `json:"capturedPolicyVersion,omitempty"`
	Disposition        string         `json:"disposition,omitempty"`
	StatusCode         int            `json:"statusCode,omitempty"`
	LineNumber         int            `json:"lineNumber,omitempty"`
	ColumnNumber       int            `json:"columnNumber,omitempty"`
	SourceFile         string         `json:"sourceFile,omitempty"`
	Sample             string         `json:"sample,omitempty"`
	Raw                map[string]any `json:"raw,omitempty"`
}

// CSPReport is the standard report-uri / report-to envelope.
type CSPReport struct {
	DocumentURI        string `json:"document-uri"`
	Referrer           string `json:"referrer"`
	ViolatedDirective  string `json:"violated-directive"`
	EffectiveDirective string `json:"effective-directive"`
	OriginalPolicy     string `json:"original-policy"`
	Disposition        string `json:"disposition"`
	BlockedURI         string `json:"blocked-uri"`
	LineNumber         int    `json:"line-number"`
	ColumnNumber       int    `json:"column-number"`
	SourceFile         string `json:"source-file"`
	StatusCode         int    `json:"status-code"`
	ScriptSample       string `json:"script-sample"`
}

// ImportBatch records one import operation (append-only provenance).
type ImportBatch struct {
	ID         string `json:"id"`
	SourceName string `json:"sourceName,omitempty"`
	Format     string `json:"format"`
	ImportedAt string `json:"importedAt"`
	Total      int    `json:"total"`
	Added      int    `json:"added"`
	Skipped    int    `json:"skipped"`
}

// ParseResult is the outcome of parsing an import payload.
type ParseResult struct {
	Reports []CSPReport
	Format  string
}

// ParsePayload auto-detects the encoding of local violation data:
// a single {"csp-report": ...} envelope, a bare report object, a JSON array
// of reports/envelopes, or JSONL (one report per line).
func ParsePayload(content []byte) (*ParseResult, error) {
	trimmed := strings.TrimSpace(string(content))
	if trimmed == "" {
		return nil, fmt.Errorf("导入内容为空")
	}

	// JSONL: first non-empty line is not a JSON array/object envelope alone.
	if strings.HasPrefix(trimmed, "{") && strings.Contains(trimmed, "\n") {
		// Could be a pretty-printed single object; try whole JSON first.
		var env struct {
			CSPReport *CSPReport `json:"csp-report"`
		}
		if err := json.Unmarshal(content, &env); err == nil && env.CSPReport != nil {
			return &ParseResult{Reports: []CSPReport{*env.CSPReport}, Format: "csp-report"}, nil
		}
		if rep, err := decodeBareReport(content); err == nil {
			return &ParseResult{Reports: []CSPReport{rep}, Format: "report"}, nil
		}
		return parseJSONL(content)
	}

	if strings.HasPrefix(trimmed, "[") {
		var rawItems []json.RawMessage
		if err := json.Unmarshal(content, &rawItems); err != nil {
			return nil, fmt.Errorf("JSON 数组解析失败: %w", err)
		}
		out := &ParseResult{Format: "json-array"}
		for i, item := range rawItems {
			rep, err := decodeReportItem(item)
			if err != nil {
				return nil, fmt.Errorf("数组第 %d 项解析失败: %w", i+1, err)
			}
			out.Reports = append(out.Reports, rep)
		}
		return out, nil
	}

	// Single object: envelope or bare report.
	var env struct {
		CSPReport *CSPReport `json:"csp-report"`
	}
	if err := json.Unmarshal(content, &env); err == nil && env.CSPReport != nil {
		return &ParseResult{Reports: []CSPReport{*env.CSPReport}, Format: "csp-report"}, nil
	}
	rep, err := decodeBareReport(content)
	if err != nil {
		return nil, fmt.Errorf("无法识别的违规事件格式（支持 csp-report 信封、裸报告、JSON 数组、JSONL）: %w", err)
	}
	return &ParseResult{Reports: []CSPReport{rep}, Format: "report"}, nil
}

func parseJSONL(content []byte) (*ParseResult, error) {
	out := &ParseResult{Format: "jsonl"}
	for i, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		rep, err := decodeReportItem([]byte(line))
		if err != nil {
			return nil, fmt.Errorf("JSONL 第 %d 行解析失败: %w", i+1, err)
		}
		out.Reports = append(out.Reports, rep)
	}
	if len(out.Reports) == 0 {
		return nil, fmt.Errorf("JSONL 中没有有效报告")
	}
	return out, nil
}

func decodeReportItem(raw json.RawMessage) (CSPReport, error) {
	var env struct {
		CSPReport *CSPReport `json:"csp-report"`
	}
	if err := json.Unmarshal(raw, &env); err == nil && env.CSPReport != nil {
		return *env.CSPReport, nil
	}
	return decodeBareReport(raw)
}

func decodeBareReport(raw []byte) (CSPReport, error) {
	var rep CSPReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		return CSPReport{}, err
	}
	if rep.DocumentURI == "" && rep.BlockedURI == "" && rep.EffectiveDirective == "" && rep.ViolatedDirective == "" {
		return CSPReport{}, fmt.Errorf("缺少 document-uri/blocked-uri/指令字段")
	}
	return rep, nil
}

// NewEvent converts a parsed report into a stored immutable event.
func NewEvent(rep CSPReport, batchID, sourceName string, now time.Time) *Event {
	directive := strings.TrimSpace(rep.EffectiveDirective)
	rawDirective := strings.TrimSpace(rep.ViolatedDirective)
	if directive == "" && rawDirective != "" {
		// violated-directive looks like "script-src 'self' https://...";
		// the first token is the directive name.
		directive = strings.ToLower(strings.Fields(rawDirective)[0])
	}
	directive = strings.ToLower(strings.TrimSpace(directive))

	pageHost := hostOf(rep.DocumentURI)
	resHost := hostOf(rep.BlockedURI)
	if resHost == "" && strings.EqualFold(rep.BlockedURI, "inline") {
		resHost = "(inline)"
	}
	if resHost == "" && strings.EqualFold(rep.BlockedURI, "eval") {
		resHost = "(eval)"
	}

	raw := map[string]any{}
	_ = json.Unmarshal(mustJSON(rep), &raw)

	e := &Event{
		BatchID:          batchID,
		SourceName:       sourceName,
		ImportedAt:       now.UTC().Format(TimestampLayout),
		ReportReceivedAt: now.UTC().Format(TimestampLayout),
		PageURI:          rep.DocumentURI,
		PageHost:         pageHost,
		Referrer:         rep.Referrer,
		BlockedURI:       rep.BlockedURI,
		ResourceHost:     resHost,
		Directive:        directive,
		RawDirective:     rawDirective,
		OriginalPolicy:   rep.OriginalPolicy,
		Disposition:      rep.Disposition,
		StatusCode:       rep.StatusCode,
		LineNumber:       rep.LineNumber,
		ColumnNumber:     rep.ColumnNumber,
		SourceFile:       rep.SourceFile,
		Sample:           rep.ScriptSample,
		Raw:              raw,
	}
	if rep.OriginalPolicy != "" {
		e.CapturedPolicyHash = PolicyHash(rep.OriginalPolicy)
	}
	e.ID = e.dedupeID()
	return e
}

// PolicyHash returns the stable short hash used to match a report's
// original-policy text against immutable policy versions.
func PolicyHash(policyText string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(policyText)))
	return "pol-" + hex.EncodeToString(sum[:])[:12]
}

func (e *Event) dedupeID() string {
	key := strings.Join([]string{
		e.PageURI, e.BlockedURI, e.Directive, e.RawDirective,
		fmt.Sprintf("%d", e.LineNumber), fmt.Sprintf("%d", e.ColumnNumber),
		e.Sample, e.OriginalPolicy,
	}, "\x00")
	sum := sha256.Sum256([]byte(key))
	return "evt_" + hex.EncodeToString(sum[:])[:16]
}

// DedupeKey is the stable identity used to skip re-imported identical events.
func (e *Event) DedupeKey() string { return e.ID }

func hostOf(rawURI string) string {
	rawURI = strings.TrimSpace(rawURI)
	if rawURI == "" {
		return ""
	}
	if strings.EqualFold(rawURI, "inline") || strings.EqualFold(rawURI, "eval") {
		return "(" + strings.ToLower(rawURI) + ")"
	}
	if strings.HasPrefix(rawURI, "data:") {
		return "(data-uri)"
	}
	if strings.HasPrefix(rawURI, "blob:") {
		return "(blob-uri)"
	}
	u, err := url.Parse(rawURI)
	if err != nil || u.Host == "" {
		// Relative URL: take the first path segment hint; caller resolves.
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
