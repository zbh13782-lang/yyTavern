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
	thirdPartyPrefix = "third-party/"
	manifestMaxBytes = 1 << 20
	officialBundleID = "com.tauritavern.client"
)

type pluginPage struct {
	Root           string
	Installed      []pluginRow
	EnabledKnown   bool
	EnablementNote string
	Rejected       []string
	StorePackages  []string
}

type pluginRow struct {
	Folder, Name, Version, Purpose, Enablement, Limits string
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
		if !officialLaunchAllowed(page.Root) {
			ui.Text("当前不是正式数据目录，不会打开正式库。").Style(muted, s.Padding(0, 20))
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
					ui.Text(row.Folder).Style(muted, s.MaxLines(1))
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
	disabled, known, note, err := readDisablement(filepath.Join(root, "settings.json"))
	if err != nil {
		return pluginPage{}, err
	}
	page.EnabledKnown = known
	page.EnablementNote = note
	installed, rejected, err := readInstalled(ctx, filepath.Join(root, "extensions"), disabled, known)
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

func readInstalled(ctx context.Context, dir string, disabled map[string]struct{}, known bool) ([]pluginRow, []string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var installed []pluginRow
	var rejected []string
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		name := entry.Name()
		if name == "" || strings.HasPrefix(name, ".") {
			continue
		}
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err != nil {
			return nil, nil, err
		}
		if !info.IsDir() {
			continue
		}
		row, reason, err := readPlugin(path, name, disabled, known)
		if err != nil {
			return nil, nil, err
		}
		if reason != "" {
			rejected = append(rejected, name+"："+reason)
			continue
		}
		installed = append(installed, row)
	}
	slices.SortFunc(installed, func(a, b pluginRow) int { return strings.Compare(a.Folder, b.Folder) })
	slices.Sort(rejected)
	return installed, rejected, nil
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
	DisplayName json.RawMessage            `json:"display_name"`
	Version     json.RawMessage            `json:"version"`
	Description json.RawMessage            `json:"description"`
	MinClient   json.RawMessage            `json:"minimum_client_version"`
	Requires    json.RawMessage            `json:"requires"`
	Depends     json.RawMessage            `json:"dependencies"`
	JS          json.RawMessage            `json:"js"`
	CSS         json.RawMessage            `json:"css"`
	Hooks       map[string]json.RawMessage `json:"hooks"`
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
	if len(doc.Hooks) > 0 {
		keys := make([]string, 0, len(doc.Hooks))
		for key := range doc.Hooks {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		parts = append(parts, "钩子 "+strings.Join(keys, "、")+"。")
	}
	return strings.Join(parts, "")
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

func readDisablement(path string) (map[string]struct{}, bool, string, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, "未找到 settings.json，不判断启用状态", nil
	}
	if err != nil {
		return nil, false, "", err
	}
	defer file.Close()
	names, known, note := readDisabledExtensions(file)
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}
	return set, known, note, nil
}

func readDisabledExtensions(r io.Reader) ([]string, bool, string) {
	const bad = "settings.json 无法读取 extension_settings.disabledExtensions，不判断启用状态"
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, false, bad
	}
	found := false
	var names []string
	known := false
	note := "settings.json 没有 extension_settings，不判断启用状态"
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, false, bad
		}
		name, _ := key.(string)
		if name != "extension_settings" {
			if skipJSON(dec) != nil {
				return nil, false, bad
			}
			continue
		}
		found = true
		names, known, note, err = readExtensionSettings(dec)
		if err != nil {
			return nil, false, bad
		}
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim('}') || dec.More() {
		return nil, false, bad
	}
	if !found {
		return nil, false, "settings.json 没有 extension_settings，不判断启用状态"
	}
	return names, known, note
}

func readExtensionSettings(dec *json.Decoder) ([]string, bool, string, error) {
	const bad = "settings.json 无法读取 extension_settings.disabledExtensions，不判断启用状态"
	tok, err := dec.Token()
	if err != nil {
		return nil, false, bad, err
	}
	if tok != json.Delim('{') {
		if err := skipFromToken(dec, tok); err != nil {
			return nil, false, bad, err
		}
		return nil, false, "extension_settings 不是对象，不判断启用状态", nil
	}
	found := false
	var names []string
	known := false
	note := "extension_settings 没有 disabledExtensions，不判断启用状态"
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, false, bad, err
		}
		name, _ := key.(string)
		if name != "disabledExtensions" {
			if err := skipJSON(dec); err != nil {
				return nil, false, bad, err
			}
			continue
		}
		found = true
		names, known, note, err = readDisabledValue(dec)
		if err != nil {
			return nil, false, bad, err
		}
	}
	end, err := dec.Token()
	if err != nil || end != json.Delim('}') {
		return nil, false, bad, err
	}
	if !found {
		return nil, false, "extension_settings 没有 disabledExtensions，不判断启用状态", nil
	}
	return names, known, note, nil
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

func officialDefaultUser() (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	return filepath.Clean(filepath.Join(home, "Library", "Application Support", officialBundleID, "data", "default-user")), true
}

func officialLaunchAllowed(root string) bool {
	_, ok := officialLaunchArgs(root)
	return ok
}

func officialLaunchArgs(root string) ([]string, bool) {
	if runtime.GOOS != "darwin" {
		return nil, false
	}
	official, ok := officialDefaultUser()
	if !ok || filepath.Clean(root) != official {
		return nil, false
	}
	return []string{"/usr/bin/open", "-b", officialBundleID}, true
}

func openOfficialExtensionHost(root string) error {
	argv, ok := officialLaunchArgs(root)
	if !ok {
		return errors.New("当前数据目录不是已安装 TauriTavern 的 default-user，未打开正式库")
	}
	return exec.Command(argv[0], argv[1:]...).Run()
}
