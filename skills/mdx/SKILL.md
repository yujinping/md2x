---
name: mdx
description: mdx 技能（/mdx）：用本地 md2x CLI 把 Markdown 或 DBML 渲染成自包含 HTML，并在系统浏览器或 DSH Web 侧边栏中预览单个文件或整个文件夹；需要交付文件时用 `md2x pdf` 调本机 Chromium 打印成带书签的 PDF。当用户说「预览这个 md / 这个文件夹」「把 Markdown 转成 HTML」「导出 PDF / 带目录书签的 PDF」「渲染数据库 schema / DBML 图」「生成可交付的 HTML 文档」时使用。无需启动 Web 服务。
---

# mdx

`mdx` 是 md2x 的 Agent Skill（调用名 `/mdx`）；它驱动本机 `md2x` CLI：Markdown / DBML → 单文件 HTML。浏览器就是渲染器，不需要起端口、token 或 Web UI。

## 前置检查

```bash
command -v md2x && md2x version --json
```

没有安装时，在仓库根目录构建：

```bash
go build -o bin/md2x ./cmd/md2x
# 或在仓库根目录
go install ./cmd/md2x
```

## 运行环境：DSH Web 还是普通 CLI

DSH Web 会给每个 shell 会话注入 `DSH_WEB_URL`。先判断：

```bash
[ -n "${DSH_WEB_URL:-}" ] && echo dsh-web || echo cli
```

- `dsh-web`：**不要**让 md2x 去开系统浏览器（用户可能远程访问，浏览器开在别处，甚至没有桌面）。渲染一律加 `--no-open`，拿到 `output` 绝对路径后，用 `present` 工具把 HTML 交付给 DSH Web——界面里的交付文件卡片带「在侧边栏预览」，HTML 会在 DSH Web 的文档预览侧栏里渲染。回复里同时给出路径，用户也能从文件树打开。
- `cli`：保持默认行为，`md2x preview` 直接打开系统浏览器。

## 命令决策表

| 用户意图 | 命令 |
| --- | --- |
| 预览一个 `.md` / `.markdown` / `.dbml` | `md2x preview <file> --json --no-open` |
| 预览一个文件夹 | `md2x preview <dir> --json --no-open`（默认合成一个 HTML） |
| 逐页预览文件夹 | 追加 `--no-bundle` |
| 排除文件或子目录 | 追加 `--exclude <path-or-glob>`（可重复） |
| 生成最终 HTML 文件 | `md2x render <file> --json` |
| 指定输出路径 | `md2x render <file> -o <out.html> --json` |
| 整个文件夹合并成单个 HTML | `md2x render <dir> -o <out.html> --json` |
| 深色主题 | 追加 `--theme dark` |
| 图表策略 | 追加 `--diagram auto\|d2\|svg\|mermaid` |
| 换模板 | 追加 `--template docs`、`--template catalog` 或 `--template paper` |
| 看内置模板 | `md2x templates --json` |
| 探测二进制能力（不解析版本号） | `md2x capabilities --json` |
| 宿主 iframe 嵌入页（无外壳 + bridge） | `md2x render <file> -o - --embed --theme dark --meta=stderr --no-config --root <dir>` |
| 导出 PDF（带书签/标签/目录跳转） | `md2x pdf <file> -o <out.pdf> --json` |
| 整个文件夹导出一本 PDF | `md2x pdf <dir> -o <out.pdf> --json` |
| 改纸张 / 横向 | 追加 `--paper A4\|A3\|A5\|Letter\|210x297`、`--landscape` |
| 确认本机有没有可用浏览器 | `md2x pdf --check --json` |
| 安装本 skill | `md2x skill install` |

规则：

- 一律加 `--json`，只解析 stdout 的一行 JSON；不要把 HTML 打印到对话里。
- 预览默认会打开浏览器。自动化、CI、检测到 `DSH_WEB_URL` 或用户只要路径时加 `--no-open`；DSH Web 里再按上一节用 `present` 交付。
- 交付给 DSH Web 时一次只 `present` 少数几个入口文件（如 `index.html` 或聚合后的单文件），不要逐个交付整个文件夹。
- 不要在预览后重复 `render`；预览输出本身就是可交付的 HTML。
- 用户要 PDF 时直接跑 `md2x pdf`：它会复用同一份 HTML 打印，书签由 h1–h6 生成，彩色 emoji 与页内目录跳转都保留。**本机没有 Chrome/Edge/Brave/Chromium 时命令会返回 `1`**——如实转述错误并请用户装一个 Chromium 系浏览器，不要改用「让用户自己 Cmd+P」或建议装 puppeteer/wkhtmltopdf。
- 用户说「排除 xxx」「别把 yyy 渲染进去」「忽略 zzz 目录」时，直接追加 `--exclude xxx`（`render <dir>` 和 `preview <dir>` 都支持，可重复），不要追问。规则：相对输入目录的路径，如 `--exclude drafts/`、`--exclude sub/old.md`；不带斜杠时按文件名/目录名匹配任意层级（`--exclude CHANGELOG.md`）；支持通配符（`--exclude '*.dbml'`、`--exclude 'drafts/*.md'`）；命中目录会连同整棵子树一起跳过。
- 输入是文件夹时默认**单文件模式**：递归收集 `.md`、`.markdown`、`.dbml`（跳过 `.git`、`node_modules`、`dist`、`build`、`vendor` 等），合成一个 `index.html`，`kind` 为 `bundle`，带侧栏文档目录、章节锚点、跨文档链接与 DBML 数据字典。这是默认行为，不需要用户额外要求，也不要再问「要不要合成一个文件」。浏览器标签页标题会随当前文档变成「文档标题 · 合集名」（合集名取 `--title`，否则是目录名）；`--no-bundle` 逐页模式每页只有一篇，标题天然就是该篇标题。
- 用户明确要「每个文件一个页面 / 文件索引」或需要逐页链接时，才加 `--no-bundle`（`kind` 回到 `folder`，根部 `README.md` 作为首页）；也可在 `~/.config/md2x/config.toml` 写 `bundle = false` 把默认改回逐页，命令行 `--bundle` / `--no-bundle` 始终优先。
- 单文件输出形如 `a.md.html`、`schema.dbml.html`；逐页模式下文件夹内所有页面用同样的后缀，`.md` / `.dbml` 相对链接会被自动改写，点击可跳转。
- 用户说「发给别人只要一个文件」「把整个目录合成一个 HTML」时，`md2x preview <dir>` 已经默认满足；要落在指定路径就再用 `md2x render <dir> -o <out.html>`（`kind:"bundle"`，默认输出 `<dir>.html`）。
- 图表默认 `--diagram auto`：flowchart/graph 在 PATH 有 `d2` 时自动转 D2 渲染；其余 Mermaid 用本机 Chrome 烘成静态 SVG；工具缺失或渲染失败自动回退 Mermaid 运行时。`--diagram mermaid` 可强制保留运行时，`svg` 强制烘焙（不转 D2）。
- **D2 是外部 CLI，不随 md2x 安装**（md2x 不链接 d2lib）。需要 D2 布局时先 `brew install d2`，或从 https://github.com/d2lang/d2/releases 下载二进制放进 PATH；`MD2X_D2` 可指定路径。实测 v0.10.1。没有 d2 时 flowchart 仍会用 Chrome 烘焙成 Mermaid SVG。

## 嵌入式预览（供宿主程序调用）

给编辑器/桌面客户端在 sandbox iframe 里预览时用，不要把结果贴进对话：

```bash
md2x render /abs/doc.md -o - --embed --theme dark --meta=stderr --no-config --root /abs/workspace
```

- stdout 是完整 HTML，stderr 是一行元数据 JSON（`bytes`、`sha256`、`warnings`、`diagram`、`embed`、`link_mode`）；
- `--embed` 去掉顶栏/品牌/目录/主题按钮/SEO，主题固定（`auto` → `light`），注入 `md2x:ready/height/link/theme` bridge；本地 `.md` 链接默认走 `--link-mode=message`；
- `--root` 限制本地图片与链接的读取边界，越界默认不读取并 warning，`--strict-root` 才报 `root_escape`；
- `--max-output` 限制产物体积（`16MiB` 这类单位可用），超限报 `output_too_large`；
- `--no-config` 隔离用户配置，宿主应始终带上；
- 页面仍是完整 HTML 且保留 Markdown 原始 HTML，宿主必须用 `sandbox="allow-scripts"` 且不要加 `allow-same-origin`。

## JSON 契约

### preview

文件夹预览默认输出一个聚合页：

```json
{"ok":true,"command":"preview","kind":"bundle","input":"/abs/docs","root":"/Users/me/Library/Caches/md2x/preview/docs-1a2b3c4d5e","output":"/Users/me/Library/Caches/md2x/preview/docs-1a2b3c4d5e/index.html","opened":false,"docs":10,"bytes":1234567,"pages":[],"warnings":[]}
```

`--no-bundle` 时回到逐页模式：

```json
{"ok":true,"command":"preview","kind":"folder","input":"/abs/docs","root":"/Users/me/Library/Caches/md2x/preview/docs-1a2b3c4d5e","output":"/Users/me/Library/Caches/md2x/preview/docs-1a2b3c4d5e/index.html","opened":false,"pages":[{"input":"/abs/docs/a.md","output":"/abs/.../a.md.html","rel":"a.md","title":"A","kind":"markdown","bytes":12345}],"warnings":[]}
```

- `kind`：`file`、`folder` 或 `bundle`（文件夹默认）。
- `output`：要打开/返回给用户的绝对路径；bundle 模式下就是唯一产物。
- `docs` / `bytes`：bundle 模式的文档数与 HTML 字节数。
- `pages`：仅逐页模式有意义。
- `warnings`：单文件渲染失败、文件过大等；`ok` 仍可能为 true。

### render

```json
{"ok":true,"command":"render","input":"/abs/a.md","output":"/abs/a.html","kind":"markdown","title":"A","bytes":12345,"headings":6,"has_mermaid":true,"warnings":[]}
```

DBML 结果用 `kind:"dbml"`、`tables`、`refs` 代替 `headings`/`has_mermaid`。

文件夹聚合用 `kind:"bundle"` 和 `docs` 篇数：

```json
{"ok":true,"command":"render","input":"/abs/docs","output":"/abs/docs.html","kind":"bundle","title":"docs","bytes":1234567,"docs":10,"headings":366,"has_mermaid":true,"warnings":[]}
```

### 错误

```json
{"ok":false,"command":"preview","error":"no .md, .markdown or .dbml files under /abs/empty"}
```

退出码：`0` 成功，`1` 渲染/IO 失败，`2` 用法错误。

## 回复用户

1. 执行命令，取 `output`。
2. 用一句话说明渲染了什么、文件在哪；需要时给出 `file://` 链接或直接说“已在浏览器打开”。
3. 预览文件夹时，提醒用户：改完源文件后重新执行同一条命令，刷新标签页即可。
4. 有 `warnings` 时原样转述关键项，不要吞掉。

## 能力边界

- 支持：Markdown（GFM、表格、任务列表、脚注、本地图片内联、Mermaid 客户端渲染；`docs` 模板带代码高亮）、DBML（表/字段/索引/Ref/Enum/TableGroup，交互式关系图 + 数据字典）。
- 支持 PDF：`md2x pdf` 用本机 Chromium 无头打印，保留版式、彩色 emoji、页内目录链接、按标题生成的 PDF 书签与无障碍标签。
- 不支持：Word 转换。PDF 不依赖 Node / puppeteer / wkhtmltopdf，但**必须**本机有 Chromium 系浏览器。
- 模板：`sample`（默认，阅读版式）、`docs`（侧边栏文档）、`catalog`（目录抽屉：目录文件 / 章节目录，可收起）、`paper`（论文/打印）。
- 本机默认值可写在 `~/.config/md2x/config.toml`（`template = "catalog"`、`theme = "dark"`），不传对应参数时生效；`md2x config --json` 可查当前读取的文件、每个键的取值与来源；命令行参数优先。
- Mermaid 图表默认在构建期烘成静态 SVG（浅/深两套），离线可用；没有工具时才回退运行时（约 3.5 MB）。flowchart 有 `d2` CLI 时优先转 D2。
- 输出是自包含 HTML：CSS、高亮、Mermaid、图片都在文件里，可直接发给别人；文件夹聚合后也只有一个 HTML，不需要携带其他页面。

## 排错

- `command not found`：按上面的构建命令安装，确保 `bin` 在 `PATH`。
- 浏览器没弹出：检查是否加了 `--no-open`；在无桌面环境里这是预期行为，直接使用 `output` 路径。
- 文件夹没有页面：确认扩展名是 `.md`、`.markdown` 或 `.dbml`，且不在被跳过的目录里。
- 改了文件页面没变：重新执行预览命令，然后刷新浏览器标签页；缓存路径对同一输入是固定的。
- DBML 解析警告：把 `warnings` 里的行号贴给用户，常见原因是 `Ref` 指向不存在的表/字段。
- 图表没有变成静态 SVG：确认 Chrome 可用（`MD2X_CHROME` 可指定），flowchart 想走 D2 还需 `d2`（`brew install d2`）；缓存位于 `~/Library/Caches/md2x/diagrams`，可删掉后重试。
