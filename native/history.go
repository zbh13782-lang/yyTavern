package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type conversation struct {
	Path, Character, Title string
	Modified               time.Time
	Bytes                  int64
}

type message struct {
	Index            int
	Role, Name, Text string
	SendDate         string
}

type transcript struct {
	Total    int `json:"totalMessages"`
	Messages []message
}

func catalog(root string) ([]conversation, error) {
	var chats []conversation
	for _, folder := range []string{"chats", "group chats"} {
		base := filepath.Join(root, folder)
		if _, err := os.Stat(base); os.IsNotExist(err) {
			continue
		}
		err := filepath.WalkDir(base, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if path == base {
				return nil
			}
			parent := filepath.Dir(path)
			if entry.IsDir() {
				if folder == "group chats" || parent != base || strings.HasPrefix(entry.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if !entry.Type().IsRegular() || filepath.Ext(path) != ".jsonl" || strings.HasPrefix(entry.Name(), ".") {
				return nil
			}
			character := filepath.Base(parent)
			if folder == "group chats" {
				character = "群聊"
			} else if parent == base {
				character = "未关联角色"
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			chats = append(chats, conversation{path, character, strings.TrimSuffix(entry.Name(), ".jsonl"), info.ModTime(), info.Size()})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(chats, func(a, b conversation) int { return b.Modified.Compare(a.Modified) })
	return chats, nil
}

func readHistory(ctx context.Context, helper, path string) (*transcript, error) {
	cmd := exec.CommandContext(ctx, helper, path)
	raw, err := cmd.Output()
	if err != nil {
		if result, ok := err.(*exec.ExitError); ok && len(result.Stderr) > 0 {
			return nil, fmt.Errorf("打开会话失败，%s", strings.TrimSpace(string(result.Stderr)))
		}
		return nil, err
	}
	var data transcript
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if data.Total != len(data.Messages) {
		return nil, fmt.Errorf("收到 %d 条消息，预期 %d 条", len(data.Messages), data.Total)
	}
	return &data, nil
}
