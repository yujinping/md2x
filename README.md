# md2x

把 Markdown 和 DBML 渲染成**自包含单文件 HTML** 的本地 CLI。

浏览器就是渲染器：不需要起端口、不需要 Web UI。输出可以直接发给别人、离线打开，或放进 git；要 PDF 时 `md2x pdf` 让本机 Chromium 按同一份 HTML 打印，版式、彩色 emoji、目录跳转都不变。

> 这是 Go 重写版。Rust/Tauri 1.6.0 的实现已归档在 tag `archive/rust-v1.6.0`，不再参与构建。

## 特性

- **Markdown**：GFM、表格、任务列表、脚注、标题自动 id、中文强调修正、代码高亮（`docs` 模板）、本地图片内联。
- **DBML**：解析 Table / Column / Ref / Enum / TableGroup / Note / indexes，生成交互式关系图 + 数据字典。
- **Mermaid / D2 图表**：默认在构建期把图烘成静态 SVG（本机 Chrome）；flowchart/graph 若检测到 `d2` CLI 会先转成 D2 渲染，并**按 subgraph 给每个大模块配一种色系**（节点、边框、跨模块连线一起上色，浅/深两套），架构图的边界与数据流向一眼可读。失败才回退到 Mermaid 运行时，导出文件仍可独立打开。
- **PDF**：`md2x pdf` 调用本机 Chromium（Chrome / Edge / Brave / Chromium）无头打印，保留彩色 emoji、页内目录可跳转、按 h1–h6 生成的 PDF 书签与无障碍标签；不依赖 Node、puppeteer、wkhtmltopdf。
- **模板**：`sample`（阅读）、`docs`（侧边栏文档）、`catalog`（目录抽屉：目录文件 / 章节目录）、`paper`（打印），支持 `--var` 覆盖 CSS 变量。
- **预览**：单个文件或整个文件夹渲染到稳定缓存路径，生成静态 `index.html`，不启动 HTTP 服务；文件夹根部的 `README.md` 直接作为首页。
- **聚合**：整个文件夹合并成一个自包含 HTML，目录、章节锚点、跨文档链接、图片与 Mermaid 全在文件里；发给别人只需一个 HTML。
- **SEO 元信息**：导出页的 `<head>` 自带 `generator`（md2x 版本）、按正文首段生成的 `description`、`keywords`、OG 标题与描述，以及指向仓库的 `rel="help"` 链接；页面发布出去也能被搜到、能回指项目。模板自带的同名标签不会被覆盖。
- **AI 友好**：`--json` 单行输出、稳定退出码、[`skills/mdx`](skills/mdx/SKILL.md) 技能（调用名 `/mdx`）。

## 系统要求

- Go 1.25.1 或更高版本（构建时）

图表烘焙使用可选的外部工具，缺失时自动回退，不影响导出：

- **Google Chrome / Chromium**：把 Mermaid 图在构建期渲染成静态 SVG（`MD2X_CHROME` 可指定路径）。
- **d2**（`brew install d2`）：把 Mermaid `flowchart`/`graph` 自动转成 D2 再渲染，并按 subgraph 模块分色（`MD2X_D2` 可指定路径）。
- 渲染不需要 CGO、Rust、Node；**导出 PDF 需要本机装一个 Chromium 系浏览器**（Safari / Firefox 无法无人值守打印，检测不到会直接报错，不做降级）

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

# 整个文件夹合并成单个自包含 HTML（默认 <dir>.html）
md2x render docs/ -o docs.html

# 图表策略：auto（默认）/ d2 / svg / mermaid
md2x render docs/ -o docs.html --diagram svg

# DBML -> 关系图 + 数据字典
md2x render schema.dbml -o schema.html --theme light

# PDF：本地 Chromium 无头打印，带书签 / 标签 / 页内目录跳转
md2x pdf docs/implementation.md -o implementation.pdf
md2x pdf docs/ -o docs.pdf --paper A4 --json
md2x pdf README.md --paper A5 --landscape
md2x pdf --check          # 只报告会用哪个浏览器

# stdin
cat README.md | md2x render - -o readme.html

# 预览单个文件/整个文件夹（默认打开系统浏览器；文件夹合并成一个 HTML）
md2x preview docs/
md2x preview docs/ --json --no-open
md2x preview docs/ --no-bundle   # 逐页预览，保留文件索引
md2x preview docs/ --exclude drafts/ --exclude CHANGELOG.md   # 排除文件/子目录

# 安装 AI skill（写入当前版本；已安装的副本更新时不会被降级覆盖）
md2x skill install
md2x skill install --force   # 明确用当前二进制覆盖更新的本地副本

# 查看当前读取的配置文件、每个键的取值与来源（文件 / 内置默认）
md2x config
md2x config --json

# 宿主 iframe 预览：无外壳页面，HTML 走 stdout，元数据走 stderr
md2x render doc.md -o - --embed --theme dark --meta=stderr --no-config --root .
md2x capabilities --json   # 能力探测：features / templates / limits / bridge_version
```

`render` 默认输出到输入文件同目录、扩展名换成 `.html`；输入是文件夹时改为聚合导出，默认输出 `<文件夹名>.html`（如 `docs/` → `docs.html`）；`-o -` 把 HTML 写到 stdout。聚合默认使用 `catalog` 模板，侧栏「目录文件」是页内锚点，右侧连续展示全部文档。文件夹渲染可用 `--exclude`（可重复）跳过文件或子目录：`drafts/` 排除整棵子树，`CHANGELOG.md` 或 `*.dbml` 按名字匹配任意层级。

聚合页的浏览器标签页标题跟随当前文档：`<当前文档标题> · <--title 值>`（没给 `--title` 时后缀是目录名），滚动或点侧栏切篇即变；打印/导出 PDF 时保留整份合集的标题，因为那时对象是整份文件而不是某一篇。`--no-bundle` 逐页模式每页本来就只有一篇，标签页标题即该篇标题，无需后缀。

### 嵌入式预览（宿主 iframe）

给编辑器/桌面宿主在右栏 iframe 里预览 Markdown 用。输出仍是完整 HTML，但没有 md2x 外壳（顶栏、品牌、目录侧栏、主题按钮、SEO 元信息），主题在渲染时固定，页面通过 `postMessage` 和父页面同步高度、主题与本地链接：

```bash
md2x render /abs/doc.md -o - --embed --theme dark --meta=stderr --no-config --root /abs/workspace
```

- `--embed`：无外壳页面；`--theme auto` 解析为 `light`；默认 `--link-mode=message`、输出上限 16 MiB；显式 `--template` 仍优先（bridge 会补注入）；
- `--meta=stderr`：stdout 只写 HTML，stderr 一行 JSON（`bytes`、`sha256`、`warnings`、`has_mermaid`、`diagram`、`embed`、`link_mode`、`elapsed_ms`）；与 `--json` 互斥；
- `--no-config`：完全不读 `$MD2X_CONFIG` 与各平台的 `config.toml`；
- `--root` / `--strict-root`：本地图片与本地链接只允许在目录内解析（含 `../`、绝对路径、symlink 逃逸）；默认只 warning 且不读取，strict 返回 `root_escape`；
- `--max-output`：字节数，或 `KiB/MiB/GiB`（1024 进制）、`KB/MB/GB`（1000 进制）；超限返回 `output_too_large`，不写部分 HTML；
- `--no-network`：md2x 不主动抓取外部资源，外链 URL 原样保留，交给宿主 CSP；
- `--link-mode=message`：本地 `.md` / `.markdown` / `.dbml` 链接保留可读 `href` 并加 `data-md2x-href`，bridge 拦截点击后发送 `md2x:link`；外链补 `target="_blank" rel="noopener noreferrer"`；纯锚点 `#x` 不拦截。

bridge 协议（父页面用 `event.source === iframe.contentWindow` 校验；sandbox 后 `event.origin` 为 `"null"`，不要做 origin 白名单）：

| 方向 | 消息 |
| --- | --- |
| iframe → parent | `md2x:ready {version, theme, embed, bridge_version}`、`md2x:height {height}`、`md2x:link {href, kind, anchor, external}` |
| parent → iframe | `md2x:theme {theme: "light" \| "dark", vars?}`；`vars` 是 `{"--code-bg": "#393942"}` 形式的宿主调色板，只在 dark 下应用，切回 light 自动清除（名字须匹配 `--[a-z][a-z0-9-]*`，值含 `;{}<>` 会被忽略） |

`md2x capabilities --json` 返回 `features`（含 `embed`、`meta_stderr`、`root` 等布尔值）、`templates`、`diagram_modes`、`bridge_version` 与 `limits`；命令本身不读配置、不渲染。

`--embed` 目前只支持 Markdown，DBML 会返回 `code:"unsupported"`。嵌入页不读写 `localStorage`，但**默认保留 Markdown 原始 HTML**（`WithUnsafe`），宿主必须使用 `sandbox="allow-scripts"`（不加 `allow-same-origin`）并配严格 CSP。

### 默认模板与主题

不传 `--template` / `--theme` 时，md2x 会读取用户配置：

```toml
# ~/.config/md2x/config.toml
template = "catalog"
theme = "light"
diagram = "auto"   # auto / d2 / svg / mermaid
bundle = true      # 文件夹预览默认合并成一个 HTML；false 恢复逐页
```

查找顺序：`$MD2X_CONFIG` → `$XDG_CONFIG_HOME/md2x/config.toml` → `~/.config/md2x/config.toml` → `os.UserConfigDir()/md2x/config.toml`（macOS 为 `~/Library/Application Support`）。只读取 `template`、`theme`、`diagram`、`bundle` 四个键；命令行参数始终优先。

完整键表、TOML 子集的边界、项目级配置和排错见 [docs/configuration.md](docs/configuration.md)；可直接复制的样例是 [config.example.toml](config.example.toml)。不确定当前读的是哪份文件、某个键到底来自文件还是默认值时，跑 `md2x config`（人读）或 `md2x config --json`（机器读）。

`theme` 只决定**首屏**：四个模板的顶部（`catalog` 是抽屉品牌行，其余是正文顶部的品牌行）都有一枚主题按钮，默认亮，点一下在亮 / 暗之间交替，选择记在 `localStorage["md2x.theme"]`，下次打开沿用。`auto` 不再跟随系统 `prefers-color-scheme`，避免同一份文档在不同机器上两副面孔；打印时工具区自动隐藏。

### 图表：Mermaid → 静态 SVG / D2

md2x **不链接 D2 库、不内置 D2 二进制，也不依赖浏览器运行时**。图表在构建期烘焙成 SVG，产物仍是单个自包含 HTML。

默认 `--diagram auto`：

- `flowchart` / `graph`：在 PATH 中检测到 `d2` CLI 时，自动把 Mermaid 转成 D2（节点、常见形状、subgraph、方向、带标签/虚线/加粗边），再调用 `d2` 渲染成内嵌 SVG；
- 其余 Mermaid（sequence、state、class、ER、Gantt 等）：用本机 Chrome 在构建期渲染成 SVG，去掉约 3.5MB 运行时；
- 工具缺失、转换不支持或渲染失败时，按图回退到原来的 Mermaid 运行时，不中断导出；
- 每张图同时烘焙浅色/深色两套 SVG，HTML 按 `data-theme` 切换；结果缓存在 `~/Library/Caches/md2x/diagrams`，重复导出接近零成本。

### 安装 D2（可选）

D2 以**外部 CLI**方式集成，需要单独安装（实测 `v0.10.1`）：

```bash
# macOS（Homebrew 可能走源码编译，较慢）
brew install d2

# 或下载预编译包：https://github.com/d2lang/d2/releases
# macOS arm64: d2-v0.10.1-macos-arm64.tar.gz
# macOS amd64: d2-v0.10.1-macos-amd64.tar.gz
# Linux / Windows 同理；解压后把 bin/d2 放进 PATH
d2 --version
```

d2 不在 PATH 时可用 `MD2X_D2=/path/to/d2` 指定；Chrome 可用 `MD2X_CHROME` 指定。

没有 D2 时 flowchart 仍会被 Chrome 烘焙成 Mermaid SVG，只是不会使用 D2 的分层布局。

### D2 支持范围与限制

- 只转换 Mermaid `flowchart` / `graph`；sequence、state、class、ER、Gantt 等保持 Mermaid 烘焙/运行时；
- 支持节点形状、subgraph、方向、带标签边、虚线/加粗边；`&` 多目标边、复杂样式/交互语法会放弃转换并回退；
- D2 使用中性灰浅色主题（`--theme=1`）和深色主题（`--theme=200`），不跟随 `catalog` 的 `--var accent`；
- 图表默认缩放到正文宽度，不再出现横向滚动条；每张图下方有 `−` / 百分比 / `+` 控件，可在 50%–400% 之间放大查看细节（放大后可拖拽平移，点击百分比恢复自适应宽度）；
- 转换失败只影响单张图，其他图继续导出。

`--diagram mermaid` 保留运行时渲染；`--diagram svg` 跳过 D2、全部烘成 SVG；`--diagram d2` 优先 D2，并在 d2 缺失/失败时给出 warning。

### JSON 契约

所有命令都支持 `--json`，输出一行 JSON；错误也输出 JSON 并以非 0 退出。

```json
{"ok":true,"command":"render","input":"/abs/a.md","output":"/abs/a.html","kind":"markdown","title":"A","bytes":12345,"headings":6,"has_mermaid":false,"warnings":[]}
```

文件夹聚合用 `kind:"bundle"`，并给出 `docs` 篇数：

```json
{"ok":true,"command":"render","input":"/abs/docs","output":"/abs/docs.html","kind":"bundle","title":"docs","bytes":1234567,"docs":10,"headings":366,"has_mermaid":true,"warnings":[]}
```

文件夹预览默认合并成一个 HTML（`kind:"bundle"`，带 `docs`/`bytes`）：

```json
{"ok":true,"command":"preview","kind":"bundle","input":"/abs/docs","root":"/abs/cache/docs-1a2b3c4d5e","output":"/abs/cache/docs-1a2b3c4d5e/index.html","opened":false,"docs":10,"bytes":1234567,"pages":[],"warnings":[]}
```

`--no-bundle`（或配置 `bundle = false`）恢复逐页预览，输出 `kind:"folder"` 和 `pages`：

```json
{"ok":true,"command":"preview","kind":"folder","input":"/abs/docs","root":"/abs/cache/docs-1a2b3c4d5e","output":"/abs/cache/docs-1a2b3c4d5e/index.html","opened":false,"pages":[{"input":"/abs/docs/a.md","output":"/abs/cache/docs-1a2b3c4d5e/a.md.html","rel":"a.md","title":"A","kind":"markdown","bytes":12345}],"warnings":[]}
```

退出码：`0` 成功，`1` 渲染/IO 失败，`2` 用法错误。

失败时 JSON 会多一个稳定的 `code`（`usage` / `input` / `render` / `config` / `root_escape` / `output_too_large` / `dependency_missing` / `unsupported`），需要定位时还有可选的 `details`；旧脚本只看 `ok` / `error` / 退出码不受影响。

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
| `catalog` | 左侧 25% 抽屉：目录文件 / 章节目录互斥切换，可收起；品牌行带主题切换（亮 / 暗，默认亮），正文按可用宽度 98% 自适应 |
| `paper` | 论文/打印版式 |

模板变量用 `--var key=value` 覆盖，例如：

```bash
md2x render README.md --template docs --var accent=#2f6feb
md2x render doc.md --embed --theme dark \
  --var dark.fg=#ededef --var dark.border=#4d4d58 --var dark.code_bg=#393942
```

`--var` 也接受主题作用域：`dark.key=value`（或 `key@dark`）只写进 `html[data-theme="dark"]`，`light.key=value` 只写进 `:root`；不带作用域时保持旧行为（两个块都写）。未知变量名与含 `;{}<>` 的值会被拒绝并出现在 `warnings` 里。`embed` 模板声明了 `fg` / `fg_dim` / `border` / `code_bg` / `accent` / `doc_font_size`，默认值就是内置亮暗两套调色板。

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
cmd/md2x/                 CLI：render / preview / pdf / config / templates / skill / version
internal/render/          Markdown、模板、TOC、格式分发
internal/dbml/            DBML 解析、布局、连线路由、页面渲染
internal/pdf/             Chromium 探测、CDP 打印、书签修复
internal/preview/         缓存目录、文件夹索引、打开浏览器
skills/mdx/                Agent Skill
templates/                内置模板与运行时资源
config.example.toml       用户配置样例（复制为 config.toml）
docs/configuration.md     配置键、优先级、项目级配置与排错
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

- PNG / DOCX 转换：PDF 走 `md2x pdf`，其余格式仍不在范围内。
- Web UI、`serve`/SSE/token、MCP server：本版用 CLI + skill 覆盖调用面。
- Rust/Tauri 代码：已从 main 移除，归档 tag 为 `archive/rust-v1.6.0`。

## License

见 [LICENSE](LICENSE)。
