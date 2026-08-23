package main

// AI 分析:OpenAI 兼容 chat/completions,默认关闭(设置页启用)。
// 只做"分析并给出建议/命令",从不自动执行。模型输出要求纯 JSON,容错剥 Markdown fence。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type AIRequest struct {
	Path       string `json:"path"`
	PromptHint string `json:"promptHint"`
}

type AIAnalysis struct {
	// 原样回显 + 结论
	Path    string       `json:"path"`
	OK      bool         `json:"ok"`
	Model   string       `json:"model"`
	Result  *AIResult    `json:"result,omitempty"`
	Summary string       `json:"summary,omitempty"`
}

type AIResult struct {
	Grade             string           `json:"grade"`
	Action            string           `json:"action"`
	Confidence        int              `json:"confidence"`
	Summary           string           `json:"summary"`
	Cat               string           `json:"cat"`
	Reason            string           `json:"reason"`
	SuggestedCommands []SuggestedCmd   `json:"suggestedCommands,omitempty"`
}

type SuggestedCmd struct {
	Shell string `json:"shell"`
	Text  string `json:"text"`
}

func (a *App) aiEnabled() bool {
	s := loadSettings()
	return s.AI.Enabled && s.AI.APIKey != ""
}

// analyzeDir 汇总某路径下子树的可观测量,交给 AI 判断。
func (a *App) analyzeDir(path string) (AIResult, error) {
	node := a.findNode(path)
	if node == nil {
		return AIResult{}, fmt.Errorf("路径不在已扫描范围内: %s", path)
	}
	// 组装观测数据(控制 token:只给统计 + top 文件/子目录)
	stats := struct {
		Path      string   `json:"path"`
		SizeBytes int64    `json:"sizeBytes"`
		FileCount int64    `json:"fileCount"`
		DirCount  int64    `json:"dirCount"`
		Exts      []string `json:"topExtensions"`
		TopDirs   []string `json:"topSubdirs"`
		TopFiles  []string `json:"topFiles"`
		RuleHit   string   `json:"ruleHit,omitempty"`
	}{
		Path:      node.Path,
		SizeBytes: node.Size,
		FileCount: node.FileCount,
		DirCount:  node.DirCount,
		RuleHit:   node.RuleID,
	}
	if len(node.Children) > 0 {
		for _, c := range node.Children[:min(6, len(node.Children))] {
			stats.TopDirs = append(stats.TopDirs, fmt.Sprintf("%s (%.1fMB)", c.Name, float64(c.Size)/1e6))
		}
	}
	// top 文件
	type of struct {
		Name string `json:"name"`
		Size int64  `json:"size"`
		Ext  string `json:"ext"`
	}
	all := a.collectFilesUnder(node, 200)
	sortSliceBySize(all)
	for _, f := range all[:min(8, len(all))] {
		stats.TopFiles = append(stats.TopFiles, fmt.Sprintf("%s (%.1fMB, %s)", f.Entry.Name, float64(f.Entry.Size)/1e6, f.Entry.Ext))
	}
	// 扩展名 top
	exts := a.extsUnder(node)
	var pairs []countPair
	for k, v := range exts {
		pairs = append(pairs, countPair{e: k, n: v.Count})
	}
	sortByCount(pairs)
	for _, p := range pairs[:min(6, len(pairs))] {
		stats.Exts = append(stats.Exts, fmt.Sprintf(".%s x%d", p.e, p.n))
	}

	s := loadSettings()
	sys := "你是磁盘清理专家。用户给了本地目录的统计数据,请判断该目录的性质(缓存/安装包/日志/数据/游戏/代码/系统等),给出处置建议。必须只返回 JSON,不要 markdown 代码块:\n" +
		`{"grade":"green|yellow|orange|red","action":"delete|clean|relocate|keep|inspect","confidence":0-100,"summary":"一句话","cat":"cache|installer|log|data|code|game|system|other","reason":"详细理由","suggestedCommands":[{"shell":"cmd","text":"具体命令"}]}` + "\n" +
		"grade 语义: green=安全可删, yellow=可删需重下, orange=迁移/需确认, red=勿动。confidence<60 时 action 应为 inspect。" +
		"只给建议命令,绝不提执行;涉及软链迁移需包含 复制→删原→mklink /J 序列。"

	userMsg, _ := json.Marshal(stats)
	body := map[string]any{
		"model":      s.AI.Model,
		"temperature": 0.2,
		"messages": []map[string]string{
			{"role": "system", "content": sys},
			{"role": "user", "content": string(userMsg)},
		},
	}
	payload, _ := json.Marshal(body)
	url := strings.TrimRight(s.AI.BaseURL, "/") + "/chat/completions"

	req, err := http.NewRequest("POST", url, bytes.NewReader(payload))
	if err != nil {
		return AIResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.AI.APIKey)

	cli := http.Client{Timeout: 60 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return AIResult{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != 200 {
		return AIResult{}, fmt.Errorf("AI 接口返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var cr struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &cr); err != nil {
		return AIResult{}, fmt.Errorf("AI 响应解析失败: %v", err)
	}
	if len(cr.Choices) == 0 {
		return AIResult{}, fmt.Errorf("AI 未返回内容")
	}
	content := strings.TrimSpace(cr.Choices[0].Message.Content)
	content = stripFence(content)
	var res AIResult
	if err := json.Unmarshal([]byte(content), &res); err != nil {
		// 尝试抽取首个 {…} 块
		if i, j := strings.Index(content, "{"), strings.LastIndex(content, "}"); i >= 0 && j > i {
			if err2 := json.Unmarshal([]byte(content[i:j+1]), &res); err2 == nil {
				return res, nil
			}
		}
		return AIResult{}, fmt.Errorf("AI 输出非 JSON: %.160s", content)
	}
	return res, nil
}

func stripFence(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		i := strings.IndexByte(s, '\n')
		if i > 0 {
			s = s[i+1:]
		}
		s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	}
	return strings.TrimSpace(s)
}
