package main

// 命令生成:DiskPeek 只生成建议命令,永不执行。
// 全部命令面向人工审阅后在管理员 PowerShell/cmd 中粘贴。路径一律引号包裹。

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
)

type CmdReq struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Target string `json:"target"` // relocate 用;空则命令用占位符 __TARGET__
}

type GenCommand struct {
	Shell    string `json:"shell"`
	Text     string `json:"text"`
	Title    string `json:"title"`
	Risk     string `json:"risk"`
	Elevated bool   `json:"elevated"`
}

func genCommands(req CmdReq, isDir bool) []GenCommand {
	p := req.Path
	cmds := []GenCommand{}
	switch req.Action {
	case "delete", "clean":
		if isDir {
			cmds = append(cmds,
				GenCommand{"cmd", fmt.Sprintf("rmdir /s /q \"%s\"", p), "删除目录", "low", false},
				GenCommand{"powershell", fmt.Sprintf("Remove-Item -Recurse -Force -LiteralPath '%s'", p), "删除目录(PS)", "low", false},
			)
		} else {
			cmds = append(cmds,
				GenCommand{"cmd", fmt.Sprintf("del /f /a /q \"%s\"", p), "删除文件", "low", false},
				GenCommand{"powershell", fmt.Sprintf("Remove-Item -Force -LiteralPath '%s'", p), "删除文件(PS)", "low", false},
			)
		}
	case "relocate":
		target := strings.TrimRight(req.Target, "\\/")
		dstLeaf := filepath.Base(filepath.Clean(p))
		if target == "" {
			target = "__TARGET__" // 占位,note 提醒用户
		}
		dst := target + "\\" + dstLeaf
		if isDir {
			cmds = append(cmds,
				GenCommand{"cmd", fmt.Sprintf("robocopy \"%s\" \"%s\" /E /DCOPY:DAT /COPY:DAT /R:1 /W:1 /NFL /NDL /NP", p, dst), "① 复制目录到目标盘", "low", false},
				GenCommand{"cmd", fmt.Sprintf("if exist \"%s\" (echo 复制完成,请人工核对文件数) else (echo 复制失败!)", dst), "② 验证复制结果", "low", false},
				GenCommand{"cmd", fmt.Sprintf("rmdir /s /q \"%s\"", p), "③ 删除原目录", "danger", false},
				GenCommand{"cmd", fmt.Sprintf("mklink /J \"%s\" \"%s\"", p, dst), "④ 建立联结(原路径无缝指向新位置)", "low", false},
			)
		} else {
			cmds = append(cmds,
				GenCommand{"cmd", fmt.Sprintf("if not exist \"%s\" mkdir \"%s\"", target, target), "① 确保目标目录存在", "low", false},
				GenCommand{"cmd", fmt.Sprintf("move /y \"%s\" \"%s\\%s\"", p, target, dstLeaf), "② 移动文件到目标盘", "low", false},
				GenCommand{"cmd", fmt.Sprintf("mklink \"%s\" \"%s\\%s\"", p, target, dstLeaf), "③ 建立文件软链", "low", false},
			)
		}
	case "inspect":
		cmds = append(cmds,
			GenCommand{"powershell", fmt.Sprintf("Get-Item -LiteralPath '%s' | Format-List FullName,Length,LastWriteTime,Attributes", p), "查看详细信息", "low", false},
			GenCommand{"cmd", fmt.Sprintf("dir \"%s\" /s", p), "列出内容(目录)", "low", false},
		)
	case "keep":
		cmds = append(cmds, GenCommand{"cmd", "", "不建议任何操作(系统/数据文件)", "low", false})
	default:
		cmds = append(cmds, GenCommand{"cmd", "", "未知动作", "low", false})
	}
	return cmds
}

func handleCommands(w http.ResponseWriter, r *http.Request) {
	var req CmdReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Path == "" {
		writeErr(w, http.StatusBadRequest, "参数需含 path")
		return
	}
	_, _, isFile := app.findFileEntry(req.Path)
	isDir := !isFile
	cmds := genCommands(req, isDir)
	note := "DiskPeek 只生成命令,绝不执行。请人工审阅后在(管理员)Powershell/cmd 粘贴执行。" +
		"删除不可恢复;relocate 务必先确认目标盘空间充足,并核对 ② 的复制结果后再执行 ③ 删除。" +
		"执行 mklink 请勿在未完成复制时删除原文。"
	if req.Action == "relocate" && strings.TrimSpace(req.Target) == "" {
		note += " 执行前请把每条命令中的 __TARGET__ 替换成真实目标路径(如 E:\\\\backup)。"
	}
	writeJSON(w, map[string]any{"commands": cmds, "note": note, "isDir": isDir, "target": req.Target})
}

