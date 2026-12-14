# 规格：embed 模式支持宿主调色板（B 方案）

> 来源：cdx（Codex Web GUI，`/Users/yujinping/data/workspace/yujinping.top/cdx`）的右侧栏用
> `GET /api/md2x/preview` → `md2x render --embed` 的 iframe 预览 Markdown。
> 状态：**待 md2x 实现**（cdx 侧已用临时方案兜住，见 §0.3）

## 0. 背景

### 0.1 现象

宿主（cdx）暗色主题下预览「很难看」，亮色主题正常。

### 0.2 原因

`templates/embed/template.html` 里 `html, body { background: transparent }`，画布由宿主决定；
而暗色变量写死为 GitHub 深色画布 `#0d1117` 的一套值：

```css
html[data-theme="dark"] { --fg:#e6edf3; --fg-dim:#9198a1; --border:#30363d; --accent:#4493f8; --code-bg:#161b22; }
```

这套值是相对 `#0d1117` 调的（`canvas-subtle #161b22` 比画布亮 1.09:1、`border #30363d` 亮 1.55:1）。
宿主面板是更亮、偏紫灰的 `#33333b`，照搬后：

| 元素 | 对 `#0d1117` | 对 cdx `#33333b` |
| --- | --- | --- |
| 代码块 / 表头 / kbd（canvas-subtle） | 略亮，浮起 ✅ | **更暗**（1.38:1），像挖洞 ❌ |
| 边框 / hr / 表格线（border-default） | 1.55:1 可见 ✅ | **1.03:1，消失** ❌ |
| 引用 / 脚注（fg-dim） | 6.5:1 ✅ | 4.3:1，发灰 ❌ |

亮色没问题：宿主白底与 `#f6f8fa / #d0d7de / #59636e` 本来就是一套。

### 0.3 现在的临时方案（cdx 侧，待本规格落地后删除）

cdx 在拿到 `--embed` 输出后、写缓存前，往 `</head>` 前注入：

```html
<style data-cdx-palette>
html[data-theme="dark"]{--fg:#ededef;--fg-dim:#c9c9cf;--border:#4d4d58;--accent:#4f8cff;--code-bg:#393942}
</style>
```

亮色不注入（字节级不变）。这只是兜底：宿主拿不到官方口子，且 `--var` 只能覆盖
`accent` / `doc_font_size` 两个模板变量。

## 1. 需求

1. **模板变量补齐**：embed 模板把 `fg` / `fg_dim` / `border` / `code_bg` 也声明为 template vars，
   默认值保持今天的值（不传 `--var` 时输出与 1.8.11 一致）。
2. **按主题分别覆盖**：`--var` 需要能指定主题作用域，例如 `--var dark.code_bg=#393942`
   （或 `--var code_bg@dark=...`，命名自定），生成：

   ```css
   html[data-theme="dark"] { --code-bg: #393942 }
   ```

   现在 `varsCSS()` 把同一份声明同时写进 `:root` 和 `html[data-theme="dark"]`，
   无法表达"亮色一套、暗色一套"。
3. **运行时调色板（可选但推荐）**：桥接消息扩展为

   ```js
   { type: "md2x:theme", theme: "dark", vars: { "--code-bg": "#393942", "--border": "#4d4d58" } }
   ```

   iframe 收到后 `documentElement.style.setProperty` 逐个应用（仅接受 `--[a-z][a-z0-9-]*` 名字、
   拒绝含 `;{}<>` 的值），切到 light 时清掉；不重渲染、不写 localStorage、不发网络请求。
   这样宿主切主题不需要重新 `render`。
4. **安全**：值仍走现有 `sanitizeVarValue` 同款白名单；未知变量忽略并计入 warnings。

## 2. 非目标

- 不改变亮色默认输出。
- 不引入宿主 CSS 继承 / 读取 `window.parent` 样式（跨域不成立）。
- 不重做语法高亮配色（GitHub dark prettylights 在浅色 pastel 范围内，换画布后仍可读）。

## 3. 验收

1. `md2x render x.md -o - --embed --theme dark --var dark.code_bg=#393942` 只在
   `html[data-theme="dark"]` 写 `--code-bg`，`:root` / light 不受影响。
2. 不带 `--var` 时，`--embed` 输出与本规格落地前的 golden 样本逐字节一致。
3. 桥消息带 `vars` 时变量即时生效，`md2x:ready` / `md2x:theme` 协议向后兼容
   （老宿主只发 `theme` 仍然工作）。
4. 注入 `--border: red;}body{display:none` 这类值被拒绝，warnings 里有记录。
5. 单测覆盖 §3.1–3.4；embed 的既有测试（主题切换、无 localStorage）保持绿色。

## 4. 完成后 cdx 侧怎么接

- `internal/web/md2x.go` 删掉 `md2xDarkPalette` / `injectMd2xPalette` 与对应测试，
  改为渲染时传 `--var dark.fg=#ededef --var dark.fg_dim=#c9c9cf --var dark.border=#4d4d58
  --var dark.code_bg=#393942 --var dark.accent=#4f8cff`（值来自 `public/style.css` 的暗色 token）；
  主题切换用带 `vars` 的 `md2x:theme` 消息。
- 对应 cdx spec：`docs/superpowers/specs/2026-12-14-md2x-dark-palette.md`（A 方案，临时）。
