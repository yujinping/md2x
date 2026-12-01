# md2x

把 Markdown 和 DBML 渲染成**自包含单文件 HTML** 的本地 CLI。

浏览器就是渲染器：不需要起端口、不需要 Web UI，也没有 PDF/Word 转换链路。输出可以直接发给别人、离线打开，或放进 git。

> 这是 Go 重写版。Rust/Tauri 1.6.0 的实现已归档在 tag `archive/rust-v1.6.0`，不再参与构建。

## 特性

- **Markdown**：GFM、表格、任务列表、脚注、标题自动 id、中文强调修正、代码高亮（`docs` 模板）、本地图片内联。
- **DBML**：解析 Table / Column / Ref / Enum / TableGroup / Note / indexes，生成交互式关系图 + 数据字典。
- **Mermaid**：检测到 ` ```mermaid ` 才内联运行时；普通文档不会多背 3.5MB。
- **模板**：`sample`（阅读）、`docs`（侧边栏文档）、`paper`（打印），支持 `--var` 覆盖 CSS 变量。
- **预览**：单个文件或整个文件夹渲染到稳定缓存路径，生成静态 `index.html`，不启动 HTTP 服务；文件夹根部的 `README.md` 直接作为首页。
- **AI 友好**：`--json` 单行输出、稳定退出码、[`skills/md2x`](skills/md2x/SKILL.md) 技能。

## 系统要求

- Go 1.25.1 或更高版本（构建时）
- 无 CGO、无 Rust、无 Node、无 Chrome 依赖

## 构建

```bash
git clone https://github.com/yujinping/md2x.git
cd md2x
go build -o bin/md2x ./cmd/md2x
```

也可以：

```bash
go install ./cmd/md2x
```

## 使用

```bash
# Markdown -> 同目录同名 .html
md2x render README.md

# 指定输出、主题、模板
md2x render docs/guide.md -o guide.html --theme dark --template docs

# DBML -> 关系图 + 数据字典
md2x render schema.dbml -o schema.html --theme light

# stdin
cat README.md | md2x render - -o readme.html

# 预览单个文件/整个文件夹（默认打开系统浏览器）
md2x preview docs/
md2x preview docs/ --json --no-open

# 安装 AI skill
md2x skill install
```

`render` 默认输出到输入文件同目录、扩展名换成 `.html`；`-o -` 把 HTML 写到 stdout。

### JSON 契约

所有命令都支持 `--json`，输出一行 JSON；错误也输出 JSON 并以非 0 退出。

```json
{"ok":true,"command":"render","input":"/abs/a.md","output":"/abs/a.html","kind":"markdown","title":"A","bytes":12345,"headings":6,"has_mermaid":false,"warnings":[]}
```

```json
{"ok":true,"command":"preview","kind":"folder","input":"/abs/docs","root":"/abs/cache/docs-1a2b3c4d5e","output":"/abs/cache/docs-1a2b3c4d5e/index.html","opened":false,"pages":[],"warnings":[]}
```

退出码：`0` 成功，`1` 渲染/IO 失败，`2` 用法错误。

### 预览缓存

- 缓存优先 `os.UserCacheDir()/md2x/preview`，不可写时回退临时目录。
- 可用 `MD2X_CACHE_DIR` 指定。
- 同一输入路径对应稳定目录；重新执行命令后刷新浏览器标签页即可。
- 文件夹内 `.md` / `.markdown` / `.dbml` 会递归渲染；`.git`、`node_modules`、`dist`、`build`、`target` 等目录跳过。
- 页面命名：`a.md` → `a.md.html`，`schema.dbml` → `schema.dbml.html`，相对 `.md` / `.dbml` 链接自动改写。

## 模板

```bash
md2x templates --json
```

| ID | 用途 |
|---|---|
| `sample` | 默认，单栏阅读版式 |
| `docs` | 左侧目录 + 正文，带代码高亮 |
| `paper` | 论文/打印版式 |

模板变量用 `--var key=value` 覆盖，例如：

```bash
md2x render README.md --template docs --var accent=#2f6feb
```

## DBML

支持：

- `Table` / `Project` / `Enum` / `TableGroup` / `Ref` / `Note`
- 列级 `pk`、`not null`、`unique`、`increment`、`default`、`note`、`ref`、`headercolor`、`comment`
- `indexes` 块
- 多列 `Ref`：`table.(a,b) > table.(c,d)`

生成页面包含：

- 关系图：分层布局、正交圆角连线、缩放/拖拽/搜索
- 数据字典：字段、类型、约束、默认值、说明、索引、出向引用
- 枚举与解析 warnings

当前布局是确定性分层布局，不是力导向；大 schema 的美观度不如 dagre/ELK，后续可替换。

## 项目结构

```
assets.go                 //go:embed 模板、静态资源、skill
cmd/md2x/                 CLI：render / preview / templates / skill / version
internal/render/          Markdown、模板、TOC、格式分发
internal/dbml/            DBML 解析、布局、连线路由、页面渲染
internal/preview/         缓存目录、文件夹索引、打开浏览器
skills/md2x/              Agent Skill
templates/                内置模板与运行时资源
docs/implementation.md    实现说明与验收记录
```

## 测试与 CI

```bash
go test ./...
go test -race ./...
go vet ./...
```

CI 见 [`.github/workflows/go.yml`](.github/workflows/go.yml)：在 Go/模板/skill 相关路径变更时跑测试，并交叉编译 linux/amd64、linux/arm64、darwin/amd64、darwin/arm64、windows/amd64。

## 不包含

- PDF / PNG / DOCX 转换：需要 PDF 时用浏览器「打印 → 另存为 PDF」。
- Web UI、`serve`/SSE/token、MCP server：本版用 CLI + skill 覆盖调用面。
- Rust/Tauri 代码：已从 main 移除，归档 tag 为 `archive/rust-v1.6.0`。

## License

见 [LICENSE](LICENSE)。
