package main

// 扫描器:多线程递归并行遍历 NTFS 目录树(一期),构建内存聚合树。
// - 每目录一个子 goroutine,信号量限并发,避免 goroutine 爆炸
// - 不跟随 symlink/junction(防循环),记录 LinkTarget 供 UI 显示
// - 文件明细只按目录聚合,全盘查询(largest/candidates/search)用树 DFS 惰性完成
// - 规则分级在遍历时就地判定(文件 + 目录),节省二次遍历
// 性能参考:现代 SSD + 多线程,百万级文件分钟级。

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// FileEntry 是目录下的一个直接文件(值类型,减少指针开销)。
type FileEntry struct {
	Name   string
	Ext    string
	Size   int64
	Mtime  int64
	Grade  string
	RuleID string
	Reason string
	Stale  bool
}

// Node 是聚合树节点(目录)。
type Node struct {
	Path      string
	Name      string
	Size      int64
	FileCount int64
	DirCount  int64
	Mtime     int64
	Children  []*Node
	Files     []FileEntry
	Grade     string
	RuleID    string
	Reason    string
	Action    string
	Link      string // junction/symlink 目标
	// 内部:是否已排好序(children 按 size desc)
	sorted bool
}

// ExtStat 扩展名统计。
type ExtStat struct {
	Ext   string `json:"ext"`
	Count int64  `json:"count"`
	Size  int64  `json:"size"`
}

// ScanResult 一次扫描的产出。
type ScanResult struct {
	Root         string
	Tree         *Node
	Exts         map[string]*ExtStat
	ScannedBytes int64
	ScannedFiles int64
	Done         bool
	Error        string
	ElapsedMs    int64 // 扫描总耗时(供状态栏/缓存显示)
}

type scanner struct {
	rules  *RuleEngine
	concur int

	extMu    sync.Mutex
	exts     map[string]*ExtStat

	progressMu   sync.Mutex
	scannedBytes atomic.Int64
	scannedFiles atomic.Int64
	currentPath  atomic.Value // string
	canceled     atomic.Bool
	active       atomic.Bool
	totalBytes   atomic.Int64 // 估算总字节,用于进度条(暂不启用)
	startedAt    atomic.Int64 // unix nano,扫描启动时刻,用于 elapsed
}

// elapsed 返回扫描已耗时长;未开始/未记录时 0。
func (s *scanner) elapsed() time.Duration {
	st := s.startedAt.Load()
	if st == 0 {
		return 0
	}
	return time.Since(time.Unix(0, st))
}

func newScanner(re *RuleEngine) *scanner {
	s := &scanner{
		rules:  re,
		concur: runtime.NumCPU() * 2,
		exts:   make(map[string]*ExtStat),
	}
	if s.concur < 8 {
		s.concur = 8
	}
	if s.concur > 48 {
		s.concur = 48
	}
	s.currentPath.Store("")
	return s
}

// scan 扫描一个根目录,返回结果树。可被取消。
func (s *scanner) scan(root string) (*ScanResult, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	sig := make(chan struct{}, s.concur)
	result := &ScanResult{
		Root: rootAbs,
		Tree: &Node{Path: rootAbs, Name: filepath.Base(filepath.Clean(rootAbs))},
		Exts: s.exts,
	}
	var wg sync.WaitGroup
	if err := s.walkDir(result.Tree, sig, &wg, 0); err != nil {
		// 根目录都列不出来(<ReadDir 失败>)时,整个扫描毫无产出
		// —— 必须把错误写进结果,否则 UI 会显示"成功扫完 0 文件",像"没反应"。
		result.Error = "无法读取根目录 " + rootAbs + ": " + err.Error()
	}
	wg.Wait()

	if err := s.collectRootStats(result.Tree, result); err != nil {
		result.Error = err.Error()
	}
	result.Done = !s.canceled.Load()
	result.ScannedBytes = s.scannedBytes.Load()
	result.ScannedFiles = s.scannedFiles.Load()
	result.ElapsedMs = s.elapsed().Milliseconds()
	if s.canceled.Load() {
		result.Error = "canceled"
	}
	sortNodeChildren(result.Tree)
	return result, nil
}

// readDirBounded 带信号量读一个目录:槽必须盖住 os.ReadDir 本身,
// 否则每个阻塞的系统调用独占一个 OS 线程,几十万子目录会打爆线程
// (runtime: program exceeds 10000-thread limit / fatal error: thread exhaustion)。
// 槽只覆盖"读这一目录"这个有界操作,读完立即还槽,再 spawn/join 子树 ——
// 父子都在等槽时不会互相阻塞(一个槽必然被一个正在进行的读占用,且读一定会结束),无死锁。
func (s *scanner) readDirBounded(path string, sig chan struct{}) ([]os.DirEntry, error) {
	sig <- struct{}{} // 借槽
	defer func() { <-sig }() // 还槽
	return os.ReadDir(path)
}

// walkDir 扫描单个目录;子目录并行。并发上限限制"同时在读目录"的数(readDirBounded)。
func (s *scanner) walkDir(node *Node, sig chan struct{}, wg *sync.WaitGroup, depth int) error {
	pathNorm := normalizeGlobPath(node.Path)
	entries, err := s.readDirBounded(node.Path, sig)
	if err != nil {
		// 子目录读不出是常态(权限),静默跳过;只有根目录读到不了才上报
		if depth == 0 {
			return err
		}
		return nil
	}
	var childWG sync.WaitGroup
	var childMu sync.Mutex
	collect := func(child *Node) {
		childMu.Lock()
		node.Children = append(node.Children, child)
		childMu.Unlock()
	}
	for _, e := range entries {
		if s.canceled.Load() {
			return nil
		}
		name := e.Name()
		full := filepath.Join(node.Path, name)
		s.currentPath.Store(full)

		if e.IsDir() {
			// junction/symlink 检测:不跟随(防循环),记录目标
			if info, err := os.Lstat(full); err == nil &&
				info.Mode()&fs.ModeSymlink != 0 {
				if target, err := filepath.EvalSymlinks(full); err == nil {
					child := &Node{Path: full, Name: name, Link: target,
						Mtime: info.ModTime().Unix()}
					childMu.Lock()
					node.Children = append(node.Children, child)
					childMu.Unlock()
					node.DirCount++
				}
				continue
			}
			wg.Add(1)
			childWG.Add(1)
			go func() {
				defer func() {
					wg.Done()
					childWG.Done()
				}()
				child := &Node{Path: full, Name: name}
				s.walkDir(child, sig, wg, depth+1)
				collect(child)
			}()
		} else {
			s.addFile(node, full, name, &childMu)
		}
	}
	childWG.Wait()

	// 聚合子节点尺寸/文件数
	node.FileCount = int64(len(node.Files))
	var totalSize int64
	var latest int64 = node.Mtime
	for _, f := range node.Files {
		totalSize += f.Size
		if f.Mtime > latest {
			latest = f.Mtime
		}
	}
	var subCount, subDirs int64
	for _, c := range node.Children {
		if c.Link != "" {
			subDirs++
			date := c.Mtime
			if date > latest {
				latest = date
			}
			continue
		}
		totalSize += c.Size
		subCount += c.FileCount
		subDirs += c.DirCount + 1
		if c.Mtime > latest {
			latest = c.Mtime
		}
	}
	node.FileCount += subCount
	node.DirCount += subDirs
	node.Size = totalSize
	node.Mtime = latest

	// 目录级规则
	if h, ok := s.rules.classify(pathNorm, node.Name, true, node.Size, node.Mtime); ok {
		node.Grade, node.RuleID, node.Reason, node.Action = h.Grade, h.RuleID, h.Reason, h.Action
	}
	return nil
}

// addFile 处理一个普通文件:计数 + ext 统计 + 规则分级。
func (s *scanner) addFile(node *Node, full, name string, mu *sync.Mutex) {
	info, err := os.Lstat(full)
	if err != nil {
		return
	}
	size := info.Size()
	mt := info.ModTime().Unix()
	ext := strings.ToLower(filepath.Ext(name))
	if len(ext) > 0 && ext[0] == '.' {
		ext = ext[1:]
	}

	fe := FileEntry{Name: name, Ext: ext, Size: size, Mtime: mt}
	pathNorm := normalizeGlobPath(full)
	if h, ok := s.rules.classify(pathNorm, name, false, size, mt); ok {
		fe.Grade, fe.RuleID, fe.Reason, fe.Stale = h.Grade, h.RuleID, h.Reason, h.Stale
	}

	mu.Lock()
	node.Files = append(node.Files, fe)
	mu.Unlock()

	s.scannedBytes.Add(size)
	s.scannedFiles.Add(1)

	s.extMu.Lock()
	es := s.exts[ext]
	if es == nil {
		es = &ExtStat{Ext: ext}
		s.exts[ext] = es
	}
	es.Count++
	es.Size += size
	s.extMu.Unlock()
}

// collectRootStats 计算总量(供 /api/scan/status)。
func (s *scanner) collectRootStats(root *Node, res *ScanResult) error {
	res.ScannedBytes = root.Size
	res.ScannedFiles = root.FileCount
	return nil
}

// sortNodeChildren 排序 + 截断到 max,多余合并 __other__(保持总量正确)。
// max<=0 表示全量。
func sortNodeChildren(n *Node) {
	if n == nil {
		return
	}
	if !n.sorted {
		sort.SliceStable(n.Children, func(i, j int) bool {
			return n.Children[i].Size > n.Children[j].Size
		})
		n.sorted = true
	}
}

// collapse 截断子节点列出数量,其余合并为 __other__ 叶子节点。递归应用。
func collapse(n *Node, max int) {
	if n == nil || max <= 0 {
		return
	}
	if len(n.Children) > max {
		var keep int64
		other := &Node{Name: "__other__", Path: n.Path + "\\__other__"}
		for _, c := range n.Children[max:] {
			keep += c.Size
			other.FileCount += c.FileCount
			other.DirCount += c.DirCount
		}
		n.Children = n.Children[:max]
		n.Children = append(n.Children, other)
		// 重建 sort 之后本目录已排好;__other__ 放最后即可
	}
	for _, c := range n.Children {
		if c.Name != "__other__" {
			collapse(c, max)
		}
	}
}

// discardFiles 递归丢弃文件明细以省内存(需配合设置缓存时用)。
func (n *Node) discardFiles() {
	n.Files = nil
	for _, c := range n.Children {
		c.discardFiles()
	}
}
