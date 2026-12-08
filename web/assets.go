// Package web 把前端资源编译进服务二进制，静态文件根就是本目录。
package web

import "embed"

// Files 包含页面、样式与前端脚本；embed 路径相对本文件所在目录。
//
//go:embed index.html styles.css js
var Files embed.FS
