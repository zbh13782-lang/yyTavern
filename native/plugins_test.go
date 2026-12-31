package main

import (
	"fmt"
	"os"
	"path/filepath"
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
	official, have := officialDefaultUser()
	if !have {
		t.Fatal("没有正式目录")
	}
	argv, ok = officialLaunchArgs(official + string(filepath.Separator) + ".")
	if !ok || len(argv) != 3 || argv[0] != "/usr/bin/open" || argv[1] != "-b" || argv[2] != "com.tauritavern.client" {
		t.Fatalf("%v %v", ok, argv)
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
	for _, text := range []string{"1.2.3", "9.9.9", "已安装", "已禁用", "已启用", "未验证", "已验证 0", "已安装 2", "已启用 1", "清单未声明用途", "pkg-store", "当前不是正式数据目录，不会打开正式库。", "yyTavern 不运行这些扩展，也不改写清单、设置或脚本。"} {
		if !w.HasExactText(text) {
			t.Fatalf("未显示 %q，当前 %v", text, w.Texts())
		}
	}
	for _, marker := range []string{"SECRET_SCRIPT_MARKER", "SECRET_SETTINGS_MARKER", "SECRET_STORE_MARKER", "已请求打开 com.tauritavern.client"} {
		if w.HasText(marker) {
			t.Fatalf("界面出现 %s", marker)
		}
	}
	if err := w.Click("打开原版扩展环境"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, w, "当前数据目录不是已安装 TauriTavern 的 default-user，未打开正式库")
	if w.HasText("已请求打开 com.tauritavern.client") {
		t.Fatal("临时目录触发了打开正式应用")
	}
}
