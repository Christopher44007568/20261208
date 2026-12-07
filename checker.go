package main

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
)

// maxDecodedBytes is the per-resource decoded size limit enforced by policy.
const maxDecodedBytes = 256 * 1024

// allowedMIMEs maps resource category to the MIME prefixes/types the policy allows.
var allowedMIMEs = map[string][]string{
	"image":    {"image/png", "image/jpeg", "image/gif", "image/webp", "image/svg+xml"},
	"font":     {"font/woff", "font/woff2", "font/ttf", "font/otf", "application/font-woff", "application/x-font-woff"},
	"document": {"application/pdf", "text/plain", "text/csv"},
}

// Finding kinds, kept stable for the frontend.
const (
	KindOK          = "ok"
	KindBadFormat   = "bad_format"   // malformed data URI syntax
	KindBadEncoding = "bad_encoding" // base64 / percent decoding failed
	KindMIMEBlocked = "mime_blocked" // MIME not allowed by policy
	KindOversize    = "oversize"     // decoded payload exceeds limit
)

type CheckRequest struct {
	Category string `json:"category"` // image | font | document
	URI      string `json:"uri"`
}

type CheckResult struct {
	Category     string `json:"category"`
	MIME         string `json:"mime"`
	Encoding     string `json:"encoding"` // base64 | percent | none
	EncodedLen   int    `json:"encodedLen"`
	DecodedBytes int    `json:"decodedBytes"`
	LimitBytes   int    `json:"limitBytes"`
	Kind         string `json:"kind"`
	Message      string `json:"message"`
}

func mimeAllowed(category, mime string) bool {
	for _, m := range allowedMIMEs[category] {
		if m == mime {
			return true
		}
	}
	return false
}

// checkDataURI parses "data:[<mime>][;base64],<payload>" and validates it.
func checkDataURI(req CheckRequest) CheckResult {
	res := CheckResult{Category: req.Category, LimitBytes: maxDecodedBytes, Kind: KindOK}

	if !strings.HasPrefix(req.URI, "data:") {
		res.Kind = KindBadFormat
		res.Message = "格式错误：缺少 data: 前缀"
		return res
	}
	comma := strings.IndexByte(req.URI, ',')
	if comma < 0 {
		res.Kind = KindBadFormat
		res.Message = "格式错误：缺少元数据与载荷之间的逗号"
		return res
	}
	meta, payload := req.URI[len("data:"):comma], req.URI[comma+1:]
	res.EncodedLen = len(payload)

	isBase64 := false
	mime := "text/plain"
	if meta != "" {
		parts := strings.Split(meta, ";")
		if parts[0] != "" {
			mime = strings.ToLower(parts[0])
		}
		for _, p := range parts[1:] {
			if strings.EqualFold(p, "base64") {
				isBase64 = true
			} else if !strings.Contains(p, "=") {
				res.Kind = KindBadFormat
				res.Message = fmt.Sprintf("格式错误：无法识别的元数据标记 %q", p)
				return res
			}
		}
	}
	res.MIME = mime

	var decoded []byte
	if isBase64 {
		res.Encoding = "base64"
		b, err := base64.StdEncoding.DecodeString(strings.Map(func(r rune) rune {
			if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
				return -1
			}
			return r
		}, payload))
		if err != nil {
			res.Kind = KindBadEncoding
			res.Message = "编码错误：base64 解码失败"
			return res
		}
		decoded = b
	} else {
		res.Encoding = "percent"
		s, err := url.PathUnescape(payload)
		if err != nil {
			res.Kind = KindBadEncoding
			res.Message = "编码错误：百分号转义无效"
			return res
		}
		decoded = []byte(s)
	}
	res.DecodedBytes = len(decoded)

	if !mimeAllowed(req.Category, mime) {
		res.Kind = KindMIMEBlocked
		res.Message = fmt.Sprintf("MIME 被策略阻止：%s 不允许用于 %s 资源", mime, req.Category)
		return res
	}
	if res.DecodedBytes > maxDecodedBytes {
		res.Kind = KindOversize
		res.Message = fmt.Sprintf("超限：解码后 %d 字节，超过 %d 字节上限", res.DecodedBytes, maxDecodedBytes)
		return res
	}
	res.Message = "通过策略检查"
	return res
}
