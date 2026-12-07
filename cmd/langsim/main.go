package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"langswitch"
)

// langsim 运行“语言切换动画协调器”的全部边界场景，
// 将可核对的边界数据写入 artifacts/boundary-data.json。
func main() {
	results := langswitch.RunBoundaryScenarios()

	out := filepath.Join("artifacts", "boundary-data.json")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "mkdir:", err)
		os.Exit(1)
	}
	data, err := json.MarshalIndent(results, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "marshal:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(out, append(data, '\n'), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "write:", err)
		os.Exit(1)
	}

	failed := 0
	for _, r := range results {
		status := "PASS"
		if !r.Pass {
			status = "FAIL"
			failed++
		}
		fmt.Printf("[%s] %-16s displayed=%s saved=%s expect=%s\n",
			status, r.Name, r.Displayed, r.Saved, r.Expect)
	}
	fmt.Println("boundary data written to", out)
	if failed > 0 {
		os.Exit(1)
	}
}
