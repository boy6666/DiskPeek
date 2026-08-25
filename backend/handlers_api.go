package main

// 全部 /api/* HTTP handler。铁律:任何接口只生成/返回建议,绝不执行删除/迁移。

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

var app = newApp()

const unknownThreshDefault int64 = 1 << 30 // large-unknown 兜底阈值 1GB

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSONStatus(w, code, map[string]string{"error": msg})
}

// middleware:gzip 压缩 + CORS + 简单日志。
func withMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			defer gz.Close()
			next(gzipWriter{W: gz, R: w}, r)
			return
		}
		next(w, r)
	}
}

type gzipWriter struct {
	W *gzip.Writer
	R http.ResponseWriter
}

func (g gzipWriter) Header() http.Header         { return g.R.Header() }
func (g gzipWriter) Write(b []byte) (int, error) { return g.W.Write(b) }
func (g gzipWriter) WriteHeader(c int)           { g.R.WriteHeader(c) }

// writeErrT:写入错误码应先写 header;修正 writeErr:
func writeJSONStatus(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func decodeJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	return dec.Decode(v)
}

// ---------- GET /api/disks ----------
func handleDisks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"disks": listDisks()})
}

// ---------- POST /api/scan ----------
func handleScan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
	}
	if err := decodeJSON(r, &req); err != nil && err != io.EOF {
		writeErr(w, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}
	paths := req.Paths
	if len(paths) == 0 {
		for _, d := range listDisks() {
			paths = append(paths, d.Letter+"\\")
		}
	}
	started := []string{}
	for _, p := range paths {
		root := absRoot(p)
		key := rootKey(root)
		// 取消旧的
		app.mu.Lock()
		if sc, ok := app.scanners[key]; ok {
			sc.canceled.Store(true)
		}
		delete(app.results, key)
		app.mu.Unlock()

		sc := newScanner(app.rules)
		sc.canceled.Store(false)
		sc.startedAt.Store(time.Now().UnixNano())
		app.mu.Lock()
		app.scanners[key] = sc
		app.mu.Unlock()
		started = append(started, root)

		go func(root, key string, sc *scanner) {
			sc.active.Store(true)
			res, err := sc.scan(root)
			sc.active.Store(false)
			if err != nil && res == nil {
				res = &ScanResult{Root: root, Done: true, Error: err.Error()}
			}
			// 只允许"当前最新 scanner"写结果;否则旧扫描(被重扫取代)的 canceled 结果会覆盖新结果
			app.mu.Lock()
			if app.scanners[key] == sc {
				app.results[key] = res
			}
			app.mu.Unlock()
			// 快照(可选)
			if loadSettings().Cache.Enabled && res.Tree != nil && res.Error == "" {
				go func() {
					if err := saveSnapshot(root, res.Tree); err != nil {
						fmt.Println("snapshot:", err)
					}
				}()
			}
		}(root, key, sc)
	}
	writeJSON(w, map[string]any{"ok": true, "started": started})
}

func absRoot(p string) string {
	if len(p) == 2 && p[1] == ':' {
		return p + "\\"
	}
	a, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	return a
}

// ---------- GET /api/scan/status ----------
func handleScanStatus(w http.ResponseWriter, r *http.Request) {
	app.mu.RLock()
	roots := make([]map[string]any, 0, len(app.scanners)+len(app.results))
	keys := map[string]bool{}
	for k := range app.scanners {
		keys[k] = true
	}
	for k := range app.results {
		keys[k] = true
	}
	var totalBytes, totalFiles int64
	running := false
	phase := "done"
	var topElapsed int64
	for k := range keys {
		entry := map[string]any{"root": k, "running": false, "done": false}
		sc, hasSc := app.scanners[k]
		res, hasRes := app.results[k]
		// 扫描进行中:读 scanner 实时计数器(此前只读上次快照,导致前端进度不动)
		if hasSc && sc.active.Load() {
			sb, sf := sc.scannedBytes.Load(), sc.scannedFiles.Load()
			entry["running"] = true
			entry["phase"] = "walk"
			entry["currentPath"] = sc.currentPath.Load()
			entry["scannedBytes"] = sb
			entry["scannedFiles"] = sf
			entry["elapsedMs"] = sc.elapsed().Milliseconds()
			running = true
			phase = "walk"
			if topElapsed == 0 {
				topElapsed = entry["elapsedMs"].(int64)
			}
			totalBytes += sb
			totalFiles += sf
		} else if hasRes && res.Tree != nil {
			// 扫描结束:用结果快照
			entry["scannedBytes"] = res.ScannedBytes
			entry["scannedFiles"] = res.ScannedFiles
			if res.Done {
				entry["done"] = true
			}
			if res.Error != "" {
				entry["error"] = res.Error
			}
			if res.ElapsedMs > 0 {
				entry["elapsedMs"] = res.ElapsedMs
			}
			if topElapsed == 0 {
				topElapsed = res.ElapsedMs
			}
			totalBytes += res.ScannedBytes
			totalFiles += res.ScannedFiles
		}
		roots = append(roots, entry)
	}
	app.mu.RUnlock()
	sort.Slice(roots, func(i, j int) bool { return roots[i]["root"].(string) < roots[j]["root"].(string) })
	writeJSON(w, map[string]any{
		"running":      running,
		"phase":        phase,
		"elapsedMs":    topElapsed,
		"roots":        roots,
		"scannedBytes": totalBytes,
		"scannedFiles": totalFiles,
	})
}

// ---------- POST /api/scan/cancel ----------
func handleScanCancel(w http.ResponseWriter, r *http.Request) {
	app.mu.RLock()
	sns := make([]*scanner, 0, len(app.scanners))
	for _, sc := range app.scanners {
		sns = append(sns, sc)
	}
	app.mu.RUnlock()
	for _, sc := range sns {
		sc.canceled.Store(true)
	}
	writeJSON(w, map[string]any{"ok": true})
}

// ---------- GET /api/tree ----------
func handleTree(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	path := q.Get("path")
	maxChildren := atoiDef(q.Get("maxChildren"), 200)
	node := app.findNode(path)
	if node == nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]string{"error": "路径不存在或未扫描: " + path})
		return
	}
	t := treeToJSON(node, maxChildren)
	writeJSON(w, t)
}

func treeToJSON(n *Node, maxChildren int) map[string]any {
	m := map[string]any{
		"path": n.Path, "name": n.Name, "size": n.Size,
		"fileCount": n.FileCount, "dirCount": n.DirCount,
		"grade": n.Grade, "ruleId": n.RuleID, "reason": n.Reason,
		"action": n.Action, "link": n.Link, "mtime": n.Mtime,
	}
	if len(n.Children) == 0 {
		return m
	}
	cs := n.Children
	var other *Node
	if maxChildren > 0 && len(cs) > maxChildren {
		other = &Node{Path: n.Path + "\\__other__", Name: "__other__"}
		for _, c := range cs[maxChildren:] {
			other.Size += c.Size
			other.FileCount += c.FileCount
			other.DirCount += c.DirCount
		}
		cs = cs[:maxChildren]
	}
	children := make([]map[string]any, 0, len(cs)+1)
	for _, c := range cs {
		children = append(children, treeToJSON(c, maxChildren))
	}
	if other != nil {
		children = append(children, map[string]any{
			"path": other.Path, "name": "__other__", "size": other.Size,
			"fileCount": other.FileCount, "dirCount": other.DirCount,
		})
	}
	m["children"] = children
	return m
}

// ---------- GET /api/files ----------
func handleFiles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	path := q.Get("path")
	sortBy := q.Get("sort")
	limit := atoiDef(q.Get("limit"), 1000)
	node := app.findNode(path)
	if node == nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]string{"error": "路径不存在或未扫描"})
		return
	}
	files := make([]map[string]any, 0, len(node.Files))
	for _, f := range node.Files {
		files = append(files, map[string]any{
			"path": filepath.Join(node.Path, f.Name), "name": f.Name,
			"size": f.Size, "mtime": f.Mtime, "ext": f.Ext,
			"grade": f.Grade, "ruleId": f.RuleID, "reason": f.Reason, "stale": f.Stale,
		})
	}
	if sortBy == "name" {
		sort.Slice(files, func(i, j int) bool { return files[i]["name"].(string) < files[j]["name"].(string) })
	} else {
		sort.Slice(files, func(i, j int) bool { return files[i]["size"].(int64) > files[j]["size"].(int64) })
	}
	if limit > 0 && len(files) > limit {
		files = files[:limit]
	}
	writeJSON(w, map[string]any{"path": node.Path, "files": files})
}

// ---------- GET /api/largest ----------
func handleLargest(w http.ResponseWriter, r *http.Request) {
	limit := atoiDef(r.URL.Query().Get("limit"), 100)
	hits := app.largestFiles(limit, app.snapshotResults())
	files := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		files = append(files, map[string]any{
			"path": h.Path, "name": h.Entry.Name, "size": h.Entry.Size,
			"mtime": h.Entry.Mtime, "ext": h.Entry.Ext,
		})
	}
	writeJSON(w, map[string]any{"files": files})
}

// ---------- GET /api/candidates ----------
func handleCandidates(w http.ResponseWriter, r *http.Request) {
	limit := atoiDef(r.URL.Query().Get("limit"), 300)
	writeJSON(w, map[string]any{"candidates": app.candidates(limit)})
}

// ---------- GET /api/largestDirs ----------
func handleLargestDirs(w http.ResponseWriter, r *http.Request) {
	limit := atoiDef(r.URL.Query().Get("limit"), 50)
	nodes := app.largestDirs(app.snapshotResults(), limit)
	dirs := make([]map[string]any, 0, len(nodes))
	for _, n := range nodes {
		dirs = append(dirs, map[string]any{
			"path": n.Path, "name": n.Name, "size": n.Size,
			"fileCount": n.FileCount, "dirCount": n.DirCount,
			"grade": n.Grade, "ruleId": n.RuleID,
		})
	}
	writeJSON(w, map[string]any{"dirs": dirs})
}

// ---------- GET /api/extensions ----------
func handleExtensions(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	node := app.findNode(path)
	if node == nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]string{"error": "路径不存在或未扫描"})
		return
	}
	exts := app.extsUnder(node)
	list := make([]map[string]any, 0, len(exts))
	for e, s := range exts {
		list = append(list, map[string]any{"ext": e, "count": s.Count, "size": s.Size})
	}
	sort.Slice(list, func(i, j int) bool { return list[i]["size"].(int64) > list[j]["size"].(int64) })
	var total int64
	for _, s := range exts {
		total += s.Size
	}
	writeJSON(w, map[string]any{"exts": list, "totalSize": total})
}

// ---------- POST /api/search ----------
func handleSearch(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query string `json:"query"`
		Path  string `json:"path"`
	}
	if err := decodeJSON(r, &req); err != nil || strings.TrimSpace(req.Query) == "" {
		writeErr(w, http.StatusBadRequest, "query 必填")
		return
	}
	q := strings.ToLower(strings.TrimSpace(req.Query))
	limit := 100
	hits := []map[string]any{}
	var walk func(n *Node)
	visited := map[string]bool{}
	walk = func(n *Node) {
		if len(hits) >= limit {
			return
		}
		for _, f := range n.Files {
			if strings.Contains(strings.ToLower(f.Name), q) {
				hits = append(hits, map[string]any{
					"path": filepath.Join(n.Path, f.Name), "name": f.Name,
					"size": f.Size, "mtime": f.Mtime, "ext": f.Ext,
					"grade": f.Grade, "ruleId": f.RuleID,
				})
				if len(hits) >= limit {
					return
				}
			}
		}
		for _, c := range n.Children {
			if c.Link != "" {
				// 不深入 junction,避免重复
				continue
			}
			key := strings.ToLower(c.Path)
			if visited[key] {
				continue
			}
			visited[key] = true
			walk(c)
		}
	}
	if req.Path != "" {
		if n := app.findNode(req.Path); n != nil {
			walk(n)
		}
	} else {
		for _, res := range app.snapshotResults() {
			if res.Tree != nil && !visited[strings.ToLower(res.Root)] {
				visited[strings.ToLower(res.Root)] = true
				walk(res.Tree)
			}
		}
	}
	// 契约:搜索返回 /api/files 相同结构 {path, files},前端按 data.files 读取
	writeJSON(w, map[string]any{"path": req.Path, "files": hits, "query": req.Query})
}

// ---------- GET /api/fileinfo ----------
func handleFileInfo(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if path == "" {
		writeErr(w, http.StatusBadRequest, "path 必填")
		return
	}
	// 先尝试文件定位
	if parent, f, ok := app.findFileEntry(path); ok {
		writeJSON(w, map[string]any{
			"path": path, "name": f.Name, "isDir": false,
			"size": f.Size, "fileCount": 1, "mtime": f.Mtime, "ext": f.Ext,
			"grade": f.Grade, "ruleId": f.RuleID, "reason": f.Reason, "stale": f.Stale,
			"link": parent.Link,
		})
		return
	}
	node := app.findNode(path)
	if node == nil {
		writeJSONStatus(w, http.StatusNotFound, map[string]string{"error": "未在扫描结果中找到 " + path})
		return
	}
	writeJSON(w, map[string]any{
		"path": path, "name": filepath.Base(path), "isDir": true,
		"size": node.Size, "fileCount": node.FileCount, "mtime": node.Mtime,
		"grade": node.Grade, "ruleId": node.RuleID, "reason": node.Reason,
		"action": node.Action, "link": node.Link,
	})
}

// ---------- POST /api/ai/analyze ----------
func handleAIAnalyze(w http.ResponseWriter, r *http.Request) {
	if !app.aiEnabled() {
		writeJSONStatus(w, http.StatusBadRequest, map[string]string{
			"error": "AI 未启用:请到「设置 → AI 配置」填写 API 地址/密钥并开启",
		})
		return
	}
	var req struct {
		Path       string `json:"path"`
		PromptHint string `json:"promptHint"`
	}
	if err := decodeJSON(r, &req); err != nil || req.Path == "" {
		writeErr(w, http.StatusBadRequest, "path 必填")
		return
	}
	res, err := app.analyzeDir(req.Path)
	if err != nil {
		writeJSONStatus(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]any{
		"ok": true, "path": req.Path, "model": loadSettings().AI.Model, "result": res,
	})
}

// ---------- GET/PUT /api/settings ----------
func handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, loadSettings())
}

func handleSettingsPut(w http.ResponseWriter, r *http.Request) {
	var s Settings
	if err := decodeJSON(r, &s); err != nil {
		writeErr(w, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}
	if err := saveSettings(s); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// ---------- GET/PUT /api/rules ----------
func handleRulesGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"rules": app.rules.rawRules()})
}

func handleRulesPut(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Rules []Rule `json:"rules"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "参数错误: "+err.Error())
		return
	}
	if len(req.Rules) == 0 {
		writeErr(w, http.StatusBadRequest, "规则列表不能为空")
		return
	}
	if err := app.rules.saveRules(req.Rules); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	app.rules.setRules(req.Rules)
	// 重新分级现有数据
	for _, res := range app.snapshotResults() {
		if res.Tree != nil {
			reclassify(app.rules, res.Tree)
		}
	}
	writeJSON(w, map[string]any{"ok": true, "count": len(req.Rules)})
}

// ---------- 工具 ----------
func atoiDef(s string, def int) int {
	if s == "" {
		return def
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return def
		}
		n = n*10 + int(c-'0')
	}
	return n
}
