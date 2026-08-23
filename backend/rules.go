package main

// 规则引擎:v1 分级体系(green/yellow/orange/red)。
// 内置规则库源自本机 C/D 盘实测(见 docs/rules.md),UI 设置页可编辑并持久化到 data/rules.json。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

func nowSeconds() int64 { return time.Now().Unix() }

// ensureDataDir 返回并创建 data 目录(优先 exe 旁,保证双击运行时仍可写)。
func ensureDataDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		exe = "."
	}
	dir := filepath.Join(filepath.Dir(exe), "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

func dataDir(sub string) string {
	dir, _ := ensureDataDir()
	return filepath.Join(dir, sub)
}

type Rule struct {
	ID          string   `json:"id"`
	Enabled     bool     `json:"enabled"`
	Name        string   `json:"name"`
	PathGlob    []string `json:"pathGlob"`
	FileName    string   `json:"fileName"`
	FileExt     []string `json:"fileExt"`
	MinSize     int64    `json:"minSizeBytes"`
	StaleDays   int      `json:"staleDays"`
	IsDir       bool     `json:"isDir"`
	Grade       string   `json:"grade"`
	Action      string   `json:"action"`
	Reason      string   `json:"reason"`
	Confidence  int      `json:"confidence"`
	Tags        []string `json:"tags"`
}

const builtinRulesJSON = `[
{"id":"temp-files","enabled":true,"name":"临时文件","pathGlob":["**/Temp/**","**/temp/**"],"fileName":"*.tmp","minSizeBytes":1048576,"staleDays":7,"isDir":true,"grade":"green","action":"delete","reason":"临时文件,可安全删除","confidence":95,"tags":["cache"]},
{"id":"browser-cache","enabled":true,"name":"浏览器缓存","pathGlob":["**/Edge/User Data/**","**/Chrome/User Data/**","**/BrowserCache/**"],"minSizeBytes":10485760,"isDir":false,"grade":"green","action":"delete","reason":"浏览器缓存,可清理","confidence":90,"tags":["cache"]},
{"id":"updater-orphan","enabled":true,"name":"旧安装包残留","pathGlob":["**/*-updater/**","**/*-updater"],"isDir":true,"grade":"green","action":"delete","reason":"Electron/更新器旧安装包残留","confidence":85,"tags":["installer"]},
{"id":"crash-dump","enabled":true,"name":"崩溃转储","fileName":"*.dmp","fileExt":[".dmp"],"staleDays":0,"isDir":false,"grade":"green","action":"delete","reason":"崩溃转储,可删除","confidence":95,"tags":["log"]},
{"id":"vscode-vsix-cache","enabled":true,"name":"VS Code 扩展缓存","pathGlob":["**/Code/CachedExtensionVSIXs/**"],"isDir":true,"grade":"green","action":"delete","reason":"VSIX 安装包缓存,可清","confidence":90,"tags":["cache"]},
{"id":"pip-cache","enabled":true,"name":"pip 缓存","pathGlob":["**/pipcache/**"],"isDir":true,"grade":"green","action":"delete","reason":"pip 下载缓存","confidence":95,"tags":["cache"]},
{"id":"delivery-opt","enabled":true,"name":"更新传递缓存","pathGlob":["**/DeliveryOptimization/**"],"isDir":true,"grade":"green","action":"delete","reason":"Windows 更新传递缓存","confidence":85,"tags":["cache"]},
{"id":"minecraft-cache","enabled":true,"name":"Minecraft 资源缓存","pathGlob":["**/.minecraft/cache/**"],"isDir":true,"grade":"green","action":"delete","reason":"MC mod/资源缓存,可删重建","confidence":90,"tags":["cache"]},
{"id":"recycle-bin","enabled":true,"name":"回收站","pathGlob":["$RECYCLE.BIN"],"isDir":true,"grade":"green","action":"clean","reason":"回收站,建议清空","confidence":80,"tags":["system"]},
{"id":"uv-cache","enabled":true,"name":"uv(包管理)缓存","pathGlob":["**/uv/cache/**"],"isDir":true,"minSizeBytes":52428800,"grade":"yellow","action":"delete","reason":"Python 包缓存,清后要重下","confidence":90,"tags":["cache","rebuildable"]},
{"id":"npm-cache","enabled":true,"name":"npm 缓存","pathGlob":["**/node_modules/.cache/**","**/npm-cache/**","**/_cacache/**"],"isDir":true,"minSizeBytes":10485760,"grade":"yellow","action":"delete","reason":"npm 缓存,清后重下","confidence":90,"tags":["cache","rebuildable"]},
{"id":"gradle-cache","enabled":true,"name":"Gradle 缓存","pathGlob":["**/.gradle/caches/**"],"isDir":true,"minSizeBytes":52428800,"grade":"yellow","action":"delete","reason":"Gradle 构建缓存,重建需时间","confidence":85,"tags":["cache","rebuildable"]},
{"id":"go-build-cache","enabled":true,"name":"Go 编译缓存","pathGlob":["**/go-build/**"],"isDir":true,"minSizeBytes":10485760,"grade":"yellow","action":"delete","reason":"Go 编译缓存,可重建","confidence":90,"tags":["cache"]},
{"id":"rust-cache","enabled":true,"name":"rustup/cargo 缓存","pathGlob":["**/puccinialin/Cache/**","**/.cargo/registry/**"],"isDir":true,"minSizeBytes":10485760,"grade":"yellow","action":"delete","reason":"rust 工具链缓存","confidence":85,"tags":["cache","rebuildable"]},
{"id":"ubisoft-patch","enabled":true,"name":"Ubisoft 补丁缓存","pathGlob":["**/Ubisoft/patch/**","**/Ubisoft Game Launcher/**"],"isDir":true,"minSizeBytes":10485760,"grade":"yellow","action":"delete","reason":"游戏补丁缓存,删了校验时重下","confidence":80,"tags":["cache"]},
{"id":"nvidia-update","enabled":true,"name":"NVIDIA 驱动更新缓存","pathGlob":["**/NVIDIA Corporation/UpdateFramework/**"],"isDir":true,"minSizeBytes":10485760,"grade":"yellow","action":"delete","reason":"驱动安装包缓存","confidence":85,"tags":["cache"]},
{"id":"package-cache","enabled":true,"name":"安装器 Package Cache","pathGlob":["**/Package Cache/**"],"isDir":true,"minSizeBytes":10485760,"grade":"yellow","action":"delete","reason":"安装器缓存,删除影响卸载/修复","confidence":75,"tags":["cache","warn"]},
{"id":"shader-cache","enabled":true,"name":"着色器缓存","pathGlob":["**/GLCache/**","**/DXCache/**","**/NV_Cache/**","**/ShaderCache/**"],"isDir":true,"minSizeBytes":10485760,"grade":"yellow","action":"delete","reason":"着色器缓存,游戏会重建","confidence":85,"tags":["cache"]},
{"id":"jetbrains-cache","enabled":true,"name":"JetBrains IDE 索引","pathGlob":["**/JetBrains/**/caches/**","**/JetBrains/**/index/**"],"isDir":true,"minSizeBytes":10485760,"grade":"yellow","action":"delete","reason":"IDE 索引缓存,可重建","confidence":85,"tags":["cache"]},
{"id":"nuget-cache","enabled":true,"name":"NuGet 包缓存","pathGlob":["**/Microsoft SDKs/NuGetPackages/**","**/.nuget/packages/**"],"isDir":true,"minSizeBytes":10485760,"grade":"yellow","action":"delete","reason":"NuGet 包缓存","confidence":90,"tags":["cache"]},
{"id":"android-avd","enabled":true,"name":"Android 模拟器镜像","pathGlob":["**/.android/avd/*.avd/**"],"isDir":true,"minSizeBytes":104857600,"grade":"orange","action":"relocate","reason":"模拟器镜像,建议软链迁移(不玩可删)","confidence":80,"tags":["rebuildable","big"]},
{"id":"openclaw-models","enabled":true,"name":"本地 LLM 模型","pathGlob":["**/.openclaw/agents/**"],"isDir":true,"minSizeBytes":52428800,"grade":"orange","action":"relocate","reason":"本地模型重量级,软链保留到别盘","confidence":85,"tags":["model","keep"]},
{"id":"paddlex-models","enabled":true,"name":"PaddleX 模型","pathGlob":["**/.paddlex/**"],"isDir":true,"minSizeBytes":10485760,"grade":"orange","action":"relocate","reason":"模型缓存,软链迁移","confidence":80,"tags":["model"]},
{"id":"chat-data","enabled":true,"name":"聊天数据","pathGlob":["**/Tencent/**","**/LarkShell/**","**/QQ/**","**/QQEX/**","**/WXWork/**"],"isDir":true,"staleDays":0,"minSizeBytes":52428800,"grade":"orange","action":"inspect","reason":"聊天数据(微信/QQ/飞书/企业微信):请应用内清理/迁移,勿手删","confidence":70,"tags":["data","app-internal"]},
{"id":"win-installer","enabled":true,"name":"Windows Installer","pathGlob":["C:/Windows/Installer"],"isDir":true,"grade":"red","action":"keep","reason":"严禁手删,卸载/补丁依赖;用 PatchCleaner 审计","confidence":98,"tags":["system"]},
{"id":"win-winsxs","enabled":true,"name":"WinSxS 组件库","pathGlob":["C:/Windows/WinSxS"],"isDir":true,"grade":"red","action":"keep","reason":"仅 DISM /StartComponentCleanup 官方清理","confidence":98,"tags":["system"]},
{"id":"win-assembly","enabled":true,"name":".NET 本机镜像","pathGlob":["C:/Windows/assembly"],"isDir":true,"grade":"red","action":"keep","reason":"NGEN 本机镜像,仅 ngen update","confidence":98,"tags":["system"]},
{"id":"win-driverstore","enabled":true,"name":"DriverStore","pathGlob":["C:/Windows/System32/DriverStore"],"isDir":true,"grade":"red","action":"keep","reason":"仅 pnputil/磁盘清理","confidence":98,"tags":["system"]},
{"id":"pagefile","enabled":true,"name":"系统页文件","fileName":"pagefile.sys","fileExt":[".sys"],"isDir":false,"grade":"red","action":"keep","reason":"系统页文件,只能系统设置调整","confidence":98,"tags":["system"]},
{"id":"wsl-vhdx","enabled":true,"name":"WSL 磁盘镜像","fileName":"ext4.vhdx","fileExt":[".vhdx"],"isDir":false,"grade":"red","action":"keep","reason":"WSL Linux 数据,勿删","confidence":98,"tags":["data"]},
{"id":"conda-envs","enabled":true,"name":"conda 环境","pathGlob":["**/Anaconda**/envs/**"],"isDir":true,"grade":"red","action":"keep","reason":"conda 环境,删除须 conda env remove","confidence":97,"tags":["data"]},
{"id":"conda-pkgs","enabled":true,"name":"conda 包缓存","pathGlob":["**/Anaconda**/pkgs/**"],"isDir":true,"grade":"red","action":"keep","reason":"多为现有环境硬链接,勿手清","confidence":97,"tags":["system"]},
{"id":"recovery","enabled":true,"name":"恢复分区内容","pathGlob":["**/Recovery/**"],"isDir":true,"grade":"red","action":"keep","reason":"OEM/WinRE 恢复组件,先确认","confidence":90,"tags":["system"]},
{"id":"swapfile","enabled":true,"name":"swapfile","fileName":"swapfile.sys","isDir":false,"grade":"red","action":"keep","reason":"系统必需文件","confidence":98,"tags":["system"]}
]`

// parseBuiltin 返回内置规则(每次重新解析,避免包级变量初始化顺序问题)。
func parseBuiltin() []Rule {
	var rules []Rule
	if err := json.Unmarshal([]byte(builtinRulesJSON), &rules); err != nil {
		panic("builtin rules json: " + err.Error())
	}
	return rules
}

type RuleEngine struct {
	mu            sync.RWMutex
	rules         []*compiledRule
	raw           []Rule // 全量规则(含禁用),供 UI 存取
	UnknownThresh int64  // 兜底"大文件待确认"阈值
}

// rawRules 返回全量规则(含禁用的),UI 编辑用。
func (e *RuleEngine) rawRules() []Rule {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.raw
}

type compiledRule struct {
	Rule
	pathRe []*regexp.Regexp
	nameRe *regexp.Regexp
}

// loadRules 从 data/rules.json 加载;不存在则用内置库。
// 无论来源,重编译正则。
func (e *RuleEngine) loadRules() {
	files := []Rule{}
	b, err := os.ReadFile(dataDir("rules.json"))
	if err == nil {
		json.Unmarshal(b, &files)
	}
	if len(files) == 0 {
		files = parseBuiltin()
	}
	e.setRules(files)
}

func (e *RuleEngine) setRules(files []Rule) {
	e.mu.Lock()
	defer e.mu.Unlock()
	compiled := []*compiledRule{}
	for i := range files {
		r := files[i]
		if !r.Enabled {
			continue
		}
		c := &compiledRule{Rule: r}
		for _, g := range r.PathGlob {
			if g == "" {
				continue
			}
			if re, err := globToRegexp(normalizeGlobPath(g)); err == nil {
				c.pathRe = append(c.pathRe, re)
			}
		}
		if r.FileName != "" {
			if re, err := globToRegexp(r.FileName); err == nil {
				c.nameRe = re
			}
		}
		compiled = append(compiled, c)
	}
	e.rules = compiled
	e.raw = files
}

func (e *RuleEngine) saveRules(files []Rule) error {
	b, _ := json.MarshalIndent(files, "", "  ")
	return os.WriteFile(dataDir("rules.json"), b, 0o644)
}

// normalizeGlobPath:规则里的 glob 全部用 /,统一小写比较。
func normalizeGlobPath(p string) string {
	s := strings.ReplaceAll(p, "\\", "/")
	return strings.ToLower(s)
}

// globToRegexp:把支持 ** * ? 的 glob 编译为正则(路径用 / 分隔)。
func globToRegexp(pat string) (*regexp.Regexp, error) {
	var sb strings.Builder
	sb.WriteString("(?i)^")
	runes := []rune(pat)
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch c {
		case '*':
			if i+1 < len(runes) && runes[i+1] == '*' {
				i++
				sb.WriteString(".*")
			} else {
				sb.WriteString("[^/]*")
			}
		case '?':
			sb.WriteString("[^/]")
		case '.', '(', ')', '+', '|', '^', '$', '{', '}', '[', ']', '\\':
			sb.WriteString("\\")
			sb.WriteString(string(c))
		default:
			sb.WriteString(string(c))
		}
	}
	sb.WriteString("$")
	re, err := regexp.Compile(sb.String())
	if err != nil {
		return nil, err
	}
	return re, nil
}

// matchRule 判定单条规则是否命中某路径。
// path 为规范化(/ 分隔、小写)的完整路径;isDir 指示对象类型。
func (c *compiledRule) match(pathNorm string, name string, isDir bool, size int64) bool {
	if c.IsDir != isDir {
		return false
	}
	if size > 0 && c.MinSize > 0 && size < c.MinSize {
		// 目录聚合尺寸由调用方传入 size=dirSize
		return false
	}
	for _, re := range c.pathRe {
		if re.MatchString(pathNorm) {
			return true
		}
	}
	// fileName / fileExt 匹配只对文件生效;目录规则只按 pathGlob 判断。
	if !isDir {
		if c.nameRe != nil && c.nameRe.MatchString(name) {
			return true
		}
		for _, x := range c.FileExt {
			if strings.HasSuffix(name, x) {
				return true
			}
		}
	}
	return false
}

// Hit 是某路径命中的规则结论。
type Hit struct {
	RuleID  string
	Grade   string
	Action  string
	Reason  string
	Stale   bool
	MtimeAgoDays int
}

// classify 判定目录/文件的命中。未命中返回 ok=false。
func (e *RuleEngine) classify(pathNorm, name string, isDir bool, size int64, mtime int64) (Hit, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	for _, c := range e.rules {
		if !c.match(pathNorm, name, isDir, size) {
			continue
		}
		h := Hit{RuleID: c.ID, Grade: c.Grade, Reason: c.Reason}
		if c.Action == "" {
			switch c.Grade {
			case "green":
				h.Action = "delete"
			case "yellow":
				h.Action = "delete"
			case "orange":
				h.Action = "relocate"
			case "red":
				h.Action = "keep"
			}
		} else {
			h.Action = c.Action
		}
		if c.StaleDays > 0 && mtime > 0 {
			days := int((nowSeconds() - mtime) / 86400)
			if days >= c.StaleDays {
				h.Stale = true
				h.MtimeAgoDays = days
			}
		}
		return h, true
	}
	return Hit{}, false
}
