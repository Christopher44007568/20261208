// Package versioncmp compares version-like strings by their numeric
// segments (for example "test-endpoint-v3" vs "test-endpoint-v2").
package versioncmp

import (
	"regexp"
	"strconv"
	"strings"
)

var digitRun = regexp.MustCompile(`\d+`)

// Numbers extracts all numeric runs as integers. Non-numeric prefixes such as
// "test-endpoint-v" are ignored; "v2" and "2" both yield [2].
func Numbers(v string) []int {
	parts := digitRun.FindAllString(v, -1)
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err == nil {
			out = append(out, n)
		}
	}
	return out
}

// Compare returns -1 when a is older than b, 0 when equal, 1 when newer.
// Numeric segments are compared first; ties fall back to case-insensitive
// lexical comparison of the raw strings.
func Compare(a, b string) int {
	an, bn := Numbers(a), Numbers(b)
	n := len(an)
	if len(bn) > n {
		n = len(bn)
	}
	for i := 0; i < n; i++ {
		var av, bv int
		if i < len(an) {
			av = an[i]
		}
		if i < len(bn) {
			bv = bn[i]
		}
		if av < bv {
			return -1
		}
		if av > bv {
			return 1
		}
	}
	if strings.EqualFold(a, b) {
		return 0
	}
	if strings.ToLower(a) < strings.ToLower(b) {
		return -1
	}
	return 1
}

// Relation describes a relative to b: "older", "equal" or "newer".
func Relation(a, b string) string {
	switch Compare(a, b) {
	case -1:
		return "older"
	case 1:
		return "newer"
	default:
		return "equal"
	}
}

// CompareResult is the JSON body of the comparison endpoint.
type CompareResult struct {
	A        string `json:"a"`
	B        string `json:"b"`
	ANumbers []int  `json:"aNumbers"`
	BNumbers []int  `json:"bNumbers"`
	Compare  int    `json:"compare"` // -1 | 0 | 1
	Relation string `json:"relation"`
	Message  string `json:"message"`
}

// BuildCompare constructs a CompareResult with a Chinese explanation.
func BuildCompare(a, b string) CompareResult {
	cmp := Compare(a, b)
	rel := Relation(a, b)
	msg := map[string]string{
		"older": a + " 早于（旧于）" + b,
		"equal": a + " 与 " + b + " 版本相同",
		"newer": a + " 晚于（新于）" + b,
	}[rel]
	return CompareResult{A: a, B: b, ANumbers: Numbers(a), BNumbers: Numbers(b),
		Compare: cmp, Relation: rel, Message: msg}
}
