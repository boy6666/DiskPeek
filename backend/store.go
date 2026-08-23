package main

// 持久化:设置(settings.json,含规则外的一切)+ 扫描快照(SQLite 慢往,可选开关)。
// - settings.json:AI 配置/UI 偏好/缓存开关。apiKey 明文存本机(离线工具,无网络暴露)。
// - 快照表 snap_files:每文件一行,供跨启动快速加载 /api/files 明细。
// 快照仅在扫描完成且 cache.enabled 时写入;加载时重建内存树并按最新规则重新分级。

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

type Settings struct {
	AI    AISettings    `json:"ai"`
	Cache CacheSettings `json:"cache"`
	UI    UISettings    `json:"ui"`
}

type AISettings struct {
	Enabled bool   `json:"enabled"`
	BaseURL string `json:"baseUrl"`
	APIKey  string `json:"apiKey"`
	Model   string `json:"model"`
}

type CacheSettings struct {
	Enabled bool `json:"enabled"`
}

type UISettings struct {
	DefaultRoot string `json:"defaultRoot"`
	Theme       string `json:"theme"`
	Language    string `json:"language"`
}

func defaultSettings() Settings {
	return Settings{
		AI:    AISettings{Enabled: false, BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-chat"},
		Cache: CacheSettings{Enabled: true},
		UI:    UISettings{DefaultRoot: "C:\\", Theme: "dark", Language: "zh"},
	}
}

func loadSettings() Settings {
	s := defaultSettings()
	b, err := os.ReadFile(dataDir("settings.json"))
	if err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

func saveSettings(s Settings) error {
	// 不让空 apiKey 覆盖已存密钥
	if s.AI.APIKey == "" {
		cur := loadSettings()
		s.AI.APIKey = cur.AI.APIKey
	}
	b, _ := json.MarshalIndent(s, "", "  ")
	return os.WriteFile(dataDir("settings.json"), b, 0o600)
}

// ---------- SQLite 快照 ----------

var (
	dbOnce sync.Once
	dbConn *sql.DB
	dbErr  error
)

func getDB() (*sql.DB, error) {
	dbOnce.Do(func() {
		path := dataDir("diskpeek.db")
		conn, err := sql.Open("sqlite", path)
		if err != nil {
			dbErr = err
			return
		}
		conn.SetMaxOpenConns(1) // sqlite 单写者,锁体验更好
		if _, err := conn.Exec(`CREATE TABLE IF NOT EXISTS snap_files(
			root TEXT NOT NULL, dir TEXT NOT NULL, name TEXT NOT NULL,
			size INTEGER NOT NULL, mtime INTEGER NOT NULL, ext TEXT)`,
		); err != nil {
			dbErr = err
			return
		}
		if _, err := conn.Exec(`CREATE INDEX IF NOT EXISTS idx_snap_dir ON snap_files(root, dir)`); err != nil {
			dbErr = err
			return
		}
		dbConn = conn
	})
	return dbConn, dbErr
}

// saveSnapshot 遍历树写全部文件明细到 SQLite(批量事务)。
func saveSnapshot(root string, n *Node) error {
	conn, err := getDB()
	if err != nil {
		return err
	}
	if _, err := conn.Exec(`DELETE FROM snap_files WHERE root=?`, root); err != nil {
		return err
	}
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	stmt, err := tx.Prepare(`INSERT INTO snap_files(root,dir,name,size,mtime,ext) VALUES(?,?,?,?,?,?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	var walk func(node *Node) error
	walk = func(node *Node) error {
		dir := node.Path
		for _, f := range node.Files {
			if _, err := stmt.Exec(root, dir, f.Name, f.Size, f.Mtime, f.Ext); err != nil {
				return err
			}
		}
		for _, c := range node.Children {
			if c.Link != "" {
				continue
			}
			if err := walk(c); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(n); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// loadSnapshot 从 SQLite 重建树结构(不含分级),供启动加速。
func loadSnapshot(root string) (*Node, error) {
	conn, err := getDB()
	if err != nil {
		return nil, err
	}
	rows, err := conn.Query(`SELECT dir,name,size,mtime,ext FROM snap_files WHERE root=?`, root)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	rootNode := &Node{Path: root, Name: filepath.Base(filepath.Clean(root))}
	dirs := map[string]*Node{root: rootNode}
	var totalBytes, totalFiles int64
	for rows.Next() {
		var dir, name, ext string
		var size, mtime int64
		if err := rows.Scan(&dir, &name, &size, &mtime, &ext); err != nil {
			return nil, err
		}
		dn, ok := dirs[dir]
		if !ok {
			dn = makeDirChain(dirs, rootNode, dir)
			if dn == nil {
				continue
			}
		}
		dn.Files = append(dn.Files, FileEntry{Name: name, Ext: ext, Size: size, Mtime: mtime})
		totalBytes += size
		totalFiles++
	}
	// 聚合尺寸
	aggTree(rootNode)
	rootNode.FileCount = totalFiles
	rootNode.Size = totalBytes
	return rootNode, nil
}

// makeDirChain 把 dir 路径补链成节点树(懒加载,缓存编译可跳过).
func makeDirChain(dirs map[string]*Node, root *Node, dir string) *Node {
	parts := strings.Split(filepath.Clean(dir), string(filepath.Separator))
	cur := root
	curPath := root.Path
	for _, p := range parts {
		if p == "" {
			continue
		}
		curPath = filepath.Join(curPath, p)
		if n, ok := dirs[curPath]; ok {
			cur = n
			continue
		}
		n := &Node{Path: curPath, Name: p}
		cur.Children = append(cur.Children, n)
		dirs[curPath] = n
		cur = n
	}
	if cur.Path == dir {
		return cur
	}
	return nil
}

// aggTree 后聚合尺寸/计数(加载快照后重建)。
func aggTree(n *Node) {
	var size int64
	var files, subdirs int64
	var latest int64 = n.Mtime
	for i := range n.Files {
		f := &n.Files[i]
		size += f.Size
		files++
		if f.Mtime > latest {
			latest = f.Mtime
		}
	}
	for _, c := range n.Children {
		aggTree(c)
		if c.Link != "" {
			subdirs++
			if c.Mtime > latest {
				latest = c.Mtime
			}
			continue
		}
		size += c.Size
		files += c.FileCount
		subdirs += c.DirCount + 1
		if c.Mtime > latest {
			latest = c.Mtime
		}
	}
	n.Size, n.FileCount, n.DirCount, n.Mtime = size, files, subdirs, latest
}

// reclassify 对整棵树按最新规则重新分级(规则改动后/加载快照后调用)。
func reclassify(re *RuleEngine, n *Node) {
	if n.Link == "" {
		pathNorm := normalizeGlobPath(n.Path)
		if h, ok := re.classify(pathNorm, n.Name, true, n.Size, n.Mtime); ok {
			n.Grade, n.RuleID, n.Reason, n.Action = h.Grade, h.RuleID, h.Reason, h.Action
		}
		for i := range n.Files {
			f := &n.Files[i]
			pn := normalizeGlobPath(filepath.Join(n.Path, f.Name))
			if h, ok := re.classify(pn, f.Name, false, f.Size, f.Mtime); ok {
				f.Grade, f.RuleID, f.Reason, f.Stale = h.Grade, h.RuleID, h.Reason, h.Stale
			}
		}
	}
	for _, c := range n.Children {
		reclassify(re, c)
	}
}
