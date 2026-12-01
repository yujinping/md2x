# md2x：Go 实现说明

> 状态：第一版可运行（2026-11-30，已合并到 `main`）
> 范围：Markdown + DBML + Mermaid，HTML-only；不做 Word/PDF，不做 Web UI/MCP。
> Rust/Tauri 1.6.0 已归档在 tag `archive/rust-v1.6.0`；本文只记录 Go 版的**实际落地结果**与验收方式。

## 1. 这一版做了什么

三件事：

1. **HTML-only core**：Markdown、DBML 都能渲染成自包含单文件 HTML；CSS、图片、按需的 Mermaid 运行时都内联，`docs` 模板还内联 highlight.js。
2. **`preview`**：一条命令把单个文件或整个文件夹渲染到固定缓存目录，并打开系统浏览器；支持 `--json` 与 `--no-open`，不启动 HTTP 服务。
3. **md2x skill**：`skills/md2x/SKILL.md`，让 AI 客户端把「预览这个文件/文件夹」翻译成 CLI 调用；可用 `md2x skill install` 安装。

不包含：Tauri GUI、`serve`/SSE/token、MCP server、Word/PDF 转换、编辑器式 Web UI。Rust/Tauri 代码已从 `main` 删除，归档在 tag `archive/rust-v1.6.0`。

## 2. 代码结构

```
assets.go                       //go:embed 模板、静态资源、skill
cmd/md2x/main.go                CLI：render / preview / templates / skill / version
internal/render/
  file.go                      按扩展名分发 Markdown / DBML
  markdown.go                  goldmark + GFM + CJK 强调 + 图片内联 + Mermaid
  template.go                  内置/外部模板加载、变量、占位符填充
  toc.go                       标题 id 与扁平目录
  types.go                     Options / Result
internal/dbml/
  model.go                     Schema / Table / Column / Ref / Enum / Group
  parser.go                    DBML 解析器
  layout.go                    分层布局、正交连线路由
  render.go                    关系图 + 数据字典页面
  assets.go                    页面内联 CSS/JS
internal/preview/preview.go    缓存目录、文件夹递归、静态 index、打开浏览器
skills/md2x/SKILL.md           Agent Skill
```

模板与 Mermaid 复用仓库根目录的 `templates/`：`go:embed` 只能引用当前目录及子目录，所以 `assets.go` 放在模块根，通过 `md2x.Assets` 暴露给 `internal/render`。

## 3. 命令与 JSON 契约

### render

```bash
md2x render README.md
md2x render schema.dbml -o schema.html --theme dark
md2x render README.md --template docs --var accent=#2f6feb --json
```

默认输出：输入文件同目录、扩展名换成 `.html`。`-o -` 把 HTML 写到 stdout（此时不能配 `--json`）。

```json
{"ok":true,"command":"render","input":"/abs/a.md","output":"/abs/a.html","kind":"markdown","title":"A","bytes":12345,"headings":6,"has_mermaid":true,"warnings":[]}
```

DBML 用 `kind:"dbml"`、`tables`、`refs`。

### preview

```bash
md2x preview README.md
md2x preview docs/ --json --no-open
```

- 单文件输出：`<cache>/<name>-<hash>/<file>.md.html`。
- 文件夹输出：`<cache>/<name>-<hash>/index.html`，递归渲染 `.md`、`.markdown`、`.dbml`，跳过 `.git`、`node_modules`、`dist`、`build`、`target`、`.gocache` 等目录。
- 首页：文件夹根部有 `README.md`（大小写不敏感）时，它的渲染结果同时写成 `index.html`，`README.md.html` 仍然保留；没有 README 时 `index.html` 是文件索引页。
- 缓存路径对同一个输入是固定的，刷新浏览器标签页即可看到最新结果；每次运行会重建该目录，避免已删除文件残留。
- 缓存优先用 `os.UserCacheDir()`（macOS 为 `~/Library/Caches/md2x/preview`），不可写时回退 `os.TempDir()`；可用 `MD2X_CACHE_DIR` 指定。
- 文件夹内页面命名为 `a.md.html`、`schema.dbml.html`，相对 `.md` / `.markdown` / `.dbml` 链接会被改写成对应的 `.html`。
- 默认打开系统浏览器：macOS `open`、Linux `xdg-open`、Windows `rundll32 url.dll,FileProtocolHandler`。`--no-open` 只渲染并打印路径。

```json
{"ok":true,"command":"preview","kind":"folder","input":"/abs/docs","root":"/abs/cache/docs-hash","output":"/abs/cache/docs-hash/index.html","opened":false,"pages":[{"input":"/abs/docs/a.md","output":"/abs/cache/docs-hash/a.md.html","rel":"a.md","title":"A","kind":"markdown","bytes":12345}],"warnings":[]}
```

### templates / version / skill

```bash
md2x templates --json
md2x version --json
md2x skill show
md2x skill install            # 默认 ~/.agents/skills/md2x/SKILL.md
md2x skill install --dir DIR
```

退出码：`0` 成功，`1` 渲染/IO 失败，`2` 用法错误。`--json` 模式下错误也输出一行 JSON：`{"ok":false,"command":"...","error":"..."}`。

参数可以放在位置参数前后：`md2x render a.md -o a.html --json` 与 `md2x render -o a.html --json a.md` 等价。

## 4. 实现要点

### Markdown

- goldmark 1.8.7：GFM、脚注、标题自动 id；`goldmark-cjk-friendly` 修正中文强调的断行/标点。
- 启用 `WithUnsafe`，允许 Markdown 中的原始 HTML；输出是本地可信文件，和 Rust 版行为一致。
- YAML front matter 的 `title` 参与标题解析。
- 标题优先级：`--title` > front matter > 开头 H1 > 文件名。内置模板有 `{{TITLE}}` 时，会删掉与标题重复的开头 H1，避免页面出现两个标题，TOC 也不再包含它。
- 本地图片按扩展名读取并转成 `data:<mime>;base64`，单张上限 25MB；缺失图片产生 warning。这样 HTML 可以单独发给别人。
- 只有检测到 ` ```mermaid ` 代码块时才内联 gzip 解压后的 Mermaid 运行时；普通文档不会平白多 3.5MB。Mermaid 在浏览器里渲染，不依赖 Chrome/CDP。
- 代码高亮由模板决定：`docs` 模板自带 highlight.js + atom-one-dark；`sample`/`paper` 不注入高亮脚本，代码块保持等宽排版。
- 模板里的 `{{TOC}}`、`{{TITLE}}` 等占位符会被替换；模板注释中提及占位符的整段注释会被删除，避免把目录注入 CSS 注释。
- 全宽模式通过 `--full-width` 注入覆盖 CSS，隐藏 `docs` 模板的侧边栏并放开阅读宽度。

### DBML

- 解析：`Table`、`Project`、`Enum`、`TableGroup`、`Ref`、`Note`、`indexes`，列级 `pk / not null / unique / increment / default / note / ref / headercolor / comment / name / type / delete / update`，多列 `Ref`（`table.(a,b) > table.(c,d)`）。
- 布局：按 Ref 方向做 DFS 分层，`<` 方向反转，`<>` 不参与分层；每层最多 8 张表，超出拆子列；孤立表放最后一层。回边/同列边走顶部/右侧 lane，避免穿过节点。
- 连线：正交折线 + 圆角；`>` 多对一、`<` 一对多、`-` 一对一、`<>` 多对多；端点 marker 用 `m-one` / `m-many`。
- 页面：顶部统计、主题切换、关系图/数据字典 tabs、画布搜索/缩放/拖拽、字典搜索、索引与外向 Ref、枚举、解析 warnings。页面完全自包含，可离线打开。
- 当前是 v1 布局：没有力导向、没有手工拖拽节点、没有导出 SVG/PNG；表很多时依赖画布缩放与搜索。

### Preview

- 不启动服务：没有端口、token、SSE、路径穿越面；浏览器直接打开 `file://`。
- 文件夹索引是静态 HTML，不依赖 JS；暗色模式用 `prefers-color-scheme`。
- 渲染失败的文件不会中断整个文件夹，会进入 `warnings`；全部失败/没有可渲染文件才返回错误。
- 单文件最多 16MB，文件夹最多 500 个页面；超出会截断并 warning。

## 5. 构建与测试

本机沙箱里默认 module cache 不可写，以下命令使用工作区缓存（正常环境直接 `go build` 即可）：

```bash
export GOSUMDB=off
export GOPATH=$PWD/.gocache/gopath
export GOMODCACHE=$PWD/.gocache/gopath/pkg/mod
export GOCACHE=$PWD/.gocache/build

go build -o bin/md2x ./cmd/md2x
go test ./...
go vet ./...
```

CI：

- [`.github/workflows/go.yml`](../.github/workflows/go.yml) 在 Go/模板/skill 相关路径的 push 和 pull_request 上运行。
- `test` job：`go build ./...`、`go vet ./...`、`go test -race -count=1 ./...`。
- `build` job：矩阵构建 `linux/amd64`、`linux/arm64`、`darwin/amd64`、`darwin/arm64`、`windows/amd64`，产物上传为 `md2x-go-<os>-<arch>` artifact。
- tag `v*` 触发同一 workflow，产物保留 7 天；当前不自动创建 GitHub Release。

测试覆盖：

- `internal/render`：Markdown 基线（标题、Mermaid、图片内联、TOC、无残留占位符）、链接改写、三套内置模板、缺 `{{BODY}}` 的模板报错。
- `internal/dbml`：基线 3 表/3 Ref 解析、渲染包含 SVG/字典/marker、空 schema。
- `internal/preview`：文件夹递归、`.git` 跳过、`.md`/`.dbml` 链接改写、README 作为 index、无 README 时的静态索引、单文件稳定缓存路径、无支持文件报错。
- `cmd/md2x`：位置参数前后混排、类型识别、默认输出、`render --json` 成功/失败契约。

基线验证：

- Markdown/DBML 测试使用 `internal/render/testdata/` 与 `internal/dbml/testdata/` 中的固定样本，干净 checkout 可直接跑。
- 需要人工检查时，可执行 `md2x render internal/render/testdata/a.md -o /tmp/a-go.html` 与 `md2x render internal/dbml/testdata/schema.dbml -o /tmp/schema-go.html`。

## 6. 已知差距 / 下一步

1. **Mermaid 体积**：客户端方案让含图文档从 323KB 变成约 3.6MB。后续可选：构建时用 headless Chrome 烘焙 SVG，或按需 CDN/外链运行时；当前优先离线与零 Chrome 依赖。
2. **DBML 布局**：v1 是确定性分层布局；大 schema 的美观度不如 dagre/ELK。可按需引入布局库或增加手工坐标。
3. **字体/模板保真**：Markdown 的排版依赖模板与系统字体；与归档的 Rust 输出做像素级对比尚未自动化。`sample`/`paper` 也没有 highlight.js，需要语法着色时用 `docs` 模板。
4. **MCP**：本版未实现；CLI + skill 已覆盖 AI 调用面，后续可按官方 Go SDK 加薄适配。
5. **文件夹资源**：图片已内联；PDF/附件等非图片相对链接尚未复制到缓存目录。
6. **发布**：当前版本 `1.7.1`；跨平台二进制由 Go CI 构建，tag 时自动生成 `SHA256SUMS.txt` 并按 `.github/release-notes/<tag>.md` 创建 GitHub Release；Homebrew/npm 分发、`md2x skill install` 的默认目录约定待定。

## 7. 验收清单

- [x] `go build ./...`、`go test ./...`、`go vet ./...` 通过。
- [x] `md2x render a.md --json` 输出合法 JSON，HTML 可离线打开，标题不重复，Mermaid 可渲染。
- [x] `md2x render schema.dbml --json` 输出关系图 + 数据字典，3 表/3 Ref 正确。
- [x] `md2x preview <dir> --json --no-open` 生成稳定 `index.html`，首页为根部 `README.md` 的渲染结果，页面可跳转，`.md` / `.dbml` 链接被改写。
- [x] `md2x preview <file> --no-open` 输出路径可直接给浏览器。
- [x] `skills/md2x/SKILL.md` 含 frontmatter、命令决策表、JSON 契约、排错。
- [x] Rust/Tauri 代码已移除；归档 tag `archive/rust-v1.6.0` 指向 1.6.0 的 main。
