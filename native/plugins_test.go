package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func writePluginFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func rowByFolder(page pluginPage, folder string) pluginRow {
	for _, row := range page.Installed {
		if row.Folder == folder {
			return row
		}
	}
	return pluginRow{}
}

func TestLoadPlugins(t *testing.T) {
	root := t.TempDir()
	dataRoot := filepath.Dir(root)
	writePluginFile(t, root, "extensions/Stop/manifest.json", `{
		"display_name":"示例扩展","version":"1.2.3","description":"用于测试的说明",
		"minimum_client_version":"1.13.0","js":"index.js","requires":["extras"],
		"hooks":{"activate":"doNotShowThisFunctionName"},"updata":"SECRET_MANIFEST_MARKER"
	}`)
	writePluginFile(t, root, "extensions/Stop/index.js", "SECRET_SCRIPT_MARKER")
	writePluginFile(t, root, "extensions/On/manifest.json", `{"display_name":"普通扩展","version":9}`)
	writePluginFile(t, root, "extensions/memory/manifest.json", `{"display_name":"同名目录","version":"0.1.0"}`)
	writePluginFile(t, root, "extensions/On/nested/manifest.json", `{"display_name":"嵌套","version":"1"}`)
	writePluginFile(t, root, "extensions/broken/manifest.json", `[]`)
	writePluginFile(t, root, "extensions/empty/.gitkeep", "")
	writePluginFile(t, root, "extensions/.hidden/manifest.json", `{"display_name":"隐藏","version":"1"}`)
	writePluginFile(t, root, "extensions/not-a-plugin.txt", `{"display_name":"文件","version":"1"}`)
	writePluginFile(t, root, "settings.json", `{
		"apiKey":"SECRET_SETTINGS_MARKER",
		"extension_settings":{"blob":"SECRET_SETTINGS_MARKER","disabledExtensions":["memory","Off","third-party/Stop","third-party/tt-autopull"]},
		"after":"SECRET_SETTINGS_MARKER"
	}`)
	writePluginFile(t, dataRoot, "_tauritavern/extension-store/pkg-store/kv/secret.txt", "SECRET_STORE_MARKER")
	writePluginFile(t, dataRoot, "_tauritavern/extension-store/.hidden-pkg/note.txt", "SECRET_STORE_MARKER")

	page, err := loadPluginPage(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	blob := fmt.Sprintf("%+v", page)
	for _, marker := range []string{"SECRET_SETTINGS_MARKER", "SECRET_SCRIPT_MARKER", "SECRET_STORE_MARKER", "SECRET_MANIFEST_MARKER", "doNotShowThisFunctionName", "tt-autopull", "嵌套", "隐藏"} {
		if strings.Contains(blob, marker) {
			t.Fatalf("结果包含不该读取或列出的内容 %s\n%s", marker, blob)
		}
	}
	if !page.EnabledKnown || page.EnablementNote != "" {
		t.Fatalf("启用状态 %+v", page)
	}
	if got := rowByFolder(page, "Stop"); got.Name != "示例扩展" || got.Version != "1.2.3" || got.Purpose != "用于测试的说明" || got.Enablement != "已禁用" || !strings.Contains(got.Limits, "minimum_client_version 1.13.0") || !strings.Contains(got.Limits, "未在本机验证能否运行") || !strings.Contains(got.Limits, "钩子 activate") {
		t.Fatalf("%+v", got)
	}
	if got := rowByFolder(page, "On"); got.Name != "普通扩展" || got.Version != "未声明" || got.Purpose != "清单未声明用途" || got.Enablement != "已启用" {
		t.Fatalf("%+v", got)
	}
	if got := rowByFolder(page, "memory"); got.Enablement != "已启用" || got.Name != "同名目录" {
		t.Fatalf("内置同名被误判 %+v", got)
	}
	if len(page.Installed) != 3 || strings.Join(page.Rejected, "|") != "broken：manifest.json 不是 JSON 对象|empty：无 manifest.json" {
		t.Fatalf("%+v", page)
	}
	if strings.Join(page.StorePackages, ",") != "pkg-store" {
		t.Fatal(page.StorePackages)
	}
	argv, ok := officialLaunchArgs(root)
	if ok || argv != nil {
		t.Fatalf("临时目录允许打开正式库 %v", argv)
	}

	writePluginFile(t, root, "settings.json", `{"extension_settings":`)
	broken, err := loadPluginPage(t.Context(), root)
	if err != nil || broken.EnabledKnown || broken.EnablementNote == "" || rowByFolder(broken, "Stop").Enablement != "启用未知" {
		t.Fatalf("%v %+v", err, broken)
	}
	if err := os.Remove(filepath.Join(root, "settings.json")); err != nil {
		t.Fatal(err)
	}
	missing, err := loadPluginPage(t.Context(), root)
	if err != nil || missing.EnabledKnown || missing.EnablementNote != "未找到 settings.json，不判断启用状态" {
		t.Fatalf("%v %+v", err, missing)
	}
}

func TestPluginsPage(t *testing.T) {
	root := t.TempDir()
	writePluginFile(t, root, "extensions/Stop/manifest.json", `{"display_name":"示例扩展","version":"1.2.3","description":"用于测试的说明","js":"index.js"}`)
	writePluginFile(t, root, "extensions/Stop/index.js", "SECRET_SCRIPT_MARKER")
	writePluginFile(t, root, "extensions/On/manifest.json", `{"display_name":"普通扩展","version":"9.9.9"}`)
	writePluginFile(t, root, "settings.json", `{"apiKey":"SECRET_SETTINGS_MARKER","extension_settings":{"disabledExtensions":["third-party/Stop"]}}`)
	writePluginFile(t, filepath.Dir(root), "_tauritavern/extension-store/pkg-store/kv/secret.txt", "SECRET_STORE_MARKER")

	w := ui.NewTester(func() { pluginsPage(root) }, 1160, 820)
	defer w.Close()
	waitFor(t, w, "示例扩展")
	for _, text := range []string{"1.2.3", "9.9.9", "已安装", "已禁用", "已启用", "未验证", "已验证 0", "已安装 2", "已启用 1", "清单未声明用途", "pkg-store", launchUnconfirmed, "yyTavern 不运行这些扩展，也不改写清单、设置或脚本。"} {
		if !w.HasExactText(text) {
			t.Fatalf("未显示 %q，当前 %v", text, w.Texts())
		}
	}
	for _, marker := range []string{"SECRET_SCRIPT_MARKER", "SECRET_SETTINGS_MARKER", "SECRET_STORE_MARKER", "已请求打开 com.tauritavern.client"} {
		if w.HasText(marker) {
			t.Fatalf("界面出现 %s", marker)
		}
	}
	beforeClick := exactCount(w, launchUnconfirmed)
	if err := w.Click("打开原版扩展环境"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, w, launchUnconfirmed)
	if exactCount(w, launchUnconfirmed) != beforeClick+1 {
		t.Fatalf("点击后拒绝文案数量 %d", exactCount(w, launchUnconfirmed))
	}
	if w.HasText("已请求打开 com.tauritavern.client") {
		t.Fatal("临时目录触发了打开正式应用")
	}
}

func fileBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestHelperScripts(t *testing.T) {
	root := t.TempDir()
	longName := strings.Repeat("名", 80) + "SECRET_NAME_TAIL"
	writePluginFile(t, root, "extensions/Stop/manifest.json", `{"display_name":"示例扩展","version":"1.2.3","js":"index.js"}`)
	writePluginFile(t, root, "extensions/Stop/index.js", "SECRET_JS_MARKER")
	writePluginFile(t, root, "settings.json", `{
		"apiKey":"SECRET_SETTINGS_MARKER",
		"extension_settings":{
			"tavern_helper":{
				"listener":{"url":"https://secret.example/SECRET_URL"},
				"script":{
					"popuped":{"presets":["SECRET_POPUP"],"characters":["SECRET_POPUP_CHAR"]},
					"enabled":{"global":false,"presets":["SECRET_PRESET_NAME"],"characters":["SECRET_CHARACTER_NAME"]},
					"scripts":[
						{"name":"可见脚本","enabled":true,"type":"script","id":"SECRET_SCRIPT_ID","info":"http://secret.example/SECRET_INFO","content":"SECRET_SCRIPT_CONTENT","data":{"token":"SECRET_SCRIPT_DATA"},"button":{"buttons":[{"name":"SECRET_BUTTON","visible":true}]},"export_with":{"button":{"SECRET_EXPORT":true}}},
						{"name":"关闭脚本","enabled":false,"content":"SECRET_SCRIPT_CONTENT_2"},
						{"name":"缺开关脚本","info":"SECRET_INFO_2"},
						{"name":"   ","enabled":true},
						{"enabled":false,"content":"SECRET_NONAME"},
						{"name":7,"enabled":"SECRET_ENABLED_TEXT","content":"SECRET_BAD_ITEM"},
						"SECRET_ARRAY_ELEMENT",
						{"name":"`+longName+`","enabled":true}
					]
				}
			},
			"disabledExtensions":["third-party/Stop"]
		}
	}`)
	writePluginFile(t, filepath.Dir(root), "_tauritavern/extension-store/acu-shujuku/kv/secret.txt", "SECRET_STORE_MARKER")
	settingsPath := filepath.Join(root, "settings.json")
	manifestPath := filepath.Join(root, "extensions/Stop/manifest.json")
	scriptPath := filepath.Join(root, "extensions/Stop/index.js")
	storePath := filepath.Join(filepath.Dir(root), "_tauritavern/extension-store/acu-shujuku/kv/secret.txt")
	before := map[string][]byte{
		settingsPath: fileBytes(t, settingsPath),
		manifestPath: fileBytes(t, manifestPath),
		scriptPath:   fileBytes(t, scriptPath),
		storePath:    fileBytes(t, storePath),
	}

	page, err := loadPluginPage(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	blob := fmt.Sprintf("%+v", page)
	for _, marker := range []string{
		"SECRET_SETTINGS_MARKER", "SECRET_URL", "SECRET_POPUP", "SECRET_POPUP_CHAR",
		"SECRET_PRESET_NAME", "SECRET_CHARACTER_NAME", "SECRET_BUTTON", "SECRET_SCRIPT_CONTENT",
		"SECRET_SCRIPT_DATA", "SECRET_SCRIPT_ID", "SECRET_INFO", "SECRET_EXPORT",
		"SECRET_SCRIPT_CONTENT_2", "SECRET_INFO_2", "SECRET_NONAME", "SECRET_ENABLED_TEXT",
		"SECRET_BAD_ITEM", "SECRET_ARRAY_ELEMENT", "SECRET_NAME_TAIL", "SECRET_JS_MARKER",
		"SECRET_STORE_MARKER", "https://secret.example",
	} {
		if strings.Contains(blob, marker) {
			t.Fatalf("结果包含 %s\n%s", marker, blob)
		}
	}
	if !page.EnabledKnown || page.EnablementNote != "" || rowByFolder(page, "Stop").Enablement != "已禁用" {
		t.Fatalf("清单启用 %+v", page)
	}
	if strings.Join(page.StorePackages, ",") != "acu-shujuku" {
		t.Fatal(page.StorePackages)
	}
	want := []helperScript{
		{"可见脚本", "开"},
		{"关闭脚本", "关"},
		{"缺开关脚本", "未知"},
		{"未知", "开"},
		{"未知", "关"},
		{"未知", "未知"},
		{"未知", "未知"},
		{clip(longName, 80), "开"},
	}
	got := page.Scripts
	if got.Main != "关" || got.Presets != "1 项" || got.Characters != "1 项" || got.ListNote != "" || !got.ListKnown || len(got.Items) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i, item := range want {
		if got.Items[i] != item || item.Name == "acu-shujuku" {
			t.Fatalf("条目 %d %+v", i, got.Items[i])
		}
	}

	w := ui.NewTester(func() { pluginsPage(root) }, 1160, 820)
	defer w.Close()
	waitFor(t, w, "可见脚本")
	for _, text := range []string{
		"主开关 关", "预设分组 1 项", "角色分组 1 项", "未执行",
		"单项 开", "单项 关", "单项 未知", "关闭脚本", "缺开关脚本",
		"已禁用", "已验证 0", "已安装 1", "已启用 0", "acu-shujuku",
		"脚本开关、清单禁用和实际执行互相独立。",
	} {
		if !w.HasExactText(text) {
			t.Fatalf("未显示 %q，当前 %v", text, w.Texts())
		}
	}
	for _, marker := range []string{"SECRET_SCRIPT_CONTENT", "SECRET_SCRIPT_ID", "SECRET_URL", "SECRET_PRESET_NAME", "SECRET_BUTTON", "SECRET_NAME_TAIL", "SECRET_JS_MARKER", "已请求打开 com.tauritavern.client"} {
		if w.HasText(marker) {
			t.Fatalf("界面出现 %s", marker)
		}
	}
	beforeClick := exactCount(w, launchUnconfirmed)
	if err := w.Click("打开原版扩展环境"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, w, launchUnconfirmed)
	if exactCount(w, launchUnconfirmed) != beforeClick+1 {
		t.Fatalf("点击后拒绝文案数量 %d", exactCount(w, launchUnconfirmed))
	}
	for path, wantBytes := range before {
		if !bytes.Equal(wantBytes, fileBytes(t, path)) {
			t.Fatalf("文件被改写 %s", path)
		}
	}
}

func TestHelperScriptShapes(t *testing.T) {
	cases := []struct {
		name, settings, main, presets, characters, note, enablement string
		listKnown, enabledKnown                                     bool
		items                                                       []helperScript
		markers                                                     []string
	}{
		{
			name: "no extension_settings", settings: `{"apiKey":"SECRET_SETTINGS_MARKER"}`,
			main: "未知", presets: "未知", characters: "未知",
			note:       "settings.json 没有 extension_settings，不判断脚本状态",
			enablement: "settings.json 没有 extension_settings，不判断启用状态",
			markers:    []string{"SECRET_SETTINGS_MARKER"},
		},
		{
			name: "extension_settings not object", settings: `{"extension_settings":[]}`,
			main: "未知", presets: "未知", characters: "未知",
			note:       "extension_settings 不是对象，不判断脚本状态",
			enablement: "extension_settings 不是对象，不判断启用状态",
		},
		{
			name: "no tavern_helper", settings: `{"extension_settings":{"disabledExtensions":[]}}`,
			main: "未知", presets: "未知", characters: "未知",
			note: "没有 tavern_helper.script", enabledKnown: true,
		},
		{
			name: "tavern_helper not object", settings: `{"extension_settings":{"disabledExtensions":[],"tavern_helper":[]}}`,
			main: "未知", presets: "未知", characters: "未知",
			note: "tavern_helper 不是对象", enabledKnown: true,
		},
		{
			name: "no script", settings: `{"extension_settings":{"disabledExtensions":[],"tavern_helper":{"render":{"enabled":true}}}}`,
			main: "未知", presets: "未知", characters: "未知",
			note: "tavern_helper 没有 script", enabledKnown: true,
		},
		{
			name: "script not object", settings: `{"extension_settings":{"disabledExtensions":[],"tavern_helper":{"script":[]}}}`,
			main: "未知", presets: "未知", characters: "未知",
			note: "script 不是对象", enabledKnown: true,
		},
		{
			name: "no scripts array", settings: `{"extension_settings":{"disabledExtensions":[],"tavern_helper":{"script":{"enabled":{"global":true}}}}}`,
			main: "开", presets: "未知", characters: "未知",
			note: "没有 scripts", enabledKnown: true,
		},
		{
			name: "bad layers", settings: `{"extension_settings":{"disabledExtensions":[],"tavern_helper":{"script":{"enabled":{"global":"SECRET_GLOBAL","presets":{"a":"SECRET_PRESET"},"characters":["SECRET_CHAR",1]},"scripts":{"name":"SECRET_NOT_ARRAY"}}}}}`,
			main: "未知", presets: "未知", characters: "未知",
			note:         "scripts 不是数组",
			enabledKnown: true,
			markers:      []string{"SECRET_GLOBAL", "SECRET_PRESET", "SECRET_CHAR", "SECRET_NOT_ARRAY"},
		},
		{
			name: "empty scripts", settings: `{"extension_settings":{"disabledExtensions":[],"tavern_helper":{"script":{"enabled":{"global":true,"presets":[],"characters":[]},"scripts":[]}}}}`,
			main: "开", presets: "0 项", characters: "0 项",
			listKnown: true, enabledKnown: true,
		},
		{
			name: "scripts without disable list", settings: `{"extension_settings":{"tavern_helper":{"script":{"enabled":{"global":true,"presets":["SECRET_PRESET_NAME"],"characters":[]},"scripts":[{"name":"仅脚本","enabled":true,"content":"SECRET_SCRIPT_CONTENT"}]}}}}`,
			main: "开", presets: "1 项", characters: "0 项",
			enablement: "extension_settings 没有 disabledExtensions，不判断启用状态",
			listKnown:  true, items: []helperScript{{"仅脚本", "开"}},
			markers: []string{"SECRET_PRESET_NAME", "SECRET_SCRIPT_CONTENT"},
		},
		{
			name: "bad disable list keeps scripts", settings: `{"extension_settings":{"disabledExtensions":{},"tavern_helper":{"script":{"enabled":{"global":false},"scripts":[{"name":"仍在","enabled":true}]}}}}`,
			main: "关", presets: "未知", characters: "未知",
			enablement: "disabledExtensions 不是字符串数组，不判断启用状态",
			listKnown:  true, items: []helperScript{{"仍在", "开"}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "settings.json")
			writePluginFile(t, root, "settings.json", tc.settings)
			before := fileBytes(t, path)
			page, err := loadPluginPage(t.Context(), root)
			if err != nil {
				t.Fatal(err)
			}
			if page.EnabledKnown != tc.enabledKnown || page.EnablementNote != tc.enablement {
				t.Fatalf("启用 known=%v note=%q", page.EnabledKnown, page.EnablementNote)
			}
			got := page.Scripts
			if got.Main != tc.main || got.Presets != tc.presets || got.Characters != tc.characters || got.ListNote != tc.note || got.ListKnown != tc.listKnown {
				t.Fatalf("%+v", got)
			}
			if len(got.Items) != len(tc.items) {
				t.Fatalf("条目 %+v", got.Items)
			}
			for i := range tc.items {
				if got.Items[i] != tc.items[i] {
					t.Fatalf("条目 %d %+v", i, got.Items[i])
				}
			}
			blob := fmt.Sprintf("%+v", page)
			for _, marker := range tc.markers {
				if strings.Contains(blob, marker) {
					t.Fatalf("结果包含 %s\n%s", marker, blob)
				}
			}
			if !bytes.Equal(before, fileBytes(t, path)) {
				t.Fatal("settings.json 被改写")
			}
		})
	}

	t.Run("truncated", func(t *testing.T) {
		root := t.TempDir()
		writePluginFile(t, root, "settings.json", `{"extension_settings":{"tavern_helper":{"script":{"enabled":{"global":true},"scripts":[{"name":"SECRET_PARTIAL_SCRIPT","enabled":true}]}},"disabledExtensions":`)
		page, err := loadPluginPage(t.Context(), root)
		if err != nil || page.EnabledKnown || len(page.Scripts.Items) != 0 || page.Scripts.Main != "未知" || page.Scripts.ListNote != "settings.json 无法读取 tavern_helper.script，不判断脚本状态" {
			t.Fatalf("%v %+v", err, page.Scripts)
		}
		if strings.Contains(fmt.Sprintf("%+v", page), "SECRET_PARTIAL_SCRIPT") {
			t.Fatalf("%+v", page)
		}
	})

	t.Run("content cut after disable list", func(t *testing.T) {
		root := t.TempDir()
		writePluginFile(t, root, "extensions/Stop/manifest.json", `{"display_name":"示例扩展","version":"1.2.3"}`)
		writePluginFile(t, root, "settings.json", `{"extension_settings":{"disabledExtensions":["third-party/Stop"],"tavern_helper":{"script":{"scripts":[{"name":"SECRET_CONTENT_CUT","content":"SECRET_HALF"`)
		page, err := loadPluginPage(t.Context(), root)
		if err != nil || page.EnabledKnown || page.EnablementNote != "settings.json 无法读取 extension_settings.disabledExtensions，不判断启用状态" || rowByFolder(page, "Stop").Enablement != "启用未知" {
			t.Fatalf("%v %+v", err, page)
		}
		if len(page.Scripts.Items) != 0 || page.Scripts.Main != "未知" || page.Scripts.ListNote != "settings.json 无法读取 tavern_helper.script，不判断脚本状态" {
			t.Fatalf("%+v", page.Scripts)
		}
		if strings.Contains(fmt.Sprintf("%+v", page), "SECRET_CONTENT_CUT") || strings.Contains(fmt.Sprintf("%+v", page), "SECRET_HALF") {
			t.Fatalf("%+v", page)
		}
	})

	t.Run("root cut after both fields", func(t *testing.T) {
		root := t.TempDir()
		writePluginFile(t, root, "extensions/Stop/manifest.json", `{"display_name":"示例扩展","version":"1.2.3"}`)
		writePluginFile(t, root, "settings.json", `{"extension_settings":{"disabledExtensions":["third-party/Stop"],"tavern_helper":{"script":{"enabled":{"global":false},"scripts":[{"name":"SECRET_ROOT_CUT","enabled":true}]}}}`)
		page, err := loadPluginPage(t.Context(), root)
		if err != nil || page.EnabledKnown || page.EnablementNote != "settings.json 无法读取 extension_settings.disabledExtensions，不判断启用状态" || rowByFolder(page, "Stop").Enablement != "启用未知" {
			t.Fatalf("%v %+v", err, page)
		}
		if len(page.Scripts.Items) != 0 || page.Scripts.Main != "未知" || page.Scripts.ListNote != "settings.json 无法读取 tavern_helper.script，不判断脚本状态" {
			t.Fatalf("%+v", page.Scripts)
		}
		if strings.Contains(fmt.Sprintf("%+v", page), "SECRET_ROOT_CUT") {
			t.Fatalf("%+v", page)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		page, err := loadPluginPage(t.Context(), t.TempDir())
		if err != nil || page.EnabledKnown || page.EnablementNote != "未找到 settings.json，不判断启用状态" || page.Scripts.ListNote != "未找到 settings.json，不判断脚本状态" || page.Scripts.Main != "未知" {
			t.Fatalf("%v %+v", err, page)
		}
	})

	t.Run("unknown ui", func(t *testing.T) {
		root := t.TempDir()
		writePluginFile(t, root, "extensions/Stop/manifest.json", `{"display_name":"示例扩展","version":"1.2.3"}`)
		writePluginFile(t, root, "settings.json", `{"extension_settings":{"disabledExtensions":["third-party/Stop"]}}`)
		path := filepath.Join(root, "settings.json")
		before := fileBytes(t, path)
		w := ui.NewTester(func() { pluginsPage(root) }, 1160, 820)
		defer w.Close()
		waitFor(t, w, "没有 tavern_helper.script")
		for _, text := range []string{"主开关 未知", "预设分组 未知", "角色分组 未知", "未执行", "已禁用"} {
			if !w.HasExactText(text) {
				t.Fatalf("未显示 %q，当前 %v", text, w.Texts())
			}
		}
		if w.HasExactText("没有脚本条目") {
			t.Fatal("缺失的脚本列表被显示成空列表")
		}
		if !bytes.Equal(before, fileBytes(t, path)) {
			t.Fatal("settings.json 被改写")
		}
	})
}

func TestExtensionDiscovery(t *testing.T) {
	data := t.TempDir()
	root := filepath.Join(data, "default-user")
	writePluginFile(t, root, "extensions/shared/manifest.json", `{"display_name":"本地共享","version":"1.0.0","updata":"SECRET_LOCAL_MANIFEST"}`)
	writePluginFile(t, root, "extensions/shared/index.js", "SECRET_LOCAL_SCRIPT")
	writePluginFile(t, root, "extensions/recovered/.gitkeep", "")
	writePluginFile(t, root, "extensions/deleted/.gitkeep", "")
	writePluginFile(t, root, "extensions/broken/manifest.json", `[]`)
	writePluginFile(t, data, "extensions/third-party/shared/manifest.json", `{"display_name":"全局共享","version":"9.0.0","updata":"SECRET_GLOBAL_MANIFEST"}`)
	writePluginFile(t, data, "extensions/third-party/shared/index.js", "SECRET_GLOBAL_SCRIPT")
	writePluginFile(t, data, "extensions/third-party/recovered/manifest.json", `{"display_name":"全局恢复","version":"2.0.0"}`)
	writePluginFile(t, data, "extensions/third-party/recovered/index.js", "SECRET_RECOVERED_SCRIPT")
	writePluginFile(t, data, "extensions/third-party/broken/manifest.json", `{"display_name":"全局坏清单","version":"3.0.0"}`)
	writePluginFile(t, data, "extensions/third-party/bad-global/manifest.json", `[]`)
	writePluginFile(t, data, "extensions/third-party/no-manifest/.gitkeep", "")
	writePluginFile(t, data, "extensions/third-party/.hidden/manifest.json", `{"display_name":"隐藏全局","version":"1"}`)
	writePluginFile(t, data, "extensions/third-party/not-dir.txt", `{"display_name":"全局文件","version":"1"}`)
	writePluginFile(t, data, "extensions/bundled/manifest.json", `{"display_name":"SECRET_BUNDLED","version":"1"}`)
	writePluginFile(t, data, "chats/secret.txt", "SECRET_PARENT")
	writePluginFile(t, root, "settings.json", `{"extension_settings":{"disabledExtensions":["third-party/shared","recovered"]}}`)

	page, err := loadPluginPage(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	blob := fmt.Sprintf("%+v", page)
	for _, marker := range []string{"SECRET_LOCAL_MANIFEST", "SECRET_LOCAL_SCRIPT", "SECRET_GLOBAL_MANIFEST", "SECRET_GLOBAL_SCRIPT", "SECRET_RECOVERED_SCRIPT", "SECRET_BUNDLED", "SECRET_PARENT", "全局共享", "全局坏清单", "隐藏全局", "全局文件"} {
		if strings.Contains(blob, marker) {
			t.Fatalf("结果包含 %s\n%s", marker, blob)
		}
	}
	shared := rowByFolder(page, "shared")
	if shared.Name != "本地共享" || shared.Source != "本地" || shared.EnablementName != "third-party/shared" || shared.Enablement != "已禁用" || shared.Version != "1.0.0" {
		t.Fatalf("%+v", shared)
	}
	recovered := rowByFolder(page, "recovered")
	if recovered.Name != "全局恢复" || recovered.Source != "全局" || recovered.EnablementName != "third-party/recovered" || recovered.Enablement != "已启用" || recovered.Version != "2.0.0" {
		t.Fatalf("%+v", recovered)
	}
	if len(page.Installed) != 2 || strings.Join(page.Rejected, "|") != "broken：manifest.json 不是 JSON 对象|deleted：无 manifest.json|recovered：无 manifest.json|全局 bad-global：manifest.json 不是 JSON 对象" {
		t.Fatalf("%+v", page)
	}

	plain := t.TempDir()
	writePluginFile(t, plain, "extensions/On/manifest.json", `{"display_name":"普通扩展","version":"1.0.0"}`)
	writePluginFile(t, filepath.Dir(plain), "extensions/third-party/Evil/manifest.json", `{"display_name":"SECRET_EVIL","version":"1"}`)
	writePluginFile(t, filepath.Dir(plain), "chats/secret.txt", "SECRET_PLAIN_PARENT")
	plainPage, err := loadPluginPage(t.Context(), plain)
	if err != nil {
		t.Fatal(err)
	}
	plainBlob := fmt.Sprintf("%+v", plainPage)
	if strings.Contains(plainBlob, "SECRET_EVIL") || strings.Contains(plainBlob, "SECRET_PLAIN_PARENT") || len(plainPage.Installed) != 1 || rowByFolder(plainPage, "On").Source != "本地" {
		t.Fatalf("%+v", plainPage)
	}

	w := ui.NewTester(func() { pluginsPage(root) }, 1160, 820)
	defer w.Close()
	waitFor(t, w, "本地共享")
	for _, text := range []string{"来源 本地", "来源 全局", "third-party/shared", "third-party/recovered", "全局恢复", "已禁用", "已启用", "未列入", "全局 bad-global：manifest.json 不是 JSON 对象"} {
		if !w.HasExactText(text) {
			t.Fatalf("未显示 %q，当前 %v", text, w.Texts())
		}
	}
	for _, marker := range []string{"SECRET_PARENT", "SECRET_GLOBAL_SCRIPT", "全局共享", "SECRET_BUNDLED"} {
		if w.HasText(marker) {
			t.Fatalf("界面出现 %s", marker)
		}
	}
}

func TestManifestHooks(t *testing.T) {
	root := t.TempDir()
	writePluginFile(t, root, "extensions/Arr/manifest.json", `{"display_name":"数组钩子","version":"1.0.0","hooks":["SECRET_HOOK"]}`)
	writePluginFile(t, root, "extensions/Str/manifest.json", `{"display_name":"字符串钩子","version":"1.0.0","hooks":"SECRET_HOOK_STR"}`)
	writePluginFile(t, root, "extensions/Nil/manifest.json", `{"display_name":"空钩子","version":"1.0.0","hooks":null}`)
	writePluginFile(t, root, "extensions/Obj/manifest.json", `{"display_name":"对象钩子","version":"1.0.0","hooks":{}}`)
	writePluginFile(t, root, "extensions/Bad/manifest.json", `[]`)
	page, err := loadPluginPage(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	blob := fmt.Sprintf("%+v", page)
	for _, marker := range []string{"SECRET_HOOK", "SECRET_HOOK_STR"} {
		if strings.Contains(blob, marker) {
			t.Fatalf("结果包含 %s\n%s", marker, blob)
		}
	}
	for _, folder := range []string{"Arr", "Str", "Nil"} {
		row := rowByFolder(page, folder)
		if row.Name == "" || row.Source != "本地" || row.EnablementName != "third-party/"+folder || !strings.Contains(row.Limits, "hooks 不是对象，未采用。") {
			t.Fatalf("%s %+v", folder, row)
		}
	}
	obj := rowByFolder(page, "Obj")
	if obj.Name != "对象钩子" || strings.Contains(obj.Limits, "hooks 不是对象") {
		t.Fatalf("%+v", obj)
	}
	if len(page.Installed) != 4 || strings.Join(page.Rejected, "|") != "Bad：manifest.json 不是 JSON 对象" {
		t.Fatalf("%+v", page)
	}
}

func exactCount(w *ui.Tester, text string) int {
	n := 0
	for _, item := range w.Texts() {
		if item == text {
			n++
		}
	}
	return n
}

func assertLaunchOK(t *testing.T, argv []string, err error) {
	t.Helper()
	if err != nil || len(argv) != 3 || argv[0] != "/usr/bin/open" || argv[1] != "-b" || argv[2] != officialBundleID {
		t.Fatalf("%v %v", err, argv)
	}
}

func assertLaunchError(t *testing.T, err error, want string, hidden ...string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Fatalf("got %v want %s", err, want)
	}
	for _, item := range hidden {
		if item != "" && strings.Contains(err.Error(), item) {
			t.Fatalf("错误含 %s", item)
		}
	}
}

func TestOfficialLaunch(t *testing.T) {
	if runtime.GOOS != "darwin" {
		app := t.TempDir()
		user := filepath.Join(app, "data", "default-user")
		if err := os.MkdirAll(user, 0700); err != nil {
			t.Fatal(err)
		}
		argv, err := launchArgsFor(user, app)
		if argv != nil || err == nil || err.Error() != launchUnsupported {
			t.Fatalf("%v %v", argv, err)
		}
		return
	}
	t.Setenv("TAURITAVERN_RUNTIME_MODE", "portable")

	app := t.TempDir()
	user := filepath.Join(app, "data", "default-user")
	if err := os.MkdirAll(user, 0700); err != nil {
		t.Fatal(err)
	}
	writePluginFile(t, app, "portable.flag", "SECRET_PORTABLE_FLAG")
	argv, err := launchArgsFor(user, app)
	assertLaunchOK(t, argv, err)
	for _, part := range argv {
		if strings.Contains(part, "SECRET_PORTABLE_FLAG") || strings.Contains(part, app) {
			t.Fatalf("%v", argv)
		}
	}
	argv, err = launchArgsFor(user+string(filepath.Separator)+".", app)
	assertLaunchOK(t, argv, err)

	other := t.TempDir()
	_, err = launchArgsFor(other, app)
	assertLaunchError(t, err, launchWrongRoot, app, other, user)

	missingRoot := filepath.Join(t.TempDir(), "missing-root")
	_, err = launchArgsFor(missingRoot, app)
	assertLaunchError(t, err, launchRootMissing, app, missingRoot)

	link := filepath.Join(t.TempDir(), "linked-user")
	if err := os.Symlink(user, link); err != nil {
		t.Fatal(err)
	}
	_, err = launchArgsFor(link, app)
	assertLaunchError(t, err, launchWrongRoot, app, link, user)

	_, err = launchArgsFor(user, "")
	assertLaunchError(t, err, launchUnconfirmed, app, user)
	_, err = launchArgsFor(user, "   ")
	assertLaunchError(t, err, launchUnconfirmed, app, user)
	_, err = launchArgsFor(user, filepath.Join(t.TempDir(), "no-app"))
	assertLaunchError(t, err, launchUnconfirmed, app, user)
	argv, ok := officialLaunchArgs(user)
	if ok || argv != nil {
		t.Fatalf("未传入安装根仍允许打开 %v", argv)
	}

	writePluginFile(t, app, runtimeConfigName, `{"data_root":"data"}`)
	_, err = launchArgsFor(user, app)
	assertLaunchError(t, err, launchDataUnknown, app, user)

	moved := t.TempDir()
	movedUser := filepath.Join(moved, "default-user")
	if err := os.MkdirAll(movedUser, 0700); err != nil {
		t.Fatal(err)
	}
	configured := filepath.Dir(moved) + "/extra/../" + filepath.Base(moved)
	writePluginFile(t, app, runtimeConfigName, fmt.Sprintf(`{"data_root":%q}`, configured))
	argv, err = launchArgsFor(movedUser, app)
	assertLaunchOK(t, argv, err)
	_, err = launchArgsFor(user, app)
	assertLaunchError(t, err, launchWrongRoot, app, user, moved)

	writePluginFile(t, app, runtimeConfigName, fmt.Sprintf(`{"version":2,"data_root":%q}`, moved))
	_, err = launchArgsFor(movedUser, app)
	assertLaunchError(t, err, launchDataUnknown, app, moved)

	writePluginFile(t, app, runtimeConfigName, fmt.Sprintf(`{"data_root":%q}`, moved))
	argv, err = launchArgsFor(movedUser, app)
	assertLaunchOK(t, argv, err)

	writePluginFile(t, app, runtimeConfigName, `{"data_root":`)
	_, err = launchArgsFor(movedUser, app)
	assertLaunchError(t, err, launchDataUnknown, app, moved)

	secret := "SECRET_RUNTIME_PATH"
	writePluginFile(t, app, runtimeConfigName, fmt.Sprintf(`{"data_root":%q,"migration_error":%q}`, moved, secret))
	argv, err = launchArgsFor(movedUser, app)
	assertLaunchOK(t, argv, err)
	for _, part := range argv {
		if strings.Contains(part, secret) {
			t.Fatal(part)
		}
	}

	from := filepath.Join(t.TempDir(), "migration-source")
	configPath := filepath.Join(app, runtimeConfigName)
	writePluginFile(t, app, runtimeConfigName, fmt.Sprintf(`{"version":1,"data_root":%q,"migration":{"from":%q},"migration_error":%q}`, moved, from, secret))
	before := fileBytes(t, configPath)
	argv, err = launchArgsFor(movedUser, app)
	assertLaunchOK(t, argv, err)
	if !bytes.Equal(before, fileBytes(t, configPath)) {
		t.Fatal("迁移标记被改写")
	}

	if err := os.MkdirAll(from, 0700); err != nil {
		t.Fatal(err)
	}
	_, err = launchArgsFor(movedUser, app)
	assertLaunchError(t, err, launchPending, app, moved, from, secret)
	if !bytes.Equal(before, fileBytes(t, configPath)) {
		t.Fatal("迁移标记被改写")
	}

	emptyData := t.TempDir()
	writePluginFile(t, app, runtimeConfigName, fmt.Sprintf(`{"data_root":%q,"migration":{"from":%q}}`, emptyData, filepath.Join(t.TempDir(), "absent-from")))
	_, err = launchArgsFor(filepath.Join(emptyData, "default-user"), app)
	assertLaunchError(t, err, launchPending, app, emptyData)

	fileUserRoot := t.TempDir()
	writePluginFile(t, fileUserRoot, "default-user", "not-a-directory")
	writePluginFile(t, app, runtimeConfigName, fmt.Sprintf(`{"data_root":%q}`, fileUserRoot))
	_, err = launchArgsFor(filepath.Join(fileUserRoot, "default-user"), app)
	assertLaunchError(t, err, launchMissingUser, app, fileUserRoot)

	if err := os.Remove(configPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(configPath, 0700); err != nil {
		t.Fatal(err)
	}
	_, err = launchArgsFor(user, app)
	assertLaunchError(t, err, launchDataUnknown, app, user)
	if err := os.RemoveAll(configPath); err != nil {
		t.Fatal(err)
	}
	raw := fmt.Sprintf(`{"version":1,"data_root":%q,"migration_error":"%s"}`, moved, strings.Repeat("x", runtimeConfigMaxBytes))
	if err := os.WriteFile(configPath, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	_, err = launchArgsFor(movedUser, app)
	assertLaunchError(t, err, launchDataUnknown, app, moved)

	err = runLaunch([]string{"/usr/bin/false"})
	assertLaunchError(t, err, launchFailed, "exit status", "false")
	missingBin := filepath.Join(t.TempDir(), "missing-open")
	err = runLaunch([]string{missingBin})
	assertLaunchError(t, err, launchFailed, missingBin, "no such file")
}
