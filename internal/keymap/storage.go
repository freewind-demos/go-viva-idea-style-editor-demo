package keymap

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
)

// PersistedConfig 定义持久化到仓库根目录 keymap.json 的键位配置结构。
type PersistedConfig struct {
	// SelectionModifier 记录“跳转时同时选中”的修饰符（空字符串表示关闭）。
	SelectionModifier Modifier `json:"selectionModifier"`
	// Bindings 记录各命令当前生效的快捷键绑定表。
	Bindings map[CommandID]Binding `json:"bindings"`
}

// ResolveRepoKeymapPath 定位当前仓库根目录下的 keymap.json 路径，依次探测可执行文件上级、源码路径上级与当前工作目录上级中的 go.mod。
func ResolveRepoKeymapPath() string {
	// 1. 优先从编译后可执行文件所在目录向上查找 go.mod。
	if exe, err := os.Executable(); err == nil {
		if root, ok := findGoModRoot(filepath.Dir(exe)); ok {
			return filepath.Join(root, "keymap.json")
		}
	}
	// 2. 通过 runtime.Caller(0) 定位源码树位置并向上查找 go.mod（支持从任意目录启动）。
	if _, file, _, ok := runtime.Caller(0); ok {
		if root, found := findGoModRoot(filepath.Dir(file)); found {
			return filepath.Join(root, "keymap.json")
		}
	}
	// 3. 回落到当前工作目录向上查找 go.mod，或直接使用当前工作目录。
	if wd, err := os.Getwd(); err == nil {
		if root, ok := findGoModRoot(wd); ok {
			return filepath.Join(root, "keymap.json")
		}
		return filepath.Join(wd, "keymap.json")
	}
	return "keymap.json"
}

// findGoModRoot 从起始目录逐级向上查找包含 go.mod 的仓库根目录。
func findGoModRoot(startDir string) (string, bool) {
	// 规范化绝对路径后逐级检查 go.mod 是否存在。
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", false
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !info.IsDir() {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

// LoadConfig 从指定路径读取键位配置；若文件不存在则返回 exists=false。
func LoadConfig(path string) (PersistedConfig, bool, error) {
	// 读取配置文件字节内容。
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return PersistedConfig{}, false, nil
		}
		return PersistedConfig{}, false, err
	}
	// 反序列化 JSON 配置并规范化所有已知命令的修饰符顺序。
	var raw PersistedConfig
	if err := json.Unmarshal(data, &raw); err != nil {
		return PersistedConfig{}, true, err
	}
	cleaned := make(map[CommandID]Binding, len(raw.Bindings))
	for id, b := range raw.Bindings {
		if _, known := SpecOf(id); !known || b.Code == "" {
			continue
		}
		cleaned[id] = Binding{
			Code:      b.Code,
			KeyLabel:  b.KeyLabel,
			Modifiers: SortModifiers(b.Modifiers),
		}
	}
	return PersistedConfig{
		SelectionModifier: normalizeSelectionModifier(raw.SelectionModifier),
		Bindings:          cleaned,
	}, true, nil
}

// SaveConfig 将当前跳转控制符与 33 条快捷键配置格式化写入指定 JSON 文件。
func SaveConfig(path string, selMod Modifier, bindings map[CommandID]Binding) error {
	// 确保父目录存在。
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// 复制并规范化快捷键表后按缩进 JSON 落盘。
	outBindings := make(map[CommandID]Binding, len(bindings))
	for id, b := range bindings {
		if _, known := SpecOf(id); !known || b.Code == "" {
			continue
		}
		outBindings[id] = Binding{
			Code:      b.Code,
			KeyLabel:  b.KeyLabel,
			Modifiers: slices.Clone(SortModifiers(b.Modifiers)),
		}
	}
	payload := PersistedConfig{
		SelectionModifier: normalizeSelectionModifier(selMod),
		Bindings:          outBindings,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// normalizeSelectionModifier 校验跳转扩选修饰符枚举值，非法值回落到默认 Shift。
func normalizeSelectionModifier(m Modifier) Modifier {
	// 仅允许 None / Shift / Alt / Ctrl 四种取值。
	switch m {
	case ModNone, ModShift, ModAlt, ModCtrl:
		return m
	default:
		return ModShift
	}
}
