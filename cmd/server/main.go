// Command server 是页面状态快照对比模块的本地联调响应服务：
// 提供静态前端、固定测试响应、版本守卫与可取消的对比任务 API。
package main

import (
	"context"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"snapcmp/internal/snapcmp"
	webassets "snapcmp/web"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := flag.String("addr", envOr("ADDR", "127.0.0.1:18044"), "HTTP 监听地址，也可用 ADDR 环境变量")
	webDir := flag.String("web", envOr("WEB_DIR", ""), "前端静态目录；留空使用编译进二进制的 web/")
	flag.Parse()

	webFS, err := resolveWebFS(*webDir)
	if err != nil {
		log.Fatalf("加载前端资源失败: %v", err)
	}

	svc := snapcmp.NewService()
	handler := snapcmp.NewRouter(svc, webFS)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		log.Printf("页面状态快照对比服务已启动：http://%s", *addr)
		log.Printf("健康检查：http://%s/api/healthz", *addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP 服务失败: %v", err)
		}
	}()

	<-stop
	log.Printf("收到退出信号，正在关闭服务…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("优雅关闭失败: %v", err)
		_ = srv.Close()
	}
	log.Printf("服务已停止")
}

// resolveWebFS 优先使用磁盘上的 WEB_DIR（方便前端联调），否则用嵌入资源。
func resolveWebFS(dir string) (fs.FS, error) {
	if dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return os.DirFS(dir), nil
		}
		log.Printf("WEB_DIR=%s 不存在，改用嵌入的 web 资源", dir)
	}
	return webassets.Files, nil
}
