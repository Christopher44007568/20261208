package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"fpdebug/internal/server"
	"fpdebug/internal/sim"
	"fpdebug/internal/store"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "serve":
		runServe(os.Args[2:])
	case "sim":
		runSim(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Println(`fpdebug - 焦点路径调试响应服务

用法:
  fpdebug serve [-addr :8080] [-web ./web]
  fpdebug sim   [-out artifacts/focus-debug-report.json]

端点:
  POST /api/focus/analyze   每个并发请求生成独立响应并记录
  GET  /api/focus/replay    按 recordId/requestId 字节级回放
  GET  /api/focus/records   列出独立响应记录
  POST /api/focus/diff      比较两份响应，差异全部可回溯到源`)
}

func runServe(args []string) {
	flags := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := flags.String("addr", envOr("FPDEBUG_ADDR", ":8080"), "HTTP 监听地址")
	webDir := flags.String("web", envOr("FPDEBUG_WEB", "./web"), "静态页面目录")
	_ = flags.Parse(args)

	records := store.New()
	handler := server.New(records, *webDir)
	log.Printf("fpdebug 服务启动: http://localhost%s （静态目录 %s）", *addr, *webDir)
	if err := http.ListenAndServe(*addr, handler.Handler()); err != nil {
		log.Fatal(err)
	}
}

func runSim(args []string) {
	flags := flag.NewFlagSet("sim", flag.ExitOnError)
	out := flags.String("out", "artifacts/focus-debug-report.json", "报告输出路径")
	_ = flags.Parse(args)

	harness := sim.NewHarness()
	defer harness.Close()
	report := harness.Run()

	if err := os.MkdirAll(dirOf(*out), 0o755); err != nil {
		log.Fatal(err)
	}
	body, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, body, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("模拟完成: %d 项检查通过=%d 失败=%d\n",
		report.Summary.TotalChecks, report.Summary.PassedChecks, report.Summary.FailedChecks)
	fmt.Printf("并发: %d 请求 / %d 独立记录 / 回放一致 %d；压力 %d 请求失败 %d\n",
		report.Concurrency.ScenarioRequests, report.Concurrency.UniqueRecords,
		report.Concurrency.ReplayExact, report.Stress.Requests, report.Stress.Failed)
	fmt.Printf("报告已写入 %s\n", *out)
	if !report.Summary.OK {
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func dirOf(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[:i]
		}
	}
	return "."
}
