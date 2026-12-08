package main

import (
	"context"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"download-intent-confirmer/internal/app"
	"download-intent-confirmer/internal/mockapi"
)

func main() {
	addr := flag.String("addr", defaultAddr(), "监听地址，例如 127.0.0.1:8080（PORT 环境变量可覆盖）")
	webDir := flag.String("web", "web", "静态前端目录（含 index.html）")
	flag.Parse()

	listenAddr := normalizeAddr(*addr)
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatalf("监听 %s 失败: %v", listenAddr, err)
	}

	// The confirmer backend calls the Go mock API over real loopback HTTP so
	// every source request is recorded by the mock's request-source log.
	baseURL := "http://" + listener.Addr().String()
	mockStore := mockapi.NewStore()
	mockClient := mockapi.NewClient(baseURL)
	service := app.NewService(mockClient, mockStore)
	application := app.NewServer(service, *webDir)

	httpServer := &http.Server{
		Handler:           application.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("下载链接意图确认器已启动: %s （前端目录: %s）", baseURL, *webDir)
		log.Printf("确认器页面: %s/ ；Mock 来源日志: %s/mockapi/requests", baseURL, baseURL)
		if serveErr := httpServer.Serve(listener); serveErr != nil && serveErr != http.ErrServerClosed {
			serverErrors <- serveErr
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case serveErr := <-serverErrors:
		log.Fatalf("HTTP 服务异常: %v", serveErr)
	case <-ctx.Done():
		log.Println("收到退出信号，正在关闭服务…")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("优雅关闭失败: %v", err)
	}
	log.Println("服务已停止")
}

func defaultAddr() string {
	if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
		return port
	}
	return "127.0.0.1:8080"
}

func normalizeAddr(addr string) string {
	if strings.Contains(addr, ":") {
		return addr
	}
	return ":" + addr
}
