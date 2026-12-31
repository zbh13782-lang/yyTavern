package main

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func writeTempFile(t *testing.T, root, rel string, data []byte) string {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func presetParam(params []kvPair, key string) (string, bool) {
	for _, item := range params {
		if item.Key == key {
			return item.Value, true
		}
	}
	return "", false
}

func makeBasePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.Set(x, y, color.RGBA{R: 48, G: 112, B: 96, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makePNGChunk(chunkType string, data []byte) []byte {
	var out bytes.Buffer
	_ = binary.Write(&out, binary.BigEndian, uint32(len(data)))
	out.WriteString(chunkType)
	out.Write(data)
	h := crc32.NewIEEE()
	_, _ = h.Write([]byte(chunkType))
	_, _ = h.Write(data)
	_ = binary.Write(&out, binary.BigEndian, h.Sum32())
	return out.Bytes()
}

func makeTextChunk(keyword, value string) []byte {
	var data bytes.Buffer
	data.WriteString(keyword)
	data.WriteByte(0)
	data.WriteString(value)
	return makePNGChunk("tEXt", data.Bytes())
}

func makeZTxtChunk(t *testing.T, keyword, value string) []byte {
	t.Helper()
	var compressed bytes.Buffer
	zw := zlib.NewWriter(&compressed)
	if _, err := zw.Write([]byte(value)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	data.WriteString(keyword)
	data.WriteByte(0)
	data.WriteByte(0)
	data.Write(compressed.Bytes())
	return makePNGChunk("zTXt", data.Bytes())
}

func makeITxtChunk(keyword, value string) []byte {
	var data bytes.Buffer
	data.WriteString(keyword)
	data.WriteByte(0)
	data.WriteByte(0)
	data.WriteByte(0)
	data.WriteByte(0)
	data.WriteByte(0)
	data.WriteString(value)
	return makePNGChunk("iTXt", data.Bytes())
}

func injectChunksBeforeIEND(t *testing.T, basePNG []byte, extra ...[]byte) []byte {
	t.Helper()
	if len(basePNG) < 8 || !bytes.Equal(basePNG[:8], pngSignature[:]) {
		t.Fatal("invalid base png")
	}
	var out bytes.Buffer
	out.Write(basePNG[:8])
	offset := 8
	for offset+8 <= len(basePNG) {
		length := int(binary.BigEndian.Uint32(basePNG[offset : offset+4]))
		ctype := string(basePNG[offset+4 : offset+8])
		end := offset + 8 + length + 4
		if ctype == "IEND" {
			for _, chunk := range extra {
				out.Write(chunk)
			}
			out.Write(basePNG[offset:end])
			break
		}
		out.Write(basePNG[offset:end])
		offset = end
	}
	return out.Bytes()
}

func TestResourcesCatalogAndDecode(t *testing.T) {
	root := t.TempDir()

	// 世界书：对象 entries、数组 entries 与损坏文件。
	worldMapPath := writeTempFile(t, root, "worlds/苍蓝纪年.json", []byte(`{
		"name": "苍蓝纪年",
		"entries": {
			"2": {"uid": 2, "comment": "北方城邦", "key": ["北境", "霜城"], "keysecondary": ["冬天"], "content": "终年积雪的边陲城邦。", "order": 200, "position": 4, "depth": 3, "probability": 80},
			"0": {"uid": 0, "comment": "世界总纲", "key": ["大陆"], "content": "一切故事的起点。", "constant": true, "order": 10, "position": 0}
		}
	}`))
	worldArrPath := writeTempFile(t, root, "worlds/数组兼容.json", []byte(`{
		"entries": [
			{"id": 5, "comment": "禁用条目", "keys": ["旧神"], "content": "已停用内容", "enabled": false, "insertion_order": 50}
		]
	}`))
	writeTempFile(t, root, "worlds/.hidden.json", []byte(`{"entries":{}}`))
	writeTempFile(t, root, "worlds/readme.txt", []byte("ignored"))
	badWorldPath := writeTempFile(t, root, "worlds/损坏世界书.json", []byte(`{"name":"缺少条目"}`))

	worlds, err := listResources(root, kindWorldInfo)
	if err != nil {
		t.Fatal(err)
	}
	if len(worlds) != 3 {
		t.Fatalf("期望 3 个世界书文件，实际 %d", len(worlds))
	}
	book, err := readWorldBook(worldMapPath)
	if err != nil {
		t.Fatal(err)
	}
	if book.Name != "苍蓝纪年" || len(book.Entries) != 2 || book.Entries[0].UID != 0 || !book.Entries[0].Constant || book.Entries[1].Depth != 3 {
		t.Fatalf("世界书解析异常：%+v", book)
	}
	arrBook, err := readWorldBook(worldArrPath)
	if err != nil || len(arrBook.Entries) != 1 || !arrBook.Entries[0].Disabled || arrBook.Entries[0].UID != 5 {
		t.Fatalf("数组世界书兼容异常：%+v, %v", arrBook, err)
	}
	if _, err := readWorldBook(badWorldPath); err == nil {
		t.Fatal("缺少 entries 的世界书应当报错")
	}

	// OpenAI 预设：验证白名单与敏感字段隔离。
	presetPath := writeTempFile(t, root, "OpenAI Settings/写作预设.json", []byte(`{
		"chat_completion_source": "claude",
		"claude_model": "claude-sonnet-5",
		"openai_max_context": 64000,
		"openai_max_tokens": 4096,
		"temperature": 0.85,
		"top_p": 0.95,
		"stream_openai": true,
		"wrap_in_quotes": false,
		"names_behavior": 0,
		"max_context_unlocked": true,
		"api_key": "test-only-api-key-value",
		"proxy_password": "test-only-proxy-password",
		"reverse_proxy": "https://secret-proxy.example/v1",
		"custom_url": "https://private-endpoint.example",
		"custom_include_headers": "X-Auth: test-only-header-value",
		"custom_include_body": "{\"secret_flag\":true}",
		"script": "alert('xss')",
		"new_chat_prompt": "[开始新对话]",
		"prompts": [
			{"identifier": "main", "name": "主提示词", "role": "system", "content": "保持自然中文叙事。"},
			{"identifier": "chatHistory", "name": "聊天记录", "marker": true}
		],
		"prompt_order": [
			{"character_id": 100001, "order": [{"identifier": "chatHistory", "enabled": true}, {"identifier": "main", "enabled": false}]}
		]
	}`))
	preset, err := readOpenAIPreset(presetPath)
	if err != nil {
		t.Fatal(err)
	}
	if preset.Model != "claude-sonnet-5" || len(preset.Prompts) != 2 || preset.Prompts[0].ID != "chatHistory" || preset.Prompts[1].Enabled {
		t.Fatalf("预设白名单解析异常：%+v", preset)
	}
	for _, want := range []kvPair{{"引号包裹", "关闭"}, {"名称行为", "0"}, {"解锁上下文", "开启"}} {
		if got, ok := presetParam(preset.Params, want.Key); !ok || got != want.Value {
			t.Fatalf("预设参数 %s = %q, %v，期望 %q；全部参数 %+v", want.Key, got, ok, want.Value, preset.Params)
		}
	}
	absentPath := writeTempFile(t, root, "OpenAI Settings/缺省字段.json", []byte(`{
		"chat_completion_source": "openai",
		"openai_model": "gpt-test",
		"stream_openai": false
	}`))
	absent, err := readOpenAIPreset(absentPath)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := presetParam(absent.Params, "流式输出"); !ok || got != "关闭" {
		t.Fatalf("缺省预设的流式输出 = %q, %v", got, ok)
	}
	for _, key := range []string{"引号包裹", "名称行为", "解锁上下文"} {
		if _, ok := presetParam(absent.Params, key); ok {
			t.Fatalf("缺省字段 %s 仍进入参数：%+v", key, absent.Params)
		}
	}
	serialized := fmt.Sprintf("%+v", preset)
	for _, forbidden := range []string{"test-only-api-key-value", "test-only-proxy-password", "secret-proxy.example", "private-endpoint.example", "test-only-header-value", "secret_flag", "alert('xss')"} {
		if strings.Contains(serialized, forbidden) {
			t.Fatalf("预设白名单泄露敏感字段 %q：%s", forbidden, serialized)
		}
	}

	// 角色卡：验证 ccv3 优先于 chara、zTXt/iTXt 解码、缩略图与截断校验。
	base := makeBasePNG(t)
	v3JSON := `{"spec":"chara_card_v3","spec_version":"3.0","data":{"name":"星野铃","creator":"林墨","character_version":"1.2","tags":["奇幻","日常"],"description":"喜欢在雨天看书。","first_mes":"雨停了吗？","alternate_greetings":["今晚月色真好。"],"extensions":{"world":"苍蓝纪年"},"character_book":{"entries":[{"id":1,"content":"条目一"}]}}}`
	v2Broken := makePNGChunk("zTXt", []byte("chara\x00\x00corrupted-zlib"))
	v3PNG := injectChunksBeforeIEND(t, base, makeZTxtChunk(t, "ccv3", base64.StdEncoding.EncodeToString([]byte(v3JSON))), v2Broken)
	v3Path := writeTempFile(t, root, "characters/星野铃.png", v3PNG)

	card, err := readCharacterCard(context.Background(), v3Path)
	if err != nil {
		t.Fatal(err)
	}
	if card.Name != "星野铃" || card.Spec != "chara_card_v3" || card.Creator != "林墨" || card.World != "苍蓝纪年" || card.BookEntries != 1 || card.Avatar == nil {
		t.Fatalf("V3 角色卡解析异常：%+v", card)
	}

	itxtJSON := `{"spec":"chara_card_v2","spec_version":"2.0","name":"旧版角色","description":"顶层字段回退"}`
	itxtPNG := injectChunksBeforeIEND(t, base, makeITxtChunk("chara", base64.StdEncoding.EncodeToString([]byte(itxtJSON))))
	itxtPath := writeTempFile(t, root, "characters/旧版角色.png", itxtPNG)
	card2, err := readCharacterCard(context.Background(), itxtPath)
	if err != nil || card2.Name != "旧版角色" || len(card2.Sections) != 1 {
		t.Fatalf("iTXt 角色卡解析异常：%+v, %v", card2, err)
	}

	plainPath := writeTempFile(t, root, "characters/无元数据.png", base)
	if _, err := readCharacterCard(context.Background(), plainPath); err == nil {
		t.Fatal("缺少角色元数据的 PNG 应当报错")
	}

	truncated := append(append([]byte{}, pngSignature[:]...), 0, 0, 0, 20, 'I', 'D', 'A', 'T', 1, 2)
	truncPath := writeTempFile(t, root, "characters/截断.png", truncated)
	if _, err := readCharacterCard(context.Background(), truncPath); err == nil {
		t.Fatal("截断的 PNG 应当报错")
	}
}

func makeCompressedITxtChunk(t *testing.T, keyword, value string) []byte {
	t.Helper()
	var compressed bytes.Buffer
	zw := zlib.NewWriter(&compressed)
	if _, err := zw.Write([]byte(value)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	data.WriteString(keyword)
	data.WriteByte(0)
	data.WriteByte(1)
	data.WriteByte(0)
	data.WriteByte(0)
	data.WriteByte(0)
	data.Write(compressed.Bytes())
	return makePNGChunk("iTXt", data.Bytes())
}

func makeWideCharacterPNG(t *testing.T, meta string) []byte {
	t.Helper()
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:4], uint32(maxThumbnailSide+1))
	binary.BigEndian.PutUint32(ihdr[4:8], 1)
	ihdr[8] = 8
	ihdr[9] = 6
	var buf bytes.Buffer
	buf.Write(pngSignature[:])
	buf.Write(makePNGChunk("IHDR", ihdr))
	buf.Write(makeTextChunk("ccv3", base64.StdEncoding.EncodeToString([]byte(meta))))
	buf.Write(makePNGChunk("IEND", nil))
	return buf.Bytes()
}

func TestPNGMemoryBudgets(t *testing.T) {
	root := t.TempDir()
	base := makeBasePNG(t)
	over := strings.Repeat("A", maxPNGTextBytes+1)
	meta := `{"spec":"chara_card_v3","spec_version":"3.0","data":{"name":"预算角色","description":"元数据仍可阅读"}}`
	encoded := base64.StdEncoding.EncodeToString([]byte(meta))

	zpath := writeTempFile(t, root, "characters/解压过大.png", injectChunksBeforeIEND(t, base, makeZTxtChunk(t, "ccv3", over)))
	if _, err := readCharacterCard(context.Background(), zpath); err == nil || !strings.Contains(err.Error(), "zTXt 解压结果超过") {
		t.Fatalf("zTXt 超限错误 = %v", err)
	}
	ipath := writeTempFile(t, root, "characters/压缩文本过大.png", injectChunksBeforeIEND(t, base, makeCompressedITxtChunk(t, "ccv3", over)))
	if _, err := readCharacterCard(context.Background(), ipath); err == nil || !strings.Contains(err.Error(), "iTXt 解压结果超过") {
		t.Fatalf("iTXt 超限错误 = %v", err)
	}

	cardPNG := injectChunksBeforeIEND(t, base, makeTextChunk("ccv3", encoded))
	bigPath := writeTempFile(t, root, "characters/超大文件.png", cardPNG)
	f, err := os.OpenFile(bigPath, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(maxThumbnailBytes + 1); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	big, err := readCharacterCard(context.Background(), bigPath)
	if err != nil {
		t.Fatal(err)
	}
	if big.Name != "预算角色" || big.Avatar != nil || big.AvatarNote != fmt.Sprintf("图像超过 %d MiB，未加载缩略图", maxThumbnailBytes>>20) {
		t.Fatalf("超大文件缩略图预算未生效：%+v", big)
	}
	w := ui.NewTester(func() { renderCharacterCard(big) }, 860, 560)
	defer w.Close()
	waitFor(t, w, big.AvatarNote)

	widePath := writeTempFile(t, root, "characters/超宽.png", makeWideCharacterPNG(t, meta))
	wide, err := readCharacterCard(context.Background(), widePath)
	if err != nil {
		t.Fatal(err)
	}
	if wide.Name != "预算角色" || wide.Avatar != nil || !strings.Contains(wide.AvatarNote, "未加载缩略图") {
		t.Fatalf("超宽图像仍进入缩略图解码：%+v", wide)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := readCharacterCard(ctx, bigPath); !errors.Is(err, context.Canceled) {
		t.Fatalf("已取消的读取错误 = %v", err)
	}
}

func TestResourcesPageUI(t *testing.T) {
	root := t.TempDir()

	// 大世界书（150 条）验证虚拟列表按需渲染。
	var bigEntries strings.Builder
	bigEntries.WriteString(`{"name":"百卷典籍","entries":{`)
	for i := range 150 {
		if i > 0 {
			bigEntries.WriteByte(',')
		}
		fmt.Fprintf(&bigEntries, `"%d":{"uid":%d,"comment":"典籍条目 %d","key":["关键词%d"],"content":"第 %d 条设定内容。","order":%d}`, i, i, i, i, i, i)
	}
	bigEntries.WriteString(`}}`)
	bigWorldPath := writeTempFile(t, root, "worlds/百卷典籍.json", []byte(bigEntries.String()))
	smallWorldPath := writeTempFile(t, root, "worlds/江南风物.json", []byte(`{
		"name": "江南风物",
		"entries": {
			"1": {"uid": 1, "comment": "西湖茶馆", "key": ["龙井", "茶馆"], "content": "春雨时节茶香四溢。", "order": 10}
		}
	}`))
	newer := time.Now().Add(time.Minute)
	if err := os.Chtimes(bigWorldPath, newer, newer); err != nil {
		t.Fatal(err)
	}

	presetRaw := []byte(`{
		"chat_completion_source": "openai",
		"openai_model": "gpt-5.6-terra",
		"temperature": 0.9,
		"openai_max_tokens": 4096,
		"wrap_in_quotes": false,
		"names_behavior": 0,
		"max_context_unlocked": true,
		"api_key": "sk-ui-hidden-secret",
		"proxy_password": "ui-proxy-secret",
		"reverse_proxy": "https://hidden-proxy.local",
		"prompts": [
			{"identifier": "main", "name": "核心指令", "role": "system", "content": "使用平实中文回复。"}
		],
		"prompt_order": [
			{"character_id": 100001, "order": [{"identifier": "main", "enabled": true}]}
		]
	}`)
	presetPath := writeTempFile(t, root, "OpenAI Settings/默认写作.json", presetRaw)

	cardJSON := `{"spec":"chara_card_v3","spec_version":"3.0","data":{"name":"沈知意","creator":"青禾","tags":["古风"],"description":"书院司书，熟读群书。","first_mes":"请坐，茶刚沏好。"}}`
	cardPNG := injectChunksBeforeIEND(t, makeBasePNG(t), makeTextChunk("ccv3", base64.StdEncoding.EncodeToString([]byte(cardJSON))))
	cardPath := writeTempFile(t, root, "characters/沈知意.png", cardPNG)

	w := ui.NewTester(func() { resourcesPage(root) }, 1160, 820)
	defer w.Close()

	click := func(label string) {
		t.Helper()
		if err := w.Click(label); err != nil {
			t.Fatalf("点击 %q 失败：%v（当前文本：%v）", label, err, w.Texts())
		}
	}

	// 1. 默认进入世界书，按修改时间选中大世界书，验证虚拟列表未全量挂载尾部条目。
	waitFor(t, w, "百卷典籍")
	waitFor(t, w, "典籍条目 0")
	if w.HasExactText("典籍条目 149") {
		t.Fatal("大世界书发生了全量渲染，尾部条目不应立即可见")
	}

	// 2. 左侧中文搜索切换世界书，并复制条目正文。
	click("搜索资源")
	w.Type("江南")
	waitFor(t, w, "江南风物")
	click("江南风物")
	waitFor(t, w, "西湖茶馆")
	click("复制条目 1")
	if w.Clipboard() != "春雨时节茶香四溢。" {
		t.Fatalf("复制世界书条目失败：%q", w.Clipboard())
	}

	// 3. 切换至 OpenAI 预设，验证白名单展示与敏感信息零泄露。
	click("OpenAI 预设")
	waitFor(t, w, "默认写作")
	waitFor(t, w, "核心指令")
	allTexts := strings.Join(w.Texts(), "\n")
	for _, visible := range []string{"引号包裹：关闭", "名称行为：0", "解锁上下文：开启"} {
		if !strings.Contains(allTexts, visible) {
			t.Fatalf("预设页未显示 %q，当前文本：%s", visible, allTexts)
		}
	}
	for _, secret := range []string{"sk-ui-hidden-secret", "ui-proxy-secret", "hidden-proxy.local"} {
		if strings.Contains(allTexts, secret) {
			t.Fatalf("UI 文本中泄露了敏感信息 %q", secret)
		}
	}

	// 4. 切换至角色卡，验证按需解码与复制。
	click("角色卡")
	waitFor(t, w, "沈知意")
	waitFor(t, w, "请坐，茶刚沏好。")
	click("复制开场白")
	if w.Clipboard() != "请坐，茶刚沏好。" {
		t.Fatalf("复制角色开场白失败：%q", w.Clipboard())
	}

	// 5. 缩放与暗色模式。
	w.Resize(860, 560)
	w.SetDark(true)
	w.Frame()

	// 6. 校验只读不修改磁盘文件。
	for path, want := range map[string][]byte{
		bigWorldPath:   []byte(bigEntries.String()),
		smallWorldPath: []byte("{\n\t\t\"name\": \"江南风物\",\n\t\t\"entries\": {\n\t\t\t\"1\": {\"uid\": 1, \"comment\": \"西湖茶馆\", \"key\": [\"龙井\", \"茶馆\"], \"content\": \"春雨时节茶香四溢。\", \"order\": 10}\n\t\t}\n\t}"),
		presetPath:     presetRaw,
		cardPath:       cardPNG,
	} {
		got, err := os.ReadFile(path)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("只读浏览后文件 %s 内容发生变化：%v", path, err)
		}
	}
}

func TestPNGKeywordPriority(t *testing.T) {
	root := t.TempDir()
	base := makeBasePNG(t)
	payload := func(name string) string {
		return `{"spec":"chara_card_v3","spec_version":"3.0","data":{"name":"` + name + `"}}`
	}
	first := injectChunksBeforeIEND(t, base,
		makeTextChunk("CCV3", base64.StdEncoding.EncodeToString([]byte(payload("首块角色")))),
		makePNGChunk("zTXt", []byte("ccv3\x00\x00corrupted-zlib")),
		makeTextChunk("Chara", base64.StdEncoding.EncodeToString([]byte(payload("后续角色")))),
	)
	path := writeTempFile(t, root, "characters/首块.png", first)
	card, err := readCharacterCard(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if card.Name != "首块角色" {
		t.Fatalf("后续块覆盖了首块 ccv3：%q", card.Name)
	}

	broken := injectChunksBeforeIEND(t, base,
		makePNGChunk("zTXt", []byte("ccv3\x00\x00corrupted-zlib")),
		makeTextChunk("chara", base64.StdEncoding.EncodeToString([]byte(payload("后续角色")))),
	)
	brokenPath := writeTempFile(t, root, "characters/首块损坏.png", broken)
	if _, err := readCharacterCard(context.Background(), brokenPath); err == nil {
		t.Fatal("首块 ccv3 损坏时不应回退到后续 chara")
	}
}

func TestWorldBookRowKeys(t *testing.T) {
	root := t.TempDir()
	objectPath := writeTempFile(t, root, "worlds/无uid.json", []byte(`{
		"name": "边境",
		"entries": {
			"北境": {"comment": "北境备注", "content": "北"},
			"南境": {"comment": "南境备注", "content": "南"}
		}
	}`))
	book, err := readWorldBook(objectPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(book.Entries) != 2 {
		t.Fatalf("无 uid 世界书条目数 = %d", len(book.Entries))
	}
	got := map[string]worldEntry{}
	for _, e := range book.Entries {
		if e.UID != 0 {
			t.Fatalf("非数字键被写入 UID：%+v", e)
		}
		got[e.RowKey] = e
	}
	if got["北境"].Comment != "北境备注" || got["南境"].Comment != "南境备注" {
		t.Fatalf("行键未保留对象键：%+v", book.Entries)
	}
	showWorld := func(book *worldBook, texts ...string) {
		t.Helper()
		w := ui.NewTester(func() { renderWorldBook(book) }, 860, 560)
		defer w.Close()
		for _, text := range texts {
			waitFor(t, w, text)
		}
	}
	showWorld(book, "北境备注", "南境备注")

	arrayPath := writeTempFile(t, root, "worlds/重复uid.json", []byte(`{
		"entries": [
			{"uid": 7, "comment": "甲备注", "content": "甲"},
			{"uid": 7, "comment": "乙备注", "content": "乙"}
		]
	}`))
	arrayBook, err := readWorldBook(arrayPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(arrayBook.Entries) != 2 || arrayBook.Entries[0].RowKey != "0" || arrayBook.Entries[1].RowKey != "1" {
		t.Fatalf("数组行键 = %+v", arrayBook.Entries)
	}
	for _, e := range arrayBook.Entries {
		if e.UID != 7 {
			t.Fatalf("重复 UID 被改写：%+v", e)
		}
	}
	showWorld(arrayBook, "甲备注", "乙备注")
}

func TestPresetModelFallback(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		file string
		body string
		want string
	}{
		{"仅vertex.json", `{"vertexai_model":"gemini-vertex"}`, "gemini-vertex"},
		{"openai优先.json", `{"openai_model":"gpt-test","vertexai_model":"gemini-vertex"}`, "gpt-test"},
		{"claude优先.json", `{"claude_model":"claude-test","vertexai_model":"gemini-vertex"}`, "claude-test"},
		{"google优先.json", `{"google_model":"gemini-google","vertexai_model":"gemini-vertex"}`, "gemini-google"},
		{"vertex先于openrouter.json", `{"vertexai_model":"gemini-vertex","openrouter_model":"or-test"}`, "gemini-vertex"},
	}
	for _, tc := range cases {
		path := writeTempFile(t, root, filepath.Join("OpenAI Settings", tc.file), []byte(tc.body))
		preset, err := readOpenAIPreset(path)
		if err != nil {
			t.Fatal(err)
		}
		if preset.Model != tc.want {
			t.Fatalf("%s 模型 = %q，期望 %q", tc.file, preset.Model, tc.want)
		}
	}
}
