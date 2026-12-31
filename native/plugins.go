package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	thirdPartyPrefix      = "third-party/"
	manifestMaxBytes      = 1 << 20
	runtimeConfigName     = "tauritavern-runtime.json"
	runtimeConfigMaxBytes = 1 << 20
	officialBundleID      = "com.tauritavern.client"
	launchUnconfirmed     = "未能确认 TauriTavern 的安装位置，未打开正式库"
	launchDataUnknown     = "未能确认 TauriTavern 的数据目录，未打开正式库"
	launchPending         = "TauriTavern 的数据目录迁移未完成，未打开正式库"
	launchMissingUser     = "TauriTavern 的 default-user 不存在，未打开正式库"
	launchRootMissing     = "当前数据目录不存在，未打开正式库"
	launchWrongRoot       = "当前数据目录不是 TauriTavern 当前的 default-user，未打开正式库"
	launchUnsupported     = "当前系统不能打开 com.tauritavern.client，未打开正式库"
	launchFailed          = "打开 com.tauritavern.client 失败，未进入原版扩展环境"
)

type pluginPage struct {
	Root           string
	Installed      []pluginRow
	EnabledKnown   bool
	EnablementNote string
	Rejected       []string
	StorePackages  []string
	Scripts        helperScripts
}

type helperScripts struct {
	Main, Presets, Characters string
	ListKnown                 bool
	ListNote                  string
	Items                     []helperScript
}

type helperScript struct {
	Name, Item string
}

type pluginRow struct {
	Folder, Name, Version, Purpose, Enablement, Limits, Source, EnablementName string
}

func pluginsPage(root string) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		load(func(ctx context.Context) (pluginPage, error) {
			return loadPluginPage(ctx, root)
		}, showPlugins)
	})
}

func showPlugins(page pluginPage) {
	status := ui.NewSignal("")
	ui.Column().Style(fill).Children(func() {
		ui.Row().Style(toolbar).Children(func() {
			ui.Text("扩展").Style(title, s.Grow(1))
			ui.Text(fmt.Sprintf("已安装 %d", len(page.Installed))).Style(muted)
			if page.EnabledKnown {
				ui.Text(fmt.Sprintf("已启用 %d", enabledCount(page))).Style(muted)
			} else {
				ui.Text("已启用未知").Style(muted)
			}
			ui.Text("已验证 0").Style(muted)
			ui.Button("打开原版扩展环境").OnClick(func() {
				if err := openOfficialExtensionHost(page.Root); err != nil {
					status.Set(err.Error())
					return
				}
				status.Set("已请求打开 com.tauritavern.client")
			})
		})
		ui.Box().Style(rule)
		ui.Text(status).Style(muted, s.Padding(4, 20))
		if note := officialLaunchRefusal(page.Root); note != "" {
			ui.Text(note).Style(muted, s.Padding(0, 20))
		}
		if page.EnablementNote != "" {
			ui.Text(page.EnablementNote).Style(muted, s.Padding(4, 20))
		}
		ui.Column().Style(fill, s.Overflow(s.Scroll), s.Padding(12, 20), s.Gap(14)).Children(func() {
			ui.Text("yyTavern 不运行这些扩展，也不改写清单、设置或脚本。").Style(muted)
			if len(page.Installed) == 0 {
				ui.Text("没有已安装扩展").Style(muted)
			}
			for _, row := range page.Installed {
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text(row.Name).Style(s.FontWeight(s.Semibold), s.MaxLines(1))
					ui.Text(row.EnablementName).Style(muted, s.MaxLines(1))
					ui.Text("来源 "+row.Source).Style(muted, s.MaxLines(1))
					ui.Text(row.Version).Style(muted, s.MaxLines(1))
					ui.Row().Style(s.Gap(8)).Children(func() {
						ui.Text("已安装")
						ui.Text(row.Enablement)
						ui.Text("未验证")
					})
					ui.Text(row.Purpose).Style(muted, s.MaxLines(2))
					ui.Text(row.Limits).Style(muted, s.MaxLines(4))
				})
			}
			if len(page.Rejected) > 0 {
				ui.Text("未列入").Style(title)
				for _, line := range page.Rejected {
					ui.Text(line).Style(muted, s.MaxLines(2))
				}
			}
			showHelperScripts(page.Scripts)
			ui.Text("扩展存储包名").Style(title)
			if len(page.StorePackages) == 0 {
				ui.Text("无").Style(muted)
			}
			for _, name := range page.StorePackages {
				ui.Text(name).Style(muted, s.MaxLines(1))
			}
		})
	})
}

func showHelperScripts(scripts helperScripts) {
	ui.Text("酒馆助手脚本").Style(title)
	ui.Row().Style(s.Gap(8)).Children(func() {
		ui.Text("主开关 " + scripts.Main)
		ui.Text("预设分组 " + scripts.Presets)
		ui.Text("角色分组 " + scripts.Characters)
		ui.Text("未执行")
	})
	ui.Text("脚本开关、清单禁用和实际执行互相独立。").Style(muted)
	if scripts.ListNote != "" {
		ui.Text(scripts.ListNote).Style(muted, s.MaxLines(2))
	}
	if scripts.ListKnown && len(scripts.Items) == 0 {
		ui.Text("没有脚本条目").Style(muted)
	}
	for _, item := range scripts.Items {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text(item.Name).Style(s.FontWeight(s.Semibold), s.MaxLines(1))
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Text("单项 " + item.Item)
				ui.Text("未执行")
			})
		})
	}
}

func enabledCount(page pluginPage) int {
	n := 0
	for _, row := range page.Installed {
		if row.Enablement == "已启用" {
			n++
		}
	}
	return n
}

func loadPluginPage(ctx context.Context, root string) (pluginPage, error) {
	if err := ctx.Err(); err != nil {
		return pluginPage{}, err
	}
	page := pluginPage{Root: root}
	disabled, known, note, scripts, err := readDisablement(filepath.Join(root, "settings.json"))
	if err != nil {
		return pluginPage{}, err
	}
	page.EnabledKnown = known
	page.EnablementNote = note
	page.Scripts = scripts
	installed, rejected, err := readInstalled(ctx, root, disabled, known)
	if err != nil {
		return pluginPage{}, err
	}
	page.Installed = installed
	page.Rejected = rejected
	packages, err := listStorePackages(root)
	if err != nil {
		return pluginPage{}, err
	}
	page.StorePackages = packages
	return page, nil
}

func readInstalled(ctx context.Context, root string, disabled map[string]struct{}, known bool) ([]pluginRow, []string, error) {
	installed, rejected, shadowed, err := readExtensionLevel(ctx, filepath.Join(root, "extensions"), "本地", nil, disabled, known, true)
	if err != nil {
		return nil, nil, err
	}
	if filepath.Base(filepath.Clean(root)) != "default-user" {
		sortPlugins(installed, rejected)
		return installed, rejected, nil
	}
	globalRows, globalRejected, _, err := readExtensionLevel(ctx, filepath.Join(filepath.Dir(root), "extensions", "third-party"), "全局", shadowed, disabled, known, false)
	if err != nil {
		return nil, nil, err
	}
	installed = append(installed, globalRows...)
	rejected = append(rejected, globalRejected...)
	sortPlugins(installed, rejected)
	return installed, rejected, nil
}

func sortPlugins(installed []pluginRow, rejected []string) {
	slices.SortFunc(installed, func(a, b pluginRow) int { return strings.Compare(a.Folder, b.Folder) })
	slices.Sort(rejected)
}

func readExtensionLevel(ctx context.Context, dir, source string, skip map[string]struct{}, disabled map[string]struct{}, known, reportMissing bool) ([]pluginRow, []string, map[string]struct{}, error) {
	shadowed := map[string]struct{}{}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, shadowed, nil
	}
	if err != nil {
		return nil, nil, nil, err
	}
	var installed []pluginRow
	var rejected []string
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, nil, nil, err
		}
		name := entry.Name()
		if name == "" || strings.HasPrefix(name, ".") {
			continue
		}
		if _, taken := skip[name]; taken {
			continue
		}
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil {
			return nil, nil, nil, err
		}
		if !info.IsDir() {
			continue
		}
		present, err := manifestPresent(path)
		if err != nil {
			return nil, nil, nil, err
		}
		if present {
			shadowed[name] = struct{}{}
		}
		row, reason, err := readPlugin(path, name, disabled, known)
		if err != nil {
			return nil, nil, nil, err
		}
		if reason == "无 manifest.json" && !reportMissing {
			continue
		}
		if reason != "" {
			label := name
			if source == "全局" {
				label = "全局 " + name
			}
			rejected = append(rejected, label+"："+reason)
			continue
		}
		row.Source = source
		row.EnablementName = thirdPartyPrefix + name
		installed = append(installed, row)
	}
	return installed, rejected, shadowed, nil
}

func manifestPresent(dir string) (bool, error) {
	_, err := os.Stat(filepath.Join(dir, "manifest.json"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func readPlugin(dir, folder string, disabled map[string]struct{}, known bool) (pluginRow, string, error) {
	path := filepath.Join(dir, "manifest.json")
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return pluginRow{}, "无 manifest.json", nil
	}
	if err != nil {
		return pluginRow{}, "", err
	}
	if !info.Mode().IsRegular() {
		return pluginRow{}, "manifest.json 不是常规文件", nil
	}
	if info.Size() > manifestMaxBytes {
		return pluginRow{}, "manifest.json 超过 1 MiB", nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return pluginRow{}, "", err
	}
	doc, ok := parseManifest(raw)
	if !ok {
		return pluginRow{}, "manifest.json 不是 JSON 对象", nil
	}
	return pluginFromManifest(folder, doc, disabled, known), "", nil
}

type manifestDoc struct {
	DisplayName json.RawMessage `json:"display_name"`
	Version     json.RawMessage `json:"version"`
	Description json.RawMessage `json:"description"`
	MinClient   json.RawMessage `json:"minimum_client_version"`
	Requires    json.RawMessage `json:"requires"`
	Depends     json.RawMessage `json:"dependencies"`
	JS          json.RawMessage `json:"js"`
	CSS         json.RawMessage `json:"css"`
	Hooks       json.RawMessage `json:"hooks"`
}

func parseManifest(raw []byte) (manifestDoc, bool) {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	var body json.RawMessage
	if err := dec.Decode(&body); err != nil || dec.More() {
		return manifestDoc{}, false
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" || trimmed[0] != '{' {
		return manifestDoc{}, false
	}
	var doc manifestDoc
	if json.Unmarshal(body, &doc) != nil {
		return manifestDoc{}, false
	}
	return doc, true
}

func pluginFromManifest(folder string, doc manifestDoc, disabled map[string]struct{}, known bool) pluginRow {
	name := folder
	if text, ok := jsonString(doc.DisplayName); ok && strings.TrimSpace(text) != "" {
		name = strings.TrimSpace(text)
	}
	version := "未声明"
	if text, ok := jsonString(doc.Version); ok && text != "" {
		version = text
	}
	purpose := "清单未声明用途"
	if text, ok := jsonString(doc.Description); ok && strings.TrimSpace(text) != "" {
		purpose = clip(strings.TrimSpace(text), 240)
	}
	enablement := "启用未知"
	if known {
		enablement = "已启用"
		if _, off := disabled[thirdPartyPrefix+folder]; off {
			enablement = "已禁用"
		}
	}
	return pluginRow{
		Folder: folder, Name: name, Version: version, Purpose: purpose,
		Enablement: enablement, Limits: clip(limitsOf(doc), 400),
	}
}

func limitsOf(doc manifestDoc) string {
	parts := []string{"原生界面不加载、不注入、不改写扩展。未在本机验证能否运行。"}
	if text, ok := jsonString(doc.MinClient); ok && text != "" {
		parts = append(parts, "清单声明 minimum_client_version "+text+"，未核对当前客户端。")
	}
	parts = append(parts, fieldLimit("requires", doc.Requires)...)
	parts = append(parts, fieldLimit("dependencies", doc.Depends)...)
	if declared, bad := entryDeclared(doc.JS); bad {
		parts = append(parts, "js 字段不是字符串或字符串数组，未采用。")
	} else if declared {
		parts = append(parts, "声明了 js 入口，未读取脚本。")
	}
	if declared, bad := entryDeclared(doc.CSS); bad {
		parts = append(parts, "css 字段不是字符串或字符串数组，未采用。")
	} else if declared {
		parts = append(parts, "声明了 css 入口，未读取样式。")
	}
	if text := hookLimit(doc.Hooks); text != "" {
		parts = append(parts, text)
	}
	return strings.Join(parts, "")
}

func hookLimit(raw json.RawMessage) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return ""
	}
	if trimmed == "null" || trimmed[0] != '{' {
		return "hooks 不是对象，未采用。"
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return "hooks 不是对象，未采用。"
	}
	if len(obj) == 0 {
		return ""
	}
	keys := make([]string, 0, len(obj))
	for key := range obj {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return "钩子 " + strings.Join(keys, "、") + "。"
}

func fieldLimit(name string, raw json.RawMessage) []string {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	items, ok := stringList(raw)
	if !ok {
		return []string{name + " 不是字符串数组，未采用。"}
	}
	if len(items) == 0 {
		return nil
	}
	return []string{name + " " + strings.Join(items, "、") + "。"}
}

func entryDeclared(raw json.RawMessage) (bool, bool) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return false, false
	}
	if _, ok := jsonString(raw); ok {
		return true, false
	}
	items, ok := stringList(raw)
	if !ok {
		return false, true
	}
	return len(items) > 0, false
}

func jsonString(raw json.RawMessage) (string, bool) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return "", false
	}
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return "", false
	}
	return text, true
}

func stringList(raw json.RawMessage) ([]string, bool) {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil, false
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		text, ok := jsonString(item)
		if !ok {
			return nil, false
		}
		out = append(out, text)
	}
	return out, true
}

func clip(text string, n int) string {
	runes := []rune(text)
	if len(runes) <= n {
		return text
	}
	return string(runes[:n]) + "…"
}

func listStorePackages(root string) ([]string, error) {
	dir := filepath.Join(filepath.Dir(root), "_tauritavern", "extension-store")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if name == "" || strings.HasPrefix(name, ".") || !entry.IsDir() {
			continue
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names, nil
}

func readDisablement(path string) (map[string]struct{}, bool, string, helperScripts, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, "未找到 settings.json，不判断启用状态", unknownScripts("未找到 settings.json，不判断脚本状态"), nil
	}
	if err != nil {
		return nil, false, "", helperScripts{}, err
	}
	defer file.Close()
	names, known, note, scripts := readDisabledExtensions(file)
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}
	return set, known, note, scripts, nil
}

func readDisabledExtensions(r io.Reader) ([]string, bool, string, helperScripts) {
	const bad = "settings.json 无法读取 extension_settings.disabledExtensions，不判断启用状态"
	unread := unknownScripts("settings.json 无法读取 tavern_helper.script，不判断脚本状态")
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, false, bad, unread
	}
	found := false
	var names []string
	known := false
	note := "settings.json 没有 extension_settings，不判断启用状态"
	scripts := unknownScripts("settings.json 没有 extension_settings，不判断脚本状态")
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, false, bad, unread
		}
		name, _ := key.(string)
		if name != "extension_settings" {
			if skipJSON(dec) != nil {
				return nil, false, bad, unread
			}
			continue
		}
		found = true
		names, known, note, scripts, err = readExtensionSettings(dec)
		if err != nil {
			return nil, false, bad, unread
		}
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim('}') || dec.More() {
		return nil, false, bad, unread
	}
	if !found {
		return nil, false, "settings.json 没有 extension_settings，不判断启用状态", unknownScripts("settings.json 没有 extension_settings，不判断脚本状态")
	}
	return names, known, note, scripts
}

func readExtensionSettings(dec *json.Decoder) ([]string, bool, string, helperScripts, error) {
	const bad = "settings.json 无法读取 extension_settings.disabledExtensions，不判断启用状态"
	tok, err := dec.Token()
	if err != nil {
		return nil, false, bad, helperScripts{}, err
	}
	if tok != json.Delim('{') {
		if err := skipFromToken(dec, tok); err != nil {
			return nil, false, bad, helperScripts{}, err
		}
		return nil, false, "extension_settings 不是对象，不判断启用状态", unknownScripts("extension_settings 不是对象，不判断脚本状态"), nil
	}
	found := false
	var names []string
	known := false
	note := "extension_settings 没有 disabledExtensions，不判断启用状态"
	scripts := unknownScripts("没有 tavern_helper.script")
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, false, bad, helperScripts{}, err
		}
		name, _ := key.(string)
		switch name {
		case "disabledExtensions":
			found = true
			names, known, note, err = readDisabledValue(dec)
		case "tavern_helper":
			scripts, err = readTavernHelper(dec)
		default:
			err = skipJSON(dec)
		}
		if err != nil {
			return nil, false, bad, helperScripts{}, err
		}
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim('}') {
		return nil, false, bad, helperScripts{}, err
	}
	if !found {
		return nil, false, "extension_settings 没有 disabledExtensions，不判断启用状态", scripts, nil
	}
	return names, known, note, scripts, nil
}

func unknownScripts(note string) helperScripts {
	return helperScripts{Main: "未知", Presets: "未知", Characters: "未知", ListNote: note}
}

func readTavernHelper(dec *json.Decoder) (helperScripts, error) {
	tok, err := dec.Token()
	if err != nil {
		return helperScripts{}, err
	}
	if tok != json.Delim('{') {
		if err := skipFromToken(dec, tok); err != nil {
			return helperScripts{}, err
		}
		return unknownScripts("tavern_helper 不是对象"), nil
	}
	out := unknownScripts("tavern_helper 没有 script")
	found := false
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return helperScripts{}, err
		}
		name, _ := key.(string)
		if name != "script" {
			if err := skipJSON(dec); err != nil {
				return helperScripts{}, err
			}
			continue
		}
		found = true
		out, err = readHelperScript(dec)
		if err != nil {
			return helperScripts{}, err
		}
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim('}') {
		return helperScripts{}, err
	}
	if !found {
		return unknownScripts("tavern_helper 没有 script"), nil
	}
	return out, nil
}

func readHelperScript(dec *json.Decoder) (helperScripts, error) {
	tok, err := dec.Token()
	if err != nil {
		return helperScripts{}, err
	}
	if tok != json.Delim('{') {
		if err := skipFromToken(dec, tok); err != nil {
			return helperScripts{}, err
		}
		return unknownScripts("script 不是对象"), nil
	}
	out := unknownScripts("没有 scripts")
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return helperScripts{}, err
		}
		name, _ := key.(string)
		switch name {
		case "enabled":
			out.Main, out.Presets, out.Characters, err = readScriptEnabled(dec)
		case "scripts":
			out.Items, out.ListKnown, out.ListNote, err = readScriptItems(dec)
		default:
			err = skipJSON(dec)
		}
		if err != nil {
			return helperScripts{}, err
		}
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim('}') {
		return helperScripts{}, err
	}
	return out, nil
}

func readScriptEnabled(dec *json.Decoder) (string, string, string, error) {
	tok, err := dec.Token()
	if err != nil {
		return "", "", "", err
	}
	if tok != json.Delim('{') {
		if err := skipFromToken(dec, tok); err != nil {
			return "", "", "", err
		}
		return "未知", "未知", "未知", nil
	}
	main, presets, characters := "未知", "未知", "未知"
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return "", "", "", err
		}
		name, _ := key.(string)
		switch name {
		case "global":
			main, err = readSwitch(dec)
		case "presets":
			presets, err = readGroupCount(dec)
		case "characters":
			characters, err = readGroupCount(dec)
		default:
			err = skipJSON(dec)
		}
		if err != nil {
			return "", "", "", err
		}
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim('}') {
		return "", "", "", err
	}
	return main, presets, characters, nil
}

func readSwitch(dec *json.Decoder) (string, error) {
	tok, err := dec.Token()
	if err != nil {
		return "", err
	}
	value, ok := tok.(bool)
	if !ok {
		if err := skipFromToken(dec, tok); err != nil {
			return "", err
		}
		return "未知", nil
	}
	if value {
		return "开", nil
	}
	return "关", nil
}

func readGroupCount(dec *json.Decoder) (string, error) {
	tok, err := dec.Token()
	if err != nil {
		return "", err
	}
	if tok != json.Delim('[') {
		if err := skipFromToken(dec, tok); err != nil {
			return "", err
		}
		return "未知", nil
	}
	n := 0
	bad := false
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		if _, ok := tok.(string); ok {
			n++
			continue
		}
		bad = true
		if err := skipFromToken(dec, tok); err != nil {
			return "", err
		}
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim(']') {
		return "", err
	}
	if bad {
		return "未知", nil
	}
	return fmt.Sprintf("%d 项", n), nil
}

func readScriptItems(dec *json.Decoder) ([]helperScript, bool, string, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, false, "", err
	}
	if tok != json.Delim('[') {
		if err := skipFromToken(dec, tok); err != nil {
			return nil, false, "", err
		}
		return nil, false, "scripts 不是数组", nil
	}
	var items []helperScript
	for dec.More() {
		item, err := readScriptItem(dec)
		if err != nil {
			return nil, false, "", err
		}
		items = append(items, item)
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim(']') {
		return nil, false, "", err
	}
	return items, true, "", nil
}

func readScriptItem(dec *json.Decoder) (helperScript, error) {
	tok, err := dec.Token()
	if err != nil {
		return helperScript{}, err
	}
	if tok != json.Delim('{') {
		if err := skipFromToken(dec, tok); err != nil {
			return helperScript{}, err
		}
		return helperScript{Name: "未知", Item: "未知"}, nil
	}
	row := helperScript{Name: "未知", Item: "未知"}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return helperScript{}, err
		}
		name, _ := key.(string)
		switch name {
		case "name":
			row.Name, err = readScriptName(dec)
		case "enabled":
			row.Item, err = readSwitch(dec)
		default:
			err = skipJSON(dec)
		}
		if err != nil {
			return helperScript{}, err
		}
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim('}') {
		return helperScript{}, err
	}
	return row, nil
}

func readScriptName(dec *json.Decoder) (string, error) {
	tok, err := dec.Token()
	if err != nil {
		return "", err
	}
	text, ok := tok.(string)
	if !ok {
		if err := skipFromToken(dec, tok); err != nil {
			return "", err
		}
		return "未知", nil
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "未知", nil
	}
	return clip(text, 80), nil
}

func readDisabledValue(dec *json.Decoder) ([]string, bool, string, error) {
	const bad = "settings.json 无法读取 extension_settings.disabledExtensions，不判断启用状态"
	const wrong = "disabledExtensions 不是字符串数组，不判断启用状态"
	tok, err := dec.Token()
	if err != nil {
		return nil, false, bad, err
	}
	if tok != json.Delim('[') {
		if err := skipFromToken(dec, tok); err != nil {
			return nil, false, bad, err
		}
		return nil, false, wrong, nil
	}
	var names []string
	badItem := false
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, false, bad, err
		}
		text, ok := tok.(string)
		if !ok {
			badItem = true
			if err := skipFromToken(dec, tok); err != nil {
				return nil, false, bad, err
			}
			continue
		}
		names = append(names, text)
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim(']') {
		return nil, false, bad, err
	}
	if badItem {
		return nil, false, wrong, nil
	}
	return names, true, "", nil
}

func skipJSON(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	return skipFromToken(dec, tok)
}

func skipFromToken(dec *json.Decoder, tok json.Token) error {
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		for dec.More() {
			if _, err := dec.Token(); err != nil {
				return err
			}
			if err := skipJSON(dec); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil {
			return err
		}
		if end != json.Delim('}') {
			return errors.New("JSON 对象未闭合")
		}
		return nil
	case '[':
		for dec.More() {
			if err := skipJSON(dec); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil {
			return err
		}
		if end != json.Delim(']') {
			return errors.New("JSON 数组未闭合")
		}
		return nil
	default:
		return errors.New("意外的 JSON 分隔符")
	}
}

func officialLaunchRefusal(root string) string {
	if _, err := officialLaunchPlan(root); err != nil {
		return err.Error()
	}
	return ""
}

func officialLaunchArgs(root string) ([]string, bool) {
	argv, err := officialLaunchPlan(root)
	if err != nil {
		return nil, false
	}
	return argv, true
}

func officialLaunchPlan(root string) ([]string, error) {
	return launchArgsFor(root, "")
}

func openOfficialExtensionHost(root string) error {
	argv, err := officialLaunchPlan(root)
	if err != nil {
		return err
	}
	return runLaunch(argv)
}

func runLaunch(argv []string) error {
	if err := exec.Command(argv[0], argv[1:]...).Run(); err != nil {
		return errors.New(launchFailed)
	}
	return nil
}

func launchArgsFor(root, appRoot string) ([]string, error) {
	if runtime.GOOS != "darwin" {
		return nil, errors.New(launchUnsupported)
	}
	if strings.TrimSpace(appRoot) == "" {
		return nil, errors.New(launchUnconfirmed)
	}
	official, err := effectiveDefaultUser(appRoot)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, errors.New(launchRootMissing)
	}
	if filepath.Clean(root) != official {
		return nil, errors.New(launchWrongRoot)
	}
	return []string{"/usr/bin/open", "-b", officialBundleID}, nil
}

func effectiveDefaultUser(appRoot string) (string, error) {
	info, err := os.Stat(appRoot)
	if err != nil || !info.IsDir() {
		return "", errors.New(launchUnconfirmed)
	}
	configPath := filepath.Join(appRoot, runtimeConfigName)
	info, err = os.Stat(configPath)
	var dataRoot string
	if errors.Is(err, os.ErrNotExist) {
		dataRoot = filepath.Join(appRoot, "data")
	} else if err != nil || !info.Mode().IsRegular() || info.Size() > runtimeConfigMaxBytes {
		return "", errors.New(launchDataUnknown)
	} else {
		raw, err := readRuntimeConfig(configPath)
		if err != nil {
			return "", err
		}
		dataRoot, err = dataRootFromRuntime(raw)
		if err != nil {
			return "", err
		}
	}
	user := filepath.Join(dataRoot, "default-user")
	info, err = os.Stat(user)
	if err != nil || !info.IsDir() {
		return "", errors.New(launchMissingUser)
	}
	return filepath.Clean(user), nil
}

func readRuntimeConfig(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New(launchDataUnknown)
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, runtimeConfigMaxBytes+1))
	if err != nil || int64(len(raw)) > runtimeConfigMaxBytes {
		return nil, errors.New(launchDataUnknown)
	}
	return raw, nil
}

func dataRootFromRuntime(raw []byte) (string, error) {
	var cfg struct {
		Version   *int            `json:"version"`
		DataRoot  *string         `json:"data_root"`
		Migration json.RawMessage `json:"migration"`
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if err := dec.Decode(&cfg); err != nil || dec.More() || cfg.DataRoot == nil {
		return "", errors.New(launchDataUnknown)
	}
	version := 1
	if cfg.Version != nil {
		version = *cfg.Version
	}
	if version != 1 {
		return "", errors.New(launchDataUnknown)
	}
	dataRoot := filepath.Clean(*cfg.DataRoot)
	if !filepath.IsAbs(dataRoot) {
		return "", errors.New(launchDataUnknown)
	}
	migration := strings.TrimSpace(string(cfg.Migration))
	if migration == "" || migration == "null" {
		return dataRoot, nil
	}
	if !strings.HasPrefix(migration, "{") {
		return "", errors.New(launchDataUnknown)
	}
	var pending struct {
		From *string `json:"from"`
	}
	if json.Unmarshal(cfg.Migration, &pending) != nil || pending.From == nil {
		return "", errors.New(launchDataUnknown)
	}
	source := filepath.Clean(*pending.From)
	if !filepath.IsAbs(source) {
		return "", errors.New(launchDataUnknown)
	}
	_, err := os.Stat(source)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return "", errors.New(launchPending)
	}
	info, err := os.Stat(filepath.Join(dataRoot, "default-user"))
	if err != nil || !info.IsDir() {
		return "", errors.New(launchPending)
	}
	return dataRoot, nil
}
