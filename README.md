# Go + Viva IDEA Style Editor Demo

## 简介

这个 Demo 使用 **Go** 与原生 GPU 桌面框架 **Viva**（`github.com/vivaui/viva`，macOS Cocoa + Metal 渲染，无 WebView）从零实现一个具备 JetBrains IDEA 风格核心快捷键的桌面代码编辑器演示程序，结合 **Tree-sitter**（`go-tree-sitter`）语法树与 **Chroma v2** 词法高亮，覆盖 33 条光标导航、行编辑、可逆多光标、AST 扩缩选区、括号跳转栈、文件结构大纲、查找替换与单条快捷键就地录制能力。

## 快速开始

### 环境要求

- Go 1.26+（当前验证环境为 Go 1.27.0 `darwin/amd64`）
- macOS Xcode Command Line Tools（用于 Viva Cocoa/Metal 与 Tree-sitter Cgo 编译）

### 运行

```bash
cd go-viva-idea-style-editor-demo
go test ./... -count=1
go build .
./go-viva-idea-style-editor-demo
```

## 注意事项

- 本 Demo 直接拦截 macOS `AppKit` / Viva 的标准化按键事件（`OnShortcut`、`OnKey` 与 `window.TextInput` 的 `TextCommandEvent`），因此在按住 `Option`（如 `⌥←`/`⌥→`、`⌥↑`/`⌥↓`、`⌥⌘L`）或 `⇧⌘[` 时可精确还原物理主键而不受系统字符变形干扰。
- 中文、日文等输入法处于预编辑组合态（`TextSetMarked`）时会自动放行输入法候选框并在光标处绘制下划线，确认上屏后才写入撤销历史。
- 在 **Plain Text** 模式下，行注释、结构大纲与格式化能力会自动关闭并灰度提示，同时 `⌘E` 扩选退化为 `单词 -> 行 -> 段落 -> 全文`；**JSON** 模式则演示“无行注释但具备 AST、大纲与格式化”的半裁剪状态。

- `⌘C`/`⌘X` 遵循 IDEA 习惯：所有光标折叠时复制或剪切光标所在整行（多光标按行号去重、每行带末尾换行），有非空选区时保持选区级语义；剪切压入撤销栈，`⌘Z` 可恢复文本与多光标。
## 教程

### 1. 关键概念与架构分工

- **Viva 原生 GPU 渲染与输入路由**：主窗口通过 `ui.Run` / `app.RunCanvas` 驱动，利用 `components.CodeEditor` 的等宽字符网格视图在 Metal 画布上分层绘制当前行背景、同词高亮、查找命中标记、选区范围、多光标闪烁竖线以及 CJK 双格宽字符对齐文本。
- **纯函数式编辑器状态机（`internal/editor`）**：将 33 条快捷键的文本编辑、多光标演算、列光标锚点与四类可逆栈（选区栈、括号栈、匹配项栈、光标轨迹栈）抽离为无 UI 依赖的纯状态转移与单位操作，并支持文本与选区联合撤销/重做。
- **Tree-sitter + Chroma 多语言语义层（`internal/lang`）**：内置 Go、TypeScript、Python、JSON、Markdown 与 Plain Text 六种模式。前四种通过 `go-tree-sitter` 原生解析构建 AST 作用域、非代码区间（注释/字符串/正则）与结构大纲；Go 格式化直接调用标准库 `go/format.Source`，JSON 调用 `encoding/json.Indent`，语法着色由 `chroma/v2` 按文档缓存切分到各行。
- **键位协议与仓库级持久化（`internal/keymap`）**：用 `Code + KeyLabel + Modifiers` 表达每条命令的默认 macOS 快捷键，支持可配置“跳转时同时选中”控制符（默认 `Shift`，可选 `Alt` / `Ctrl` / `关闭`）、点击键帽就地录制、单条冲突检出与一键重置默认；所有键位变更直接读写当前仓库根目录下的 `keymap.json`（不写入 `~/.config` 等全局目录）。

### 2. Demo 原理

- **精确匹配优先 + 选区修饰符剥离**：匹配物理按键时先在当前语言已启用的命令中执行精确匹配（确保 `⇧⌘[` 优先命中“内收左括号”，而不是被拆解成 `⌘[ + Shift`）；若未命中且启用了跳转选区修饰符，再剥离该修饰符去匹配支持延伸选区的光标导航命令（行首/行尾/文件头尾/词跳转/括号跳转）。
- **IDEA 风格可逆列扩展光标**：`ColumnCaretAnchor` 持久化记录首次触发时的 `(AnchorLine, HeadLine, TargetCells)`。由于等宽网格里中文字符占 2 格而 ASCII 占 1 格，扩展时依据视觉单元格宽 `TargetCells` 在每一行寻找最贴近的字符边界，经过短行后依然记住原始视觉列；从第 2 行往下扩到第 4 行后再按 `⌃⇧↑` 时，会先将 `HeadLine` 从 4 收回 3，而非向上扩出新行。
- **防跨界折断的 AST 扩缩选区**：执行 `⌘E` 扩选时，会同时收集词边界、括号内外范围以及 Tree-sitter 从最深覆盖节点沿 `Parent` 向上回溯的父节点（跳过孤立单字符标点叶节点）；若某行级或段落级候选区间与任何跨行 AST 块或括号对发生首尾部分重叠（例如光标位于 `export class OrderRenderer {|` 紧贴开括号后方），则强制剔除该半截行候选，直接命中 `{}` 内部内容再逐层向外扩展，每次扩展前把原选区压栈供 `⇧⌘E` 精确还原。
- **非代码感知的括号栈跳转**：按 `⌘[` 向外跳左括号或 `⌘]` 跳配对括号前，先向语言分析器查询所有注释、字符串与正则区间并全部跳过，避免字面量里的装饰括号干扰结构导航；同时将起跳位置压入 `BracketHistory`，按 `⇧⌘[` 即可逐层内收回到原光标处。

### 3. 关键代码解读

- `internal/keymap/keymap.go` 与 `internal/keymap/storage.go`：定义 33 条命令枚举与默认映射表 `CommandSpecs`、基于语言能力的裁剪逻辑 `IsCommandEnabled`、物理键事件标准化 `InputFromVivaKeyEvent`、冲突检测 `FindConflicts` 以及仓库根目录 `keymap.json` 的路径探测（依次向上查找 `go.mod`）与读写持久化。
- `internal/lang/treesitter.go`：集成 `tree-sitter-go`、`tree-sitter-typescript`、`tree-sitter-python` 与 `tree-sitter-json`，实现缓存解析、非代码区间收集、结构大纲提取与 AST 作用域查询。
- `internal/lang/highlight.go` 与 `internal/lang/format.go`：实现 Chroma v2 全文词法切片缓存高亮与各语言格式化及光标行列回算。
- `internal/editor/ops.go` 与 `internal/editor/machine.go`：实现 UTF-8 符文边界安全的 Smart Home、词边界导航、行级编辑、可逆列光标、多光标匹配、跨界过滤的 AST 扩缩选区、括号栈、大纲索引、查找替换与撤销/重做状态机。
- `ui_editor.go`、`ui_overlays.go`、`ui_sidebar.go` 与 `main.go`：使用 Viva `ui.Control` 承载 `components.CodeEditor` 与 `window.TextInput` 输入法组合，组装内嵌查找替换栏、跳行栏、悬浮结构大纲、右侧可录制快捷键面板与底部栈状态栏。
- `internal/editor/editor_test.go` 与 `main_test.go`：分别针对 33 条快捷键契约轨迹、开括号防跨界扩选、可逆多光标、能力裁剪以及 Viva 无头驱动 `app.Driver` UI 交互进行自动化验证。
