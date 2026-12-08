package negotiation

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

func NormalizeFormat(format string) (string, bool) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		return "", false
	}
	parts := strings.SplitN(format, ";", 2)
	mediaType := strings.TrimSpace(parts[0])
	if mediaType == "" || strings.Count(mediaType, "/") != 1 {
		return "", false
	}
	segments := strings.Split(mediaType, "/")
	for _, segment := range segments {
		if segment == "" {
			return "", false
		}
		for _, r := range segment {
			if r == ' ' || r == '/' || r == '\\' || r == '\x00' {
				return "", false
			}
		}
	}
	return mediaType, true
}

func NormalizeFormats(formats []string) ([]string, error) {
	seen := make(map[string]struct{}, len(formats))
	normalized := make([]string, 0, len(formats))
	for _, format := range formats {
		value, ok := NormalizeFormat(format)
		if !ok {
			return nil, NewAPIError(CodeInvalidRequest, fmt.Sprintf("unsupported clipboard format %q", format))
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		normalized = append(normalized, value)
	}
	if len(normalized) == 0 {
		return nil, NewAPIError(CodeInvalidRequest, "at least one clipboard format is required")
	}
	if len(normalized) > 8 {
		return nil, NewAPIError(CodeInvalidRequest, "at most eight formats are allowed per request")
	}
	sortStrings(normalized)
	return normalized, nil
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j-1] > values[j]; j-- {
			values[j-1], values[j] = values[j], values[j-1]
		}
	}
}

func ComputeClassKey(source, target Region, direction Direction, formats []string) string {
	normalized, _ := NormalizeFormats(formats)
	raw := strings.Join([]string{
		strings.TrimSpace(source.ID),
		strings.TrimSpace(target.ID),
		string(direction),
		strings.Join(normalized, ","),
	}, "|")
	sum := sha256.Sum256([]byte(raw))
	return "class_" + hex.EncodeToString(sum[:16])
}

func NewRequestID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "req_" + fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return "req_" + hex.EncodeToString(raw[:])
}

func sameBinding(a, b CreateInput) bool {
	if a.HostSessionID != b.HostSessionID || a.PluginInstanceID != b.PluginInstanceID ||
		a.Direction != b.Direction || a.Automatic != b.Automatic {
		return false
	}
	if a.Source != b.Source || a.Target != b.Target {
		return false
	}
	if len(a.Formats) != len(b.Formats) {
		return false
	}
	for i := range a.Formats {
		if a.Formats[i] != b.Formats[i] {
			return false
		}
	}
	return true
}
