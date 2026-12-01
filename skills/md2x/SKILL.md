---
name: md2x
description: 用本地 md2x CLI 把 Markdown 或 DBML 渲染成自包含 HTML，并在系统浏览器中预览单个文件或整个文件夹。当用户说「预览这个 md / 这个文件夹」「把 Markdown 转成 HTML」「渲染数据库 schema / DBML 图」「生成可交付的 HTML 文档」时使用。无需启动 Web 服务。
---

# md2x

md2x 是本地 CLI：Markdown / DBML → 单文件 HTML。浏览器就是渲染器，不需要起端口、token 或 Web UI。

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

## 命令决策表

| 用户意图 | 命令 |
| --- | --- |
| 预览一个 `.md` / `.markdown` / `.dbml` | `md2x preview <file> --json --no-open` |
| 预览一个文件夹 | `md2x preview <dir> --json --no-open` |
| 生成最终 HTML 文件 | `md2x render <file> --json` |
| 指定输出路径 | `md2x render <file> -o <out.html> --json` |
| 深色主题 | 追加 `--theme dark` |
| 换模板 | 追加 `--template docs` 或 `--template paper` |
| 看内置模板 | `md2x templates --json` |
| 安装本 skill | `md2x skill install` |

规则：

- 一律加 `--json`，只解析 stdout 的一行 JSON；不要把 HTML 打印到对话里。
- 预览默认会打开浏览器。自动化、CI 或用户只要路径时加 `--no-open`。
- 不要在预览后重复 `render`；预览输出本身就是可交付的 HTML。
- 输入是文件夹时，md2x 会递归渲染 `.md`、`.markdown`、`.dbml`，跳过 `.git`、`node_modules`、`dist`、`build` 等目录；根部有 `README.md` 时它就是首页，内容同时写成 `index.html`，否则 `index.html` 是文件索引页。
- 单文件输出形如 `a.md.html`、`schema.dbml.html`；文件夹内所有页面用同样的后缀，`.md` / `.dbml` 相对链接会被自动改写，点击可跳转。

## JSON 契约

### preview

```json
{"ok":true,"command":"preview","kind":"folder","input":"/abs/docs","root":"/Users/me/Library/Caches/md2x/preview/docs-1a2b3c4d5e","output":"/Users/me/Library/Caches/md2x/preview/docs-1a2b3c4d5e/index.html","opened":false,"pages":[{"input":"/abs/docs/a.md","output":"/abs/.../a.md.html","rel":"a.md","title":"A","kind":"markdown","bytes":12345}],"warnings":[]}
```

- `kind`：`file` 或 `folder`。
- `output`：要打开/返回给用户的绝对路径。
- `pages`：每个源文件对应的 HTML。
- `warnings`：单文件渲染失败、文件过大等；`ok` 仍可能为 true。

### render

```json
{"ok":true,"command":"render","input":"/abs/a.md","output":"/abs/a.html","kind":"markdown","title":"A","bytes":12345,"headings":6,"has_mermaid":true,"warnings":[]}
```

DBML 结果用 `kind:"dbml"`、`tables`、`refs` 代替 `headings`/`has_mermaid`。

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
- 不支持：Word/PDF 转换。需要 PDF 时让用户在浏览器里「打印 → 另存为 PDF」。
- 模板：`sample`（默认，阅读版式）、`docs`（侧边栏文档）、`paper`（论文/打印）。
- Mermaid 运行时按需内联，离线可用；只有文档包含 Mermaid 时才会增加约 3.5 MB。
- 输出是自包含 HTML：CSS、高亮、Mermaid、图片都在文件里，可直接发给别人。

## 排错

- `command not found`：按上面的构建命令安装，确保 `bin` 在 `PATH`。
- 浏览器没弹出：检查是否加了 `--no-open`；在无桌面环境里这是预期行为，直接使用 `output` 路径。
- 文件夹没有页面：确认扩展名是 `.md`、`.markdown` 或 `.dbml`，且不在被跳过的目录里。
- 改了文件页面没变：重新执行预览命令，然后刷新浏览器标签页；缓存路径对同一输入是固定的。
- DBML 解析警告：把 `warnings` 里的行号贴给用户，常见原因是 `Ref` 指向不存在的表/字段。
