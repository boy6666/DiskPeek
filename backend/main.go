package main

// DiskPeek 本地磁盘可视化工具 — 单 exe 服务。
// 使用:双击 DiskPeek.exe,自动打开 http://127.0.0.1:18788
// 关闭方式:关闭命令行窗口即停服(进程干净退出,无托盘无自启)。

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

//go:embed web/build
var staticFS embed.FS

func main() {
	port := flag.Int("port", 18788, "监听端口")
	noBrowser := flag.Bool("no-browser", false, "不自动打开浏览器")
	flag.Parse()

	addr := fmt.Sprintf("127.0.0.1:%d", *port)

	mux := http.NewServeMux()
	// API 路由
	mux.HandleFunc("/api/disks", withMiddleware(handleDisks))
	mux.HandleFunc("/api/scan", withMiddleware(handleScan))
	mux.HandleFunc("/api/scan/status", withMiddleware(handleScanStatus))
	mux.HandleFunc("/api/scan/cancel", withMiddleware(handleScanCancel))
	mux.HandleFunc("/api/tree", withMiddleware(handleTree))
	mux.HandleFunc("/api/files", withMiddleware(handleFiles))
	mux.HandleFunc("/api/largest", withMiddleware(handleLargest))
	mux.HandleFunc("/api/candidates", withMiddleware(handleCandidates))
	mux.HandleFunc("/api/largestDirs", withMiddleware(handleLargestDirs))
	mux.HandleFunc("/api/extensions", withMiddleware(handleExtensions))
	mux.HandleFunc("/api/search", withMiddleware(handleSearch))
	mux.HandleFunc("/api/fileinfo", withMiddleware(handleFileInfo))
	mux.HandleFunc("/api/commands", withMiddleware(handleCommands))
	mux.HandleFunc("/api/ai/analyze", withMiddleware(handleAIAnalyze))
	mux.HandleFunc("/api/settings", withMiddleware(methodHandle(handleSettingsGet, handleSettingsPut)))
	mux.HandleFunc("/api/rules", withMiddleware(methodHandle(handleRulesGet, handleRulesPut)))

	// 静态前端(SPA fallback)
	mux.Handle("/", staticHandler())

	url := "http://127.0.0.1:" + fmt.Sprint(*port) + "/"
	fmt.Printf("DiskPeek 服务已启动: %s\n", url)
	fmt.Println("关闭方式:关闭此窗口(停服);或 Ctrl+C。")
	ensureDataDir()

	if !*noBrowser {
		go func() {
			time.Sleep(300 * time.Millisecond)
			_ = openBrowser(url)
		}()
	}

	server := &http.Server{Addr: addr, Handler: mux}
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintln(os.Stderr, "启动失败:", err)
		os.Exit(1)
	}
}

func methodHandle(get, put http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			get(w, r)
		case http.MethodPut:
			put(w, r)
		default:
			writeErr(w, http.StatusMethodNotAllowed, "不支持的方法")
		}
	}
}

// staticHandler 服务嵌入的前端构建产物;非 /api 且文件不存在时回退 index.html。
func staticHandler() http.Handler {
	sub, err := fs.Sub(staticFS, "web/build")
	if err != nil {
		panic("前端未构建:请先 npm run build(cd frontend)" + err.Error())
	}
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if strings.HasPrefix(p, "/api/") {
			http.NotFound(w, r)
			return
		}
		if p == "/" {
			p = "/index.html"
		}
		if _, err := fs.Stat(sub, strings.TrimPrefix(p, "/")); err != nil {
			// SPA fallback
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	})
}

// openBrowser 打开系统默认浏览器(Win10/11 用 start)。
func openBrowser(url string) error {
	return exec.Command("cmd", "/c", "start", "", url).Start()
}
