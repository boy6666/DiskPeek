package main

// App 是运行时共享状态:各盘扫描结果 + 规则引擎 + 会话配置。

import (
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type App struct {
	mu       sync.RWMutex
	results  map[string]*ScanResult // key = 规范化根路径(小写)
	scanners map[string]*scanner
	rules    *RuleEngine
	version  string
}

func newApp() *App {
	a := &App{
		results:  map[string]*ScanResult{},
		scanners: map[string]*scanner{},
		rules:    &RuleEngine{},
	}
	a.rules.loadRules()
	a.rules.UnknownThresh = unknownThreshDefault
	return a
}

// rootKey 规范化根:小写 + 末尾去分隔符。
func rootKey(p string) string {
	s := strings.TrimRight(strings.ToLower(p), "\\/")
	if len(s) == 2 && s[1] == ':' {
		return s + "\\"
	}
	return s
}

// rootForPath 找出包含该路径的最长前缀扫描根。
func (a *App) rootForPath(path string) (*ScanResult, string) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	p := strings.ToLower(filepath.Clean(path))
	var best *ScanResult
	var bestKey string
	var bestLen int
	for k, r := range a.results {
		kp := strings.ToLower(r.Root)
		if strings.HasPrefix(p, kp) && len(kp) > bestLen {
			best, bestKey, bestLen = r, k, len(kp)
		}
	}
	return best, bestKey
}

// findNode 在树中定位节点(目录或文件的父目录)。
func (a *App) findNode(path string) *Node {
	res, _ := a.rootForPath(path)
	if res == nil || res.Tree == nil {
		return nil
	}
	return findNodeIn(res.Tree, path)
}

func findNodeIn(n *Node, path string) *Node {
	if eqPath(n.Path, path) {
		return n
	}
	for _, c := range n.Children {
		if eqPath(c.Path, path) {
			return c
		}
	}
	// 子目录里继续找;先挑前缀命中的子项提速
	for _, c := range n.Children {
		if c.Link != "" || len(c.Children)+len(c.Files) == 0 {
			continue
		}
		if strings.HasPrefix(strings.ToLower(path), strings.ToLower(c.Path)+string(filepath.Separator)) {
			if r := findNodeIn(c, path); r != nil {
				return r
			}
		}
	}
	return nil
}

func eqPath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// findFileEntry 定位文件:返回其父目录 node 与文件项。path 不是文件时 ok=false。
func (a *App) findFileEntry(path string) (*Node, *FileEntry, bool) {
	res, _ := a.rootForPath(path)
	if res == nil || res.Tree == nil {
		return nil, nil, false
	}
	parent := findNodeIn(res.Tree, filepath.Dir(path))
	if parent == nil {
		return nil, nil, false
	}
	for i := range parent.Files {
		if eqPath(filepath.Join(parent.Path, parent.Files[i].Name), path) {
			return parent, &parent.Files[i], true
		}
	}
	return nil, nil, false
}

// fileHit 是在目录中的具体文件(带完整路径)。
type fileHit struct {
	Path  string
	Entry FileEntry
}

// collectFilesUnder 收集子树下全部文件(按 DFS),最多 limit 个。
func (a *App) collectFilesUnder(n *Node, limit int) []fileHit {
	out := make([]fileHit, 0, 64)
	var walk func(node *Node)
	walk = func(node *Node) {
		if limit > 0 && len(out) >= limit {
			return
		}
		for _, f := range node.Files {
			out = append(out, fileHit{Path: filepath.Join(node.Path, f.Name), Entry: f})
			if limit > 0 && len(out) >= limit {
				return
			}
		}
		for _, c := range node.Children {
			walk(c)
		}
	}
	walk(n)
	return out
}

// largestFiles 全盘(或子树)最大文件 top N。
func (a *App) largestFiles(top int, allRes []*ScanResult) []fileHit {
	out := []fileHit{}
	for _, res := range allRes {
		out = append(out, a.collectFilesUnder(res.Tree, 0)...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Entry.Size > out[j].Entry.Size })
	if len(out) > top {
		out = out[:top]
	}
	return out
}

// extsUnder 子树扩展名聚合。
func (a *App) extsUnder(n *Node) map[string]*ExtStat {
	m := map[string]*ExtStat{}
	var walk func(node *Node)
	walk = func(node *Node) {
		for _, f := range node.Files {
			es := m[f.Ext]
			if es == nil {
				es = &ExtStat{Ext: f.Ext}
				m[f.Ext] = es
			}
			es.Count++
			es.Size += f.Size
		}
		for _, c := range node.Children {
			walk(c)
		}
	}
	walk(n)
	return m
}

// largestDirs 子树最大目录 top N(不含叶子文件)。
func (a *App) largestDirs(allRes []*ScanResult, top int) []*Node {
	out := []*Node{}
	for _, res := range allRes {
		var walk func(node *Node)
		walk = func(node *Node) {
			out = append(out, node)
			for _, c := range node.Children {
				walk(c)
			}
		}
		walk(res.Tree)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	if len(out) > top {
		out = out[:top]
	}
	return out
}

// candidates 收集规则命中项(目录 + 文件),含 large-unknown 兜底。
func (a *App) candidates(limit int) []map[string]any {
	type cand struct {
		Path       string
		Name       string
		IsDir      bool
		Size       int64
		FileCount  int64
		Grade      string
		Reason     string
		RuleID     string
		Action     string
		Confidence int
		Stale      bool
	}
	var cs []cand
	for _, res := range a.snapshotResults() {
		var walk func(node *Node, inChat bool)
		walk = func(node *Node, inChat bool) {
			isChatHere := node.RuleID == "chat-data" && node.Grade == "orange"
			reportChat := isChatHere && !inChat
			if reportChat {
				cs = append(cs, cand{node.Path, node.Name, true, node.Size, node.FileCount,
					"orange", node.Reason, "chat-data", "inspect", 70, false})
			}
			// 大目录兜底:未命中规则、够大、非顶层
			if node.Grade == "" && node.Size >= a.rules.UnknownThresh &&
				node.DirCount > 0 && !depthExempt(node) {
				cs = append(cs, cand{node.Path, node.Name, true, node.Size, node.FileCount,
					"orange", "大目录,来源/性质需确认", "large-unknown", "inspect", 45, false})
			}
			// 目录规则命中(排除 chat-data 与 keep/red)
			if node.Grade != "" && node.RuleID != "chat-data" &&
				node.Action != "keep" && node.Action != "" {
				cs = append(cs, cand{node.Path, node.Name, true, node.Size, node.FileCount,
					node.Grade, node.Reason, node.RuleID, node.Action, 85, false})
			}
			// 文件命中(red 不在候选列表)
			for _, f := range node.Files {
				if f.Grade == "" || f.Grade == "red" {
					continue
				}
				cs = append(cs, cand{Path: filepath.Join(node.Path, f.Name), Name: f.Name,
					IsDir: false, Size: f.Size, FileCount: 1, Grade: f.Grade, Reason: f.Reason,
					RuleID: f.RuleID, Action: actionForGrade(f.Grade), Confidence: 80, Stale: f.Stale})
			}
			for _, c := range node.Children {
				walk(c, inChat || reportChat)
			}
		}
		if res.Tree != nil {
			walk(res.Tree, false)
		}
	}
	// 按严重度排:green<yellow<orange(red 通常不进列表,但保留误读)
	rank := map[string]int{"green": 0, "yellow": 1, "orange": 2, "red": 3}
	sort.SliceStable(cs, func(i, j int) bool {
		ri, rj := rank[cs[i].Grade], rank[cs[j].Grade]
		if ri != rj {
			return ri < rj
		}
		return cs[i].Size > cs[j].Size
	})
	if len(cs) > limit {
		cs = cs[:limit]
	}
	out := make([]map[string]any, 0, len(cs))
	for _, c := range cs {
		out = append(out, map[string]any{
			"path": c.Path, "name": c.Name, "isDir": c.IsDir,
			"size": c.Size, "fileCount": c.FileCount, "grade": c.Grade,
			"reason": c.Reason, "ruleId": c.RuleID, "action": c.Action,
			"confidence": c.Confidence, "stale": c.Stale,
		})
	}
	return out
}

// depthExempt 避免把 `C:\`、`C:\Users` 这类"必现大目录"也塞进 unknown(仅 root 子层太宽泛,交给目录表)。
func depthExempt(node *Node) bool {
	d := strings.Count(node.Path, "\\")
	return d <= 1
}

func actionForGrade(g string) string {
	switch g {
	case "green", "yellow":
		return "delete"
	case "orange":
		return "relocate"
	default:
		return "inspect"
	}
}

func (a *App) snapshotResults() []*ScanResult {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]*ScanResult, 0, len(a.results))
	for _, r := range a.results {
		out = append(out, r)
	}
	return out
}

// removeResult 清掉某根的扫描(重新扫描前)。
func (a *App) removeResult(key string) {
	a.mu.Lock()
	delete(a.results, key)
	delete(a.scanners, key)
	a.mu.Unlock()
}

// sortSliceBySize 供 ai.go 用(对 fileHit 按 Size 降序)。
func sortSliceBySize(in []fileHit) {
	sort.Slice(in, func(i, j int) bool { return in[i].Entry.Size > in[j].Entry.Size })
}

type countPair struct {
	e string
	n int64
}

func sortByCount(pairs []countPair) {
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].n > pairs[j].n })
}
