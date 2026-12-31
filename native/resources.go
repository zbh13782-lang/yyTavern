package main

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type resourceKind int

const (
	kindWorldInfo resourceKind = iota
	kindOpenAIPreset
	kindCharacter
)

type resourceEntry struct {
	Kind     resourceKind
	Name     string
	Path     string
	Modified time.Time
	Bytes    int64
}

type worldBook struct {
	Name    string
	Entries []worldEntry
}

type worldEntry struct {
	UID         int
	RowKey      string
	Comment     string
	Keys        []string
	Secondary   []string
	Content     string
	Constant    bool
	Selective   bool
	Disabled    bool
	Order       int
	Position    int
	Depth       int
	Probability int
	HasProb     bool
	OutletName  string
}

type presetDetail struct {
	Name     string
	Source   string
	Model    string
	Params   []kvPair
	Prompts  []presetPrompt
	AuxTexts []kvPair
}

type kvPair struct {
	Key   string
	Value string
}

type presetPrompt struct {
	Key      string
	ID       string
	Name     string
	Role     string
	Content  string
	Marker   bool
	Enabled  bool
	Position int
	Depth    int
}

type characterDetail struct {
	Name        string
	Spec        string
	SpecVersion string
	Creator     string
	Version     string
	World       string
	Tags        []string
	BookEntries int
	Sections    []characterSection
	Avatar      *ui.Bitmap
	AvatarNote  string
}

type characterSection struct {
	Key   string
	Title string
	Body  string
}

var pngSignature = [8]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}

const (
	maxPNGTextBytes   = 32 << 20
	maxThumbnailBytes = 32 << 20
	maxThumbnailSide  = 4096
)

func (k resourceKind) label() string {
	switch k {
	case kindWorldInfo:
		return "世界书"
	case kindOpenAIPreset:
		return "OpenAI 预设"
	case kindCharacter:
		return "角色卡"
	default:
		return "资源"
	}
}

func (k resourceKind) dirAndExt() (string, string) {
	switch k {
	case kindWorldInfo:
		return "worlds", ".json"
	case kindOpenAIPreset:
		return "OpenAI Settings", ".json"
	case kindCharacter:
		return "characters", ".png"
	default:
		return "", ""
	}
}

func listResources(root string, kind resourceKind) ([]resourceEntry, error) {
	folder, ext := kind.dirAndExt()
	dir := filepath.Join(root, folder)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取%s目录失败：%w", kind.label(), err)
	}
	items := make([]resourceEntry, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		if !strings.EqualFold(filepath.Ext(name), ext) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("读取文件信息失败：%w", err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		stem := name[:len(name)-len(filepath.Ext(name))]
		items = append(items, resourceEntry{
			Kind:     kind,
			Name:     stem,
			Path:     filepath.Join(dir, name),
			Modified: info.ModTime(),
			Bytes:    info.Size(),
		})
	}
	slices.SortStableFunc(items, func(a, b resourceEntry) int {
		if cmp := b.Modified.Compare(a.Modified); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.Name, b.Name)
	})
	return items, nil
}

func readWorldBook(path string) (*worldBook, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取世界书失败：%w", err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("世界书 JSON 解析失败：%w", err)
	}
	entriesRaw, ok := doc["entries"]
	if !ok {
		return nil, errors.New("世界书缺少 entries 字段")
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if rawName, ok := doc["name"]; ok {
		var s string
		if json.Unmarshal(rawName, &s) == nil && strings.TrimSpace(s) != "" {
			name = s
		}
	}
	entries, err := parseWorldEntries(entriesRaw)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(entries, func(a, b worldEntry) int {
		if a.Order != b.Order {
			return a.Order - b.Order
		}
		return a.UID - b.UID
	})
	return &worldBook{Name: name, Entries: entries}, nil
}

func parseWorldEntries(raw json.RawMessage) ([]worldEntry, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errors.New("世界书 entries 为空")
	}
	var items []worldEntry
	switch trimmed[0] {
	case '{':
		var mapped map[string]map[string]any
		if err := json.Unmarshal(trimmed, &mapped); err != nil {
			return nil, fmt.Errorf("世界书条目对象解析失败：%w", err)
		}
		items = make([]worldEntry, 0, len(mapped))
		for k, v := range mapped {
			items = append(items, decodeWorldEntry(k, v))
		}
	case '[':
		var list []map[string]any
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return nil, fmt.Errorf("世界书条目数组解析失败：%w", err)
		}
		items = make([]worldEntry, 0, len(list))
		for i, v := range list {
			items = append(items, decodeWorldEntry(strconv.Itoa(i), v))
		}
	default:
		return nil, errors.New("世界书 entries 必须为对象或数组")
	}
	return items, nil
}

func decodeWorldEntry(fallbackKey string, m map[string]any) worldEntry {
	uid, ok := asInt(m["uid"])
	if !ok {
		if id, ok := asInt(m["id"]); ok {
			uid = id
		} else if parsed, err := strconv.Atoi(fallbackKey); err == nil {
			uid = parsed
		}
	}
	order, ok := asInt(m["order"])
	if !ok {
		order, _ = asInt(m["insertion_order"])
	}
	keys := asStringSlice(m["key"])
	if len(keys) == 0 {
		keys = asStringSlice(m["keys"])
	}
	secondary := asStringSlice(m["keysecondary"])
	if len(secondary) == 0 {
		secondary = asStringSlice(m["secondary_keys"])
	}
	disabled := asBool(m["disable"])
	if enabledVal, exists := m["enabled"]; exists && !disabled {
		if b, ok := enabledVal.(bool); ok && !b {
			disabled = true
		}
	}
	pos, _ := asInt(m["position"])
	depth, _ := asInt(m["depth"])
	prob, hasProb := asInt(m["probability"])
	return worldEntry{
		UID:         uid,
		RowKey:      fallbackKey,
		Comment:     asString(m["comment"]),
		Keys:        keys,
		Secondary:   secondary,
		Content:     asString(m["content"]),
		Constant:    asBool(m["constant"]),
		Selective:   asBool(m["selective"]),
		Disabled:    disabled,
		Order:       order,
		Position:    pos,
		Depth:       depth,
		Probability: prob,
		HasProb:     hasProb,
		OutletName:  asString(m["outletName"]),
	}
}

func worldPositionLabel(pos, depth int, outlet string) string {
	switch pos {
	case 0:
		return "角色定义前"
	case 1:
		return "角色定义后"
	case 2:
		return "作者注释前"
	case 3:
		return "作者注释后"
	case 4:
		return fmt.Sprintf("深度 @D%d", depth)
	case 5:
		return "示例消息前"
	case 6:
		return "示例消息后"
	case 7:
		if outlet != "" {
			return "Outlet: " + outlet
		}
		return "Outlet"
	default:
		return fmt.Sprintf("位置 %d", pos)
	}
}

// OpenAI 预设只读取显式白名单字段，不反序列化未知键，避免密钥、代理地址或认证信息进入展示结构。
type openAIPresetWhitelist struct {
	Source             string              `json:"chat_completion_source"`
	OpenAIModel        string              `json:"openai_model"`
	ClaudeModel        string              `json:"claude_model"`
	GoogleModel        string              `json:"google_model"`
	VertexAIModel      string              `json:"vertexai_model"`
	MistralModel       string              `json:"mistralai_model"`
	OpenRouterModel    string              `json:"openrouter_model"`
	MiniMaxModel       string              `json:"minimax_model"`
	MaxContext         *int                `json:"openai_max_context"`
	MaxTokens          *int                `json:"openai_max_tokens"`
	Temperature        *float64            `json:"temperature"`
	TopP               *float64            `json:"top_p"`
	TopK               *int                `json:"top_k"`
	TopA               *float64            `json:"top_a"`
	MinP               *float64            `json:"min_p"`
	FrequencyPenalty   *float64            `json:"frequency_penalty"`
	PresencePenalty    *float64            `json:"presence_penalty"`
	RepetitionPenalty  *float64            `json:"repetition_penalty"`
	StreamOpenAI       *bool               `json:"stream_openai"`
	WrapInQuotes       *bool               `json:"wrap_in_quotes"`
	NamesBehavior      *int                `json:"names_behavior"`
	MaxContextUnlocked *bool               `json:"max_context_unlocked"`
	BiasPreset         string              `json:"bias_preset_selected"`
	WIFormat           string              `json:"wi_format"`
	ScenarioFormat     string              `json:"scenario_format"`
	PersonalityFormat  string              `json:"personality_format"`
	Impersonation      string              `json:"impersonation_prompt"`
	NewChat            string              `json:"new_chat_prompt"`
	NewGroupChat       string              `json:"new_group_chat_prompt"`
	NewExampleChat     string              `json:"new_example_chat_prompt"`
	ContinueNudge      string              `json:"continue_nudge_prompt"`
	GroupNudge         string              `json:"group_nudge_prompt"`
	SendIfEmpty        string              `json:"send_if_empty"`
	Prompts            []rawPresetPrompt   `json:"prompts"`
	PromptOrder        []rawPromptOrderSet `json:"prompt_order"`
}

type rawPresetPrompt struct {
	Identifier        string `json:"identifier"`
	Name              string `json:"name"`
	Role              string `json:"role"`
	Content           string `json:"content"`
	Marker            bool   `json:"marker"`
	Enabled           *bool  `json:"enabled"`
	InjectionPosition int    `json:"injection_position"`
	InjectionDepth    int    `json:"injection_depth"`
}

type rawPromptOrderSet struct {
	CharacterID int                    `json:"character_id"`
	Order       []rawPromptOrderMember `json:"order"`
}

type rawPromptOrderMember struct {
	Identifier string `json:"identifier"`
	Enabled    bool   `json:"enabled"`
}

func readOpenAIPreset(path string) (*presetDetail, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取预设失败：%w", err)
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("预设文件必须为 JSON 对象")
	}
	var wl openAIPresetWhitelist
	if err := json.Unmarshal(trimmed, &wl); err != nil {
		return nil, fmt.Errorf("预设 JSON 解析失败：%w", err)
	}
	detail := &presetDetail{
		Name:   strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		Source: wl.Source,
		Model:  pickPresetModel(&wl),
	}
	if wl.Source != "" {
		detail.Params = append(detail.Params, kvPair{"来源", wl.Source})
	}
	if detail.Model != "" {
		detail.Params = append(detail.Params, kvPair{"模型", detail.Model})
	}
	if wl.MaxContext != nil {
		detail.Params = append(detail.Params, kvPair{"上下文上限", strconv.Itoa(*wl.MaxContext)})
	}
	if wl.MaxTokens != nil {
		detail.Params = append(detail.Params, kvPair{"最大回复", strconv.Itoa(*wl.MaxTokens)})
	}
	if wl.Temperature != nil {
		detail.Params = append(detail.Params, kvPair{"Temperature", formatFloat(*wl.Temperature)})
	}
	if wl.TopP != nil {
		detail.Params = append(detail.Params, kvPair{"Top P", formatFloat(*wl.TopP)})
	}
	if wl.TopK != nil && *wl.TopK != 0 {
		detail.Params = append(detail.Params, kvPair{"Top K", strconv.Itoa(*wl.TopK)})
	}
	if wl.MinP != nil && *wl.MinP != 0 {
		detail.Params = append(detail.Params, kvPair{"Min P", formatFloat(*wl.MinP)})
	}
	if wl.TopA != nil && *wl.TopA != 0 {
		detail.Params = append(detail.Params, kvPair{"Top A", formatFloat(*wl.TopA)})
	}
	if wl.FrequencyPenalty != nil {
		detail.Params = append(detail.Params, kvPair{"频率惩罚", formatFloat(*wl.FrequencyPenalty)})
	}
	if wl.PresencePenalty != nil {
		detail.Params = append(detail.Params, kvPair{"存在惩罚", formatFloat(*wl.PresencePenalty)})
	}
	if wl.RepetitionPenalty != nil && *wl.RepetitionPenalty != 1 {
		detail.Params = append(detail.Params, kvPair{"重复惩罚", formatFloat(*wl.RepetitionPenalty)})
	}
	if wl.StreamOpenAI != nil {
		detail.Params = append(detail.Params, kvPair{"流式输出", boolLabel(*wl.StreamOpenAI)})
	}
	if wl.WrapInQuotes != nil {
		detail.Params = append(detail.Params, kvPair{"引号包裹", boolLabel(*wl.WrapInQuotes)})
	}
	if wl.NamesBehavior != nil {
		detail.Params = append(detail.Params, kvPair{"名称行为", strconv.Itoa(*wl.NamesBehavior)})
	}
	if wl.MaxContextUnlocked != nil {
		detail.Params = append(detail.Params, kvPair{"解锁上下文", boolLabel(*wl.MaxContextUnlocked)})
	}
	if wl.BiasPreset != "" {
		detail.Params = append(detail.Params, kvPair{"Logit Bias", wl.BiasPreset})
	}

	auxCandidates := []kvPair{
		{"世界书格式", wl.WIFormat},
		{"场景格式", wl.ScenarioFormat},
		{"性格格式", wl.PersonalityFormat},
		{"新对话提示", wl.NewChat},
		{"新群聊提示", wl.NewGroupChat},
		{"示例对话提示", wl.NewExampleChat},
		{"继续提示", wl.ContinueNudge},
		{"群聊推进提示", wl.GroupNudge},
		{"扮演提示", wl.Impersonation},
		{"空消息替补", wl.SendIfEmpty},
	}
	for _, item := range auxCandidates {
		if strings.TrimSpace(item.Value) != "" {
			detail.AuxTexts = append(detail.AuxTexts, item)
		}
	}

	detail.Prompts = orderPresetPrompts(wl.Prompts, wl.PromptOrder)
	return detail, nil
}

func pickPresetModel(wl *openAIPresetWhitelist) string {
	switch wl.Source {
	case "claude":
		return wl.ClaudeModel
	case "makersuite":
		return wl.GoogleModel
	case "vertexai":
		return wl.VertexAIModel
	case "mistralai":
		return wl.MistralModel
	case "openrouter":
		return wl.OpenRouterModel
	case "minimax":
		return wl.MiniMaxModel
	default:
		if wl.OpenAIModel != "" {
			return wl.OpenAIModel
		}
		for _, m := range []string{wl.ClaudeModel, wl.GoogleModel, wl.VertexAIModel, wl.OpenRouterModel, wl.MistralModel, wl.MiniMaxModel} {
			if m != "" {
				return m
			}
		}
		return ""
	}
}

func orderPresetPrompts(rawPrompts []rawPresetPrompt, orderSets []rawPromptOrderSet) []presetPrompt {
	byID := make(map[string]rawPresetPrompt, len(rawPrompts))
	for _, p := range rawPrompts {
		if p.Identifier != "" {
			byID[p.Identifier] = p
		}
	}
	var chosen []rawPromptOrderMember
	for _, set := range orderSets {
		if set.CharacterID == 100001 {
			chosen = set.Order
			break
		}
		if len(chosen) == 0 || set.CharacterID == 100000 {
			chosen = set.Order
		}
	}
	seen := make(map[string]bool, len(rawPrompts))
	result := make([]presetPrompt, 0, len(rawPrompts))
	appendPrompt := func(idx int, p rawPresetPrompt, enabled bool) {
		name := p.Name
		if name == "" {
			name = p.Identifier
		}
		role := p.Role
		if role == "" {
			if p.Marker {
				role = "marker"
			} else {
				role = "system"
			}
		}
		result = append(result, presetPrompt{
			Key:      fmt.Sprintf("%d:%s", idx, p.Identifier),
			ID:       p.Identifier,
			Name:     name,
			Role:     role,
			Content:  p.Content,
			Marker:   p.Marker,
			Enabled:  enabled,
			Position: p.InjectionPosition,
			Depth:    p.InjectionDepth,
		})
	}
	for _, item := range chosen {
		p, ok := byID[item.Identifier]
		if !ok || seen[item.Identifier] {
			continue
		}
		seen[item.Identifier] = true
		appendPrompt(len(result), p, item.Enabled)
	}
	for _, p := range rawPrompts {
		if p.Identifier != "" && seen[p.Identifier] {
			continue
		}
		enabled := true
		if p.Enabled != nil {
			enabled = *p.Enabled
		}
		appendPrompt(len(result), p, enabled)
	}
	return result
}

func readCharacterCard(ctx context.Context, path string) (*characterDetail, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	metaJSON, err := readPNGCharacterJSON(ctx, path)
	if err != nil {
		return nil, err
	}
	var rootObj map[string]any
	if err := json.Unmarshal(metaJSON, &rootObj); err != nil {
		return nil, fmt.Errorf("角色卡元数据 JSON 解析失败：%w", err)
	}
	dataObj, _ := rootObj["data"].(map[string]any)
	pickStr := func(key string) string {
		if dataObj != nil {
			if s := asString(dataObj[key]); s != "" {
				return s
			}
		}
		return asString(rootObj[key])
	}
	tags := asStringSlice(nil)
	if dataObj != nil {
		tags = asStringSlice(dataObj["tags"])
	}
	if len(tags) == 0 {
		tags = asStringSlice(rootObj["tags"])
	}
	var world string
	if dataObj != nil {
		if ext, ok := dataObj["extensions"].(map[string]any); ok {
			world = asString(ext["world"])
		}
	}
	bookEntries := 0
	if dataObj != nil {
		if book, ok := dataObj["character_book"].(map[string]any); ok {
			switch entries := book["entries"].(type) {
			case []any:
				bookEntries = len(entries)
			case map[string]any:
				bookEntries = len(entries)
			}
		}
	}

	name := pickStr("name")
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	detail := &characterDetail{
		Name:        name,
		Spec:        asString(rootObj["spec"]),
		SpecVersion: asString(rootObj["spec_version"]),
		Creator:     pickStr("creator"),
		Version:     pickStr("character_version"),
		World:       world,
		Tags:        tags,
		BookEntries: bookEntries,
	}

	addSection := func(key, title, body string) {
		if strings.TrimSpace(body) != "" {
			detail.Sections = append(detail.Sections, characterSection{Key: key, Title: title, Body: body})
		}
	}
	addSection("description", "角色描述", pickStr("description"))
	addSection("personality", "性格设定", pickStr("personality"))
	addSection("scenario", "场景背景", pickStr("scenario"))
	addSection("first_mes", "开场白", pickStr("first_mes"))

	altGreetings := asGreetingSlice(nil)
	if dataObj != nil {
		altGreetings = asGreetingSlice(dataObj["alternate_greetings"])
	}
	if len(altGreetings) == 0 {
		altGreetings = asGreetingSlice(rootObj["alternate_greetings"])
	}
	for i, g := range altGreetings {
		addSection(fmt.Sprintf("alt_%d", i), fmt.Sprintf("备用开场白 #%d", i+1), g)
	}
	if dataObj != nil {
		for i, g := range asGreetingSlice(dataObj["group_only_greetings"]) {
			addSection(fmt.Sprintf("group_%d", i), fmt.Sprintf("群聊开场白 #%d", i+1), g)
		}
	}
	addSection("mes_example", "对话示例", pickStr("mes_example"))
	addSection("system_prompt", "系统提示词", pickStr("system_prompt"))
	addSection("post_history", "历史后指令", pickStr("post_history_instructions"))
	addSection("creator_notes", "创作者备注", pickStr("creator_notes"))

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	avatar, note, err := readCharacterAvatar(ctx, path)
	if err != nil {
		return nil, err
	}
	detail.Avatar = avatar
	detail.AvatarNote = note
	return detail, nil
}

func readCharacterAvatar(ctx context.Context, path string) (*ui.Bitmap, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "缩略图读取失败", nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, "缩略图读取失败", nil
	}
	if info.Size() > maxThumbnailBytes {
		return nil, fmt.Sprintf("图像超过 %d MiB，未加载缩略图", maxThumbnailBytes>>20), nil
	}
	cfg, err := png.DecodeConfig(io.NewSectionReader(f, 0, info.Size()))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, "缩略图解码失败", nil
	}
	if cfg.Width > maxThumbnailSide || cfg.Height > maxThumbnailSide {
		return nil, fmt.Sprintf("图像尺寸超过 %d 像素，未加载缩略图", maxThumbnailSide), nil
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	buf := make([]byte, info.Size())
	if _, err := io.ReadFull(io.NewSectionReader(f, 0, info.Size()), buf); err != nil {
		return nil, "缩略图读取失败", nil
	}
	bmp, err := ui.DecodeBitmapScaled(buf, 128)
	if err != nil {
		return nil, "缩略图解码失败", nil
	}
	return bmp, "", nil
}

// 按 TT png_card_metadata.rs 约定：流式遍历 PNG chunk，跳过像素块，优先采用 ccv3，其次 chara。
func readPNGCharacterJSON(ctx context.Context, path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开角色卡失败：%w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("读取角色卡文件信息失败：%w", err)
	}
	fileSize := info.Size()

	var sig [8]byte
	if _, err := io.ReadFull(f, sig[:]); err != nil {
		return nil, fmt.Errorf("读取 PNG 文件头失败：%w", err)
	}
	if sig != pngSignature {
		return nil, errors.New("无效的 PNG 文件签名")
	}

	var header [8]byte
	encoded := ""
	found := false
	selectedRank := 2
	pos := int64(len(sig))

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		_, err := io.ReadFull(f, header[:])
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("PNG 数据块截断：%w", err)
		}
		pos += int64(len(header))
		length := binary.BigEndian.Uint32(header[:4])
		chunkType := string(header[4:8])
		chunkTotal := int64(length) + 4
		if pos+chunkTotal > fileSize {
			return nil, fmt.Errorf("PNG %s 数据块截断", chunkType)
		}

		isText := chunkType == "tEXt" || chunkType == "zTXt" || chunkType == "iTXt"
		if !isText {
			if _, err := f.Seek(chunkTotal, io.SeekCurrent); err != nil {
				return nil, fmt.Errorf("跳过 PNG %s 数据块失败：%w", chunkType, err)
			}
			pos += chunkTotal
			if chunkType == "IEND" {
				break
			}
			continue
		}
		if length > maxPNGTextBytes {
			return nil, fmt.Errorf("PNG %s 元数据块过大", chunkType)
		}
		data := make([]byte, length)
		if _, err := io.ReadFull(f, data); err != nil {
			return nil, fmt.Errorf("PNG %s 数据块截断：%w", chunkType, err)
		}
		var crc [4]byte
		if _, err := io.ReadFull(f, crc[:]); err != nil {
			return nil, fmt.Errorf("PNG %s 校验码截断：%w", chunkType, err)
		}
		pos += chunkTotal

		kw, ok := peekPNGTextKeyword(data)
		if !ok {
			continue
		}
		rank, matched := characterKeywordRank(kw)
		if !matched || rank >= selectedRank {
			continue
		}
		text, err := decodePNGTextChunk(chunkType, data)
		if err != nil {
			return nil, err
		}
		encoded = text
		found = true
		if rank == 0 {
			break
		}
		selectedRank = rank
	}

	if !found {
		return nil, errors.New("PNG 元数据中未包含角色卡信息（ccv3/chara）")
	}
	return decodeCardBase64(encoded)
}

func characterKeywordRank(keyword string) (int, bool) {
	switch {
	case asciiEqualFold(keyword, "ccv3"):
		return 0, true
	case asciiEqualFold(keyword, "chara"):
		return 1, true
	default:
		return 0, false
	}
}

func asciiEqualFold(value, lower string) bool {
	if len(value) != len(lower) {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lower[i] {
			return false
		}
	}
	return true
}

func peekPNGTextKeyword(data []byte) (string, bool) {
	nul := bytes.IndexByte(data, 0)
	if nul <= 0 {
		return "", false
	}
	return string(data[:nul]), true
}

func decodePNGTextChunk(chunkType string, data []byte) (string, error) {
	nul := bytes.IndexByte(data, 0)
	if nul < 0 {
		return "", fmt.Errorf("无效的 PNG %s 元数据块", chunkType)
	}
	rest := data[nul+1:]
	switch chunkType {
	case "tEXt":
		return string(rest), nil
	case "zTXt":
		if len(rest) < 1 {
			return "", errors.New("zTXt 元数据块缺少压缩方法")
		}
		if rest[0] != 0 {
			return "", fmt.Errorf("不支持的 zTXt 压缩方法：%d", rest[0])
		}
		zr, err := zlib.NewReader(bytes.NewReader(rest[1:]))
		if err != nil {
			return "", fmt.Errorf("zTXt 解压失败：%w", err)
		}
		defer zr.Close()
		return readInflatedText(zr, "zTXt")
	case "iTXt":
		if len(rest) < 2 {
			return "", errors.New("iTXt 元数据块缺少压缩标记")
		}
		compFlag, compMethod := rest[0], rest[1]
		cur := rest[2:]
		idx := bytes.IndexByte(cur, 0)
		if idx < 0 {
			return "", errors.New("iTXt 缺少语言标签分隔符")
		}
		cur = cur[idx+1:]
		idx = bytes.IndexByte(cur, 0)
		if idx < 0 {
			return "", errors.New("iTXt 缺少翻译关键词分隔符")
		}
		cur = cur[idx+1:]
		switch compFlag {
		case 0:
			return string(cur), nil
		case 1:
			if compMethod != 0 {
				return "", fmt.Errorf("不支持的 iTXt 压缩方法：%d", compMethod)
			}
			zr, err := zlib.NewReader(bytes.NewReader(cur))
			if err != nil {
				return "", fmt.Errorf("iTXt 解压失败：%w", err)
			}
			defer zr.Close()
			return readInflatedText(zr, "iTXt")
		default:
			return "", fmt.Errorf("无效的 iTXt 压缩标记：%d", compFlag)
		}
	default:
		return "", fmt.Errorf("未知文本块类型：%s", chunkType)
	}
}

func readInflatedText(r io.Reader, kind string) (string, error) {
	out, err := io.ReadAll(io.LimitReader(r, maxPNGTextBytes+1))
	if err != nil {
		return "", fmt.Errorf("%s 解压失败：%w", kind, err)
	}
	if len(out) > maxPNGTextBytes {
		return "", fmt.Errorf("%s 解压结果超过 %d MiB", kind, maxPNGTextBytes>>20)
	}
	return string(out), nil
}

func decodeCardBase64(s string) ([]byte, error) {
	cleaned := strings.TrimSpace(s)
	out, err := base64.StdEncoding.DecodeString(cleaned)
	if err != nil {
		out, err = base64.RawStdEncoding.DecodeString(cleaned)
		if err != nil {
			return nil, fmt.Errorf("角色卡 Base64 解码失败：%w", err)
		}
	}
	return out, nil
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x != 0
	case string:
		return x != "" && x != "false" && x != "0"
	default:
		return false
	}
}

func asInt(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		return int(x), true
	case int:
		return x, true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		return n, err == nil
	default:
		return 0, false
	}
}

func asStringSlice(v any) []string {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, elem := range x {
			switch item := elem.(type) {
			case string:
				if t := strings.TrimSpace(item); t != "" {
					out = append(out, t)
				}
			case float64:
				out = append(out, strconv.FormatFloat(item, 'f', -1, 64))
			case bool:
				out = append(out, strconv.FormatBool(item))
			}
		}
		return out
	case string:
		parts := strings.Split(x, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if t := strings.TrimSpace(p); t != "" {
				out = append(out, t)
			}
		}
		return out
	default:
		return nil
	}
}

func asGreetingSlice(v any) []string {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, elem := range x {
			if s, ok := elem.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if strings.TrimSpace(x) != "" {
			return []string{x}
		}
		return nil
	default:
		return nil
	}
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func boolLabel(v bool) string {
	if v {
		return "开启"
	}
	return "关闭"
}
