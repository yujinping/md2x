# md2x：Go 实现说明

> 状态：第一版可运行（2026-11-30，已合并到 `main`）
> 范围：Markdown + DBML + Mermaid，HTML 为主产物；PDF 由 `md2x pdf` 调用本机 Chromium 打印，不做 Word，不做 Web UI/MCP。
> Rust/Tauri 1.6.0 已归档在 tag `archive/rust-v1.6.0`；本文只记录 Go 版的**实际落地结果**与验收方式。

## 1. 这一版做了什么

三件事：

1. **HTML-only core**：Markdown、DBML 都能渲染成自包含单文件 HTML；CSS、图片、按需的 Mermaid 运行时都内联，`docs`/`catalog` 模板还内联 highlight.js。
2. **`preview`**：一条命令把单个文件或整个文件夹渲染到固定缓存目录，并打开系统浏览器；文件夹默认合并成一个 HTML（`--no-bundle` 或配置 `bundle = false` 恢复逐页），支持 `--json` 与 `--no-open`，不启动 HTTP 服务。
3. **mdx skill**（调用名 `/mdx`）：`skills/mdx/SKILL.md`，让 AI 客户端把「预览这个文件/文件夹」翻译成 `md2x` CLI 调用；可用 `md2x skill install` 安装（写入 `~/.agents/skills/mdx/SKILL.md`）。

不包含：Tauri GUI、`serve`/SSE/token、MCP server、Word 转换、编辑器式 Web UI。PDF 由 v1.8.0 的 `md2x pdf` 覆盖（见 §3）。Rust/Tauri 代码已从 `main` 删除，归档在 tag `archive/rust-v1.6.0`。

## 2. 代码结构

```
assets.go                       //go:embed 模板、静态资源、skill
cmd/md2x/main.go                CLI：render / preview / pdf / config / templates / skill / version
internal/render/
  file.go                      按扩展名分发 Markdown / DBML
  markdown.go                  goldmark + GFM + CJK 强调 + 图片内联 + Mermaid
  aggregate.go                 文件夹 → 单文件 HTML 聚合、跨文档锚点与链接改写
  diagram.go                   图表烘焙：D2/Chrome、双主题、缓存与回退
  d2_labels.go                 D2 SVG 后处理：连线标签避让拐角、模块标题下移与底衬
  mermaid_d2.go                Mermaid flowchart/graph 子集 → D2
  template.go                  内置/外部模板加载、变量、占位符填充
  nav.go                       目录文件列表 HTML（DOC_TREE 注入）
  toc.go                       标题 id 与扁平目录
  types.go                     Options / Result
internal/config/
  config.go                    ~/.config/md2x/config.toml（template / theme / diagram / bundle 默认值）
internal/dbml/
  markdown.go                  DBML → 数据字典式 Markdown（聚合用）
  model.go                     Schema / Table / Column / Ref / Enum / Group
  parser.go                    DBML 解析器
  layout.go                    分层布局、正交连线路由
  render.go                    关系图 + 数据字典页面
  assets.go                    页面内联 CSS/JS
internal/preview/preview.go    缓存目录、文件夹递归、静态 index、打开浏览器
skills/mdx/SKILL.md           Agent Skill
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

宿主嵌入相关参数（全部 opt-in，不传时输出与旧版一致）：

| 参数 | 说明 |
| --- | --- |
| `--embed` | 无外壳完整页面：无顶栏/品牌/目录/主题按钮/SEO 元信息，主题固定，注入 bridge；默认 `--link-mode=message` 与 16 MiB 上限；`--var dark.*` 可换宿主调色板 |
| `--meta stderr` | stdout 只写 HTML，stderr 写一行元数据 JSON；与 `--json` 互斥 |
| `--no-config` | 跳过 `config.Load()`，不吃 `$MD2X_CONFIG` / XDG / UserConfigDir |
| `--root` / `--strict-root` | 本地图片与链接的解析边界；越界默认 warning 且不读取，strict 返回 `root_escape` |
| `--max-output` | 输出上限，接受字节数与 `KiB/MiB/GiB`、`KB/MB/GB`；超限返回 `output_too_large` |
| `--no-network` | 不主动请求外部资源，外链原样保留 |
| `--link-mode html\|message` | message 时本地 `.md/.markdown/.dbml` 链接带 `data-md2x-href` 交给 bridge |
| `--fragment` | 预留，v1 返回 `unsupported` |

```bash
md2x render /abs/doc.md -o - --embed --theme dark --meta=stderr --no-config --root /abs/workspace
```

`--meta=stderr` 的元数据：`ok`、`command`、`version`、`kind`、`title`、`bytes`、`sha256`、`warnings`、`has_mermaid`、`headings`、`tables`、`diagram{mode,baked,fallback}`、`embed`、`link_mode`、`elapsed_ms`。失败时 stdout 为空，stderr 一行错误 JSON（含 `code`），退出码 `2`（用法）或 `1`（其余）。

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
- 文件夹默认单文件：复用下面的聚合链路，只写一个 `<cache>/<name>-<hash>/index.html`（`kind:"bundle"`，带 `docs`/`bytes`）；`--no-bundle` 或配置 `bundle = false` 才回到逐页输出。
- 逐页输出：`<cache>/<name>-<hash>/<file>.md.html` 加 `index.html` 索引，递归渲染 `.md`、`.markdown`、`.dbml`，跳过 `.git`、`node_modules`、`dist`、`build`、`target`、`.gocache` 等目录。
- 首页：文件夹根部有 `README.md`（大小写不敏感）时，它的渲染结果同时写成 `index.html`，`README.md.html` 仍然保留；没有 README 时 `index.html` 是文件索引页。
- 缓存路径对同一个输入是固定的，刷新浏览器标签页即可看到最新结果；每次运行会重建该目录，避免已删除文件残留。
- 缓存优先用 `os.UserCacheDir()`（macOS 为 `~/Library/Caches/md2x/preview`），不可写时回退 `os.TempDir()`；可用 `MD2X_CACHE_DIR` 指定。
- `--exclude` 对聚合和逐页两种模式都生效（共享 `render.Excluded`）。
- 文件夹内页面命名为 `a.md.html`、`schema.dbml.html`，相对 `.md` / `.markdown` / `.dbml` 链接会被改写成对应的 `.html`。
- 默认打开系统浏览器：macOS `open`、Linux `xdg-open`、Windows `rundll32 url.dll,FileProtocolHandler`。`--no-open` 只渲染并打印路径。

```json
{"ok":true,"command":"preview","kind":"bundle","input":"/abs/docs","root":"/abs/cache/docs-hash","output":"/abs/cache/docs-hash/index.html","opened":false,"docs":10,"bytes":1234567,"pages":[],"warnings":[]}
```

`--no-bundle` 时 `kind` 为 `folder`，并返回逐页的 `pages`。

### 文件夹聚合（render <dir>）

`md2x render <dir> -o <out.html>` 把目录树里的 `.md`、`.markdown`、`.dbml` 合并成单个自包含 HTML：

- 采集顺序：根部 `README.md` 置顶，其后同层文件按名称排序，再深度优先进入子目录；跳过 `.git`、`node_modules`、`build` 等目录。
- 每篇文档包成 `<section class="doc-section" id="doc-N">`，标题、路径做成 section banner；正文标题 id 加 `doc-N-` 前缀避免同名冲突。
- 文档间链接（`a.md#anchor`、`../README.md`、纯 `#anchor`）改写为页内锚点：`#doc-N` 或 `#doc-N-<heading-id>`；外链、绝对路径保持原样。
- DBML 先转成数据字典式 Markdown（表/字段/枚举/关系表格），再走同一条 Markdown 渲染链路，因此和普通文档共享排版、目录与锚点。
- 图片内联、Mermaid 运行时只注入一次；`--full-width`、`--theme`、`--var` 与单文件一致。
- 默认模板为 `catalog`；未设置模板时聚合也会选它，保证有「目录文件 / 章节目录」侧栏。
- 标签页标题跟随当前文档：`catalog` 的脚本把 `document.title` 改成 `<当前 section 的 doc-banner-title> · <模板标题>`（模板标题即 `--title`，缺省为目录名）；滚动、点侧栏、`hashchange` 都会触发，`showDoc` 统一入口。同一篇里标题不变时只写一次。命中 `matchMedia('print').matches`（`md2x pdf` 在导航前就 `Emulation.setEmulatedMedia` 成 print）时整段跳过，保证导出 PDF 的 `/Title` 仍是合集名。逐页模式下没有 `.doc-section`，脚本自动不生效，每页标题天然就是该篇标题。
- `--exclude` 在采集阶段过滤：先 `NormalizeExcludes` 去空白、`./`、尾部 `/` 与重复项；命中相对路径、目录前缀（`drafts` 连同子树）或通配符（`sub/*.md`）即跳过；不含斜杠的模式按任意层级的文件名/目录名匹配（`CHANGELOG.md`、`*.dbml`）。实现见 `internal/render/exclude.go`。
- JSON 用 `kind:"bundle"`，附带 `docs` 篇数。

`preview <dir>` 默认复用这条聚合链路，只在缓存目录写一个 `index.html`；`--no-bundle` 或配置 `bundle = false` 时回到逐页渲染 + 文件索引（`kind:"folder"`）。

### pdf

```bash
md2x pdf README.md                          # -> README.pdf
md2x pdf docs/ -o docs.pdf                  # 文件夹聚合后打印一本书
md2x pdf README.md --paper A5 --landscape --json
md2x pdf README.md --no-outline --no-tagged
md2x pdf --check                            # 只报告检测到的浏览器
```

复用 `render` 的全部渲染参数（`--template` / `--theme` / `--diagram` / `--title` / `--full-width` / `--var` / `--exclude` / `--type`），再把同一份 HTML 交给本机 Chromium 无头打印：

```json
{"ok":true,"command":"pdf","input":"/abs/a.md","output":"/abs/a.pdf","kind":"markdown","title":"A","bytes":1029660,"pages":9,"browser":"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome","paper":"210mm 297mm","outline":true,"tagged":true,"headings":16,"has_mermaid":false,"seconds":2.16,"warnings":[]}
```

- 浏览器按 `--chrome` → `MD2X_CHROME` → 平台常见安装路径 → `PATH` 顺序探测，只认 Chromium 系（Chrome / Edge / Brave / Chromium）；Safari、Firefox 没有可自动化的打印入口，检测不到直接返回 `1` 并给出安装提示，**没有降级路径**。
- `--paper` 支持 `A3` / `A4` / `A5` / `B5` / `Letter` / `Legal` / `Tabloid` / `210x297`（毫米），默认 `A4`；`--landscape` 交换长宽。
- `--no-outline` 关闭书签，`--no-tagged` 关闭无障碍标签；`--timeout` 默认 90 秒。
- `-o -` 把 PDF 写到 stdout（不能配 `--json`）。

### 默认值（config.toml）

`render` / `preview` 在未显式传 `--template` / `--theme` / `--diagram` 时读取：

1. `$MD2X_CONFIG`
2. `$XDG_CONFIG_HOME/md2x/config.toml`
3. `~/.config/md2x/config.toml`
4. `os.UserConfigDir()/md2x/config.toml`（macOS 为 `~/Library/Application Support`）

```toml
template = "catalog"
theme = "light"
diagram = "auto"
bundle = true
```

只解析顶层 `key = "value"`（支持注释、单双引号、裸值），只认 `template` / `theme` / `diagram` / `bundle`，未知键忽略。命令行参数优先于配置；配置里的非法 theme/diagram 会在启动时报错。`bundle` 只影响 `preview` 的目录输入，`render` 目录始终聚合。完整说明见 `docs/configuration.md`，样例见 `config.example.toml`。实现见 `internal/config/config.go`。

### config

```bash
md2x config            # 人读：文件、四个键的取值与来源、搜索顺序
md2x config --json     # 一行 JSON
```

```json
{"ok":true,"command":"config","file":"/Users/you/.config/md2x/config.toml","found":true,"values":{"template":"catalog","theme":"dark","diagram":"auto","bundle":true},"sources":{"template":"file","theme":"file","diagram":"default","bundle":"default"},"candidates":[{"path":"/Users/you/.config/md2x/config.toml","exists":true,"used":true}]}
```

`file` 为空表示没有配置文件；`sources` 区分 `file` 与 `default`；`candidates` 是完整搜索顺序，`used` 标出实际读取的那份。配置未设置的 `template` 在 `values` 里是空串（由命令决定：单文件 `sample`、文件夹 `catalog`）。`bundle` 默认 `true`——`Load` 在没有配置文件时也返回默认值，否则文件夹预览会意外退回逐页。

### capabilities

```bash
md2x capabilities --json
```

```json
{"ok":true,"command":"capabilities","version":"1.8.11","go":"go1.25.1","platform":"darwin/arm64",
 "bridge_version":1,
 "features":{"render":true,"preview":true,"pdf":true,"dbml":true,"embed":true,"meta_stderr":true,
             "no_config":true,"root":true,"strict_root":true,"max_output":true,"no_network":true,
             "link_mode_message":true,"fragment":false,"sanitize":false,"serve":false},
 "templates":["sample","docs","catalog","paper","embed"],
 "diagram_modes":["auto","d2","svg","mermaid"],
 "limits":{"max_image_bytes":26214400,"max_output_bytes":16777216}}
```

宿主要按 `features` 判断能力，不要比较版本号。命令不读用户配置、不触发渲染。`bridge_version` 只在不兼容地修改 postMessage 协议时才递增。

### templates / version / skill

```bash
md2x templates --json
md2x version --json
md2x skill show
md2x skill install            # 默认 ~/.agents/skills/mdx/SKILL.md
md2x skill install --dir DIR
md2x skill install --force    # 覆盖版本更新的本地副本
```

`skill install` 会把当前二进制版本写进 frontmatter 的 `metadata.version`。安装前读已安装副本的版本：比当前二进制新时输出 `skipped: true` 并保留原文件（人类可读模式在 stderr 提示），只有 `--force` 才覆盖——避免拿旧版 md2x 装回旧 skill。

退出码：`0` 成功，`1` 渲染/IO 失败，`2` 用法错误。`--json` 模式下错误也输出一行 JSON：`{"ok":false,"command":"...","error":"..."}`；可分类的失败额外带 `code`（`usage` / `input` / `render` / `config` / `root_escape` / `output_too_large` / `dependency_missing` / `unsupported`）与可选 `details`。

参数可以放在位置参数前后：`md2x render a.md -o a.html --json` 与 `md2x render -o a.html --json a.md` 等价。

## 4. 实现要点

### Markdown

- goldmark 1.8.7：GFM、脚注、标题自动 id；`goldmark-cjk-friendly` 修正中文强调的断行/标点。
- 启用 `WithUnsafe`，允许 Markdown 中的原始 HTML；输出是本地可信文件，和 Rust 版行为一致。
- YAML front matter 的 `title` 参与标题解析。
- 标题优先级：`--title` > front matter > 开头 H1 > 文件名。内置模板有 `{{TITLE}}` 时，会删掉与标题重复的开头 H1，避免页面出现两个标题，TOC 也不再包含它。
- 本地图片按扩展名读取并转成 `data:<mime>;base64`，单张上限 25MB；缺失图片产生 warning。这样 HTML 可以单独发给别人。
- 只有检测到 ` ```mermaid ` 代码块时才内联 gzip 解压后的 Mermaid 运行时；普通文档不会平白多 3.5MB。Mermaid 在浏览器里渲染，不依赖 Chrome/CDP。
- 代码高亮由模板决定：`docs`、`catalog` 模板自带 highlight.js + atom-one-dark；`sample`/`paper` 不注入高亮脚本，代码块保持等宽排版。
- 模板里的 `{{TOC}}`、`{{TITLE}}`、`{{VERSION}}` 等占位符会被替换；`{{VERSION}}` 取构建时的 `md2x.Version`，供模板显示「渲染此页的 CLI 版本」。模板注释中提及占位符的整段注释会被删除，避免把目录注入 CSS 注释。
- 页面的 `<head>` 元信息由 `meta.go` 统一注入，不占模板占位符：`generator`（`md2x v<版本>`）、`description`（取正文前 4KB 的首段纯文本，剥掉脚本/样式/行内标签、合并空白、120 字截断）、`keywords`、指向仓库的 `<link rel="help">`（不用 `rel="author"`，避免把产物错记成 md2x 写的），以及 `og:type`/`og:site_name`/`og:title`/`og:description`。末尾再加一段 `application/ld+json` 的 `@graph`（`TechArticle` 表示这一页，`SoftwareApplication` 节点带 name/softwareVersion/url/codeRepository 指向仓库，由 `producer` 互指；整页不标成软件，避免语义错位）。注入点在 `</head>` 之前，模板已有的同名标签不覆盖，没有 `</head>` 的模板原样返回；Markdown、文件夹聚合、DBML 结构页（描述改用表/字段/关系计数）和 `preview --no-bundle` 的目录页都走这一处。
- 全宽模式通过 `--full-width` 注入覆盖 CSS，隐藏 `docs`/`catalog` 模板的侧边栏并放开阅读宽度。
- 四个内置模板各自内联一套「品牌行 + 主题按钮」：`catalog` 在抽屉品牌行，`sample`/`paper`/`docs` 在正文顶部（`docs` 在侧栏品牌行）。首屏主题优先取读者上一次的选择（`localStorage["md2x.theme"]`），其次才是 `--theme`/config 写的档位，最后落亮色；`auto` 不再读 `prefers-color-scheme`。按钮图标显示目标状态，`aria-pressed` 同步；打印时工具区隐藏。
- `catalog` 的主体工具区在主题按钮右侧还有一枚设置齿轮：点开是下拉菜单（`role="menu"`），目前一项带信息图标的「关于 md2x」；菜单项打开原生 `<dialog>` 的关于对话框（`showModal`，Esc / 点遮罩 / 唯一的「确定」按钮都能关）。对话框内容自上而下全部居中：目录册图章（三张卡叠成一叠，最前一张带标题条与两道横线，48px、无外框）、渲染该页的 CLI 版本（`{{VERSION}}`，取构建时 `md2x.Version`，作图章下方的一行款识）、一句话文案（两行内讲完：整个文件夹合并成一份自包含 HTML，`/mdx` 技能可被 AI 智能体调用）、带 GitHub 图标的仓库链接（等宽字体、无外框，悬停转强调色）、「确定」按钮。对话框不设可见标题，无障碍名称走 `aria-label="关于 md2x"`。菜单支持 ↓/↑ 键盘导航、点外部与 Esc 收起，抽屉收起时一并收起，打印时隐藏；所有图标均为内联 SVG，描边风格与主题切换、设置按钮一致。
- `catalog` 模板的 `{{DOC_TREE}}` 由 preview 在全部页面渲染完后注入：按目录分组、当前页标 `aria-current`，路径相对于当前输出页计算，folder 首页打开的 `index.html` 与 `README.md.html` 同目录。`{{DOC_PATH}}` 是正文顶部的相对路径；单文件 render 时文件列表为空，模板自动切到章节目录。

### 图表（Mermaid / D2）

- `--diagram auto`（默认）：Mermaid `flowchart`/`graph` 先尝试转 D2；其余 Mermaid 在构建期用 headless Chrome 渲染成浅色/深色两套 SVG，并内嵌到 HTML。无需运行时 Mermaid。
- 转 D2 只覆盖 flowchart/graph 子集（节点、常见形状、subgraph、带标签/虚线/加粗边、方向）；遇到 `&`、非 flowchart 类型等直接返回不支持，回退 Mermaid。subgraph 标签与节点标签走同一套 `normalizeD2Label`，因此 `subgraph edge["边缘计量面<br/>与风控"]` 会变成两行标题（v1.8.9 修掉，之前 `<br/>` 被当字面量画出来）。
- 嵌套 subgraph 的节点 key 按整条容器链限定（`c_cloud.c_vpc.n_A`）；只拼一层会让 D2 把内层节点重新创建一遍，v1.8.2 修掉。
- **按模块分色**：每个顶层 `subgraph` 按出现顺序拿一个调色板槽位（蓝/绿/琥珀/紫/青/玫瑰，共 6 组，超出循环）。组内节点用 `n_X.class: modN` 上色（fill / stroke / font-color / 圆角 8），容器用同色系更浅的填充 + 2px 虚线边框，嵌套 subgraph 只留虚线边框、填充透明——读起来是「同一模块的细分」而不是新模块。**跨模块连线**用出发模块的弱化色 + 2px 描边，模块内部连线保持中性，数据流向因此只在边界处显色；顶层未归组节点不着色。
- 浅色与深色各有一套调色板：D2 本来就要烘两次（`--theme=1` 与 `--theme=200`），因此 `mermaidToD2Theme(src, dark)` 生成两份源码，缓存键取两份源码的哈希（`v8`），避免深色页面出现浅色块。
- D2 渲染调用 `d2 --theme=1/200 --layout=elk --elk-padding="[top=64,left=50,bottom=50,right=50]"`（ELK 不支持时自动退回默认 dagre，丢掉这个 padding），Chrome 渲染加载内嵌 Mermaid + ELK bundle，主题变量对齐 `catalog` 的纸/墨/松绿配色。ELK 默认的容器上内边距是 50px，D2 把模块标题画在这段内边距里；加到 64px 后标题与首个节点之间多出约 14px，从上方进入模块、指向内部节点的箭头落点不再贴着标题。
- **模块标题离顶边 4px；穿标题的连线改画成 3–4 段虚线**：D2 把容器标题画在容器自己的组里、连线之前，从上方进入模块的箭头因此直接压在标题字形上。烘焙后的 SVG 再做一次后处理（`spaceD2ModuleTitles`，同样在 `internal/render/d2_labels.go`）：所有模块标题沿 y 下移 4px 拉开与顶边的距离；某条连线的采样点落进标题包围盒时，标题连同底色被重绘到 SVG 末尾——先画一张与容器填充同色的**不透明**底衬（在容器底色上完全隐形，实线画在它下面会被整段遮掉；嵌套的透明容器取最近一层有填充的祖先，兜底取画布底色），底衬按容器内缩 3px 夹紧；再用连线自己的颜色和线宽，把落在底衬里的那段路径重画成虚线（`d2RunsInBox` 按连续区间切段），一个周期取这段长度的 1/3.4、实线占 62%，所以至少 3 段、通常 4 段；最后把标题文字画在最上面。连线因此变成从标签背后穿过的 3–4 段虚线：既不像原来那样切断字形，也不像半透明底衬那样只留一道若有若无的淡痕。
- 标题没有 `textLength` 可读，宽度按每个字符的近似字宽估算（CJK 与全角标点 1em、大写 0.67em、小写 0.53em、`iljt` 一类窄字 0.28em），实体已解码；估算偏保守，底衬比文字略宽是预期行为，端到端只影响「连线在标题附近被压淡的那一段」长度。
- **连线标签避让拐角**：D2/ELK 把连线标签放在路径中点并挖掉标签下的连线；中点落在折角上时标签会压在拐角处。D2/ELK 没有标签百分比参数，所以烘焙出的 SVG 会做一次后处理（`internal/render/d2_labels.go`）：标签背景框命中折角时，沿所在路径滑动到最近的不压折角位置，同时移动 mask 里的挖孔矩形；直线上、没碰折角的标签不动。
- 工具缺失、单图失败、超时都按图回退到 `<div class="mermaid">` 运行时；`--diagram mermaid` 完全跳过烘焙，`svg` 跳过 D2，`d2` 对缺失 CLI 给出 warning。
- 烘焙结果按“工具 + 主题 + 源码”哈希缓存在 `~/Library/Caches/md2x/diagrams`（可用 `MD2X_CACHE_DIR` 改根目录），第二次导出同一批图接近零成本。
- Chrome 可用 `MD2X_CHROME` 指定；D2 可用 `MD2X_D2` 指定。CI/无 Chrome 环境自动回落，不阻断测试。
- **D2 以外部 CLI 集成，不链接 `d2lib`**：D2 库会引入 20+ 模块并把二进制推到 25–30MB，还会跟 D2 API 版本耦合；外部 CLI 让 md2x 保持小体积、可独立审计，未安装时自动回退。实测 D2 v0.10.1：v1.2 文档中 9 张 flowchart 走 D2，其余 15 张走 Chrome SVG，产物 0 运行时、1.7MB。
- D2 主题固定为中性灰（`--theme=1`）与深色（`--theme=200`），模块色由 md2x 写进 D2 源码、不读取模板 CSS 变量；D2 SVG 会去掉 XML 声明并写入 viewBox 对应的自然宽高。页面把 SVG 缩放到正文列宽（`diagramCSS` 注入的样式与脚本），图下 `−`/百分比/`+` 控件在 50%–400% 之间缩放，放大时容器才启用 `overflow:auto` 并支持拖拽平移，避免默认出现横向滚动条。

### 嵌入式预览（--embed）

- 内置模板 `templates/embed/`：只有 `<article class="markdown-body" data-md2x-body>`，`html/body` 零 margin、透明背景，`.markdown-body` 不设宽度上限；不引入 highlight.js，代码块与 `sample` 一致。
- `FillTemplate` 在 embed 下跳过 `InjectHeadMeta`（只保留模板自带的 generator meta），把 `{{MD2X_BRIDGE}}` 换成 bridge；用户模板没有该占位符时在 `</body>` 前补注入。
- `internal/render/embed.go`：`rootChecker`（`filepath.Abs` + `EvalSymlinks` 前缀比较）、`markMessageLinks`（只处理 `<a href>`，锚点/外链/mailto 分流）、`bridgeScript`（ready/height/link/theme，不用 fetch/XHR/WebSocket/localStorage）。
- 宿主调色板：`templates/embed/template.json` 声明 `fg / fg_dim / border / code_bg / accent / doc_font_size`；`--var dark.code_bg=#393942`（或 `code_bg@dark`）只写进 `html[data-theme="dark"]`，`light.*` 只写 `:root`，不带作用域仍写两块。未知变量和含 `;{}<>` 的值被拒绝并进 `warnings`（`validVarValue` 白名单，不再静默剥离字符）。不传 `--var` 时 embed HTML 的 CSS/调色板与 1.8.11 逐字节一致。
- bridge 的 `md2x:theme` 消息接受可选 `vars`：只接受 `--[a-z][a-z0-9-]*` 名字与不含 `;{}<>`、控制字符的值，用 `documentElement.style.setProperty` 即时应用；切到 light 时 `removeProperty` 清掉，不重渲染、不写 localStorage。老宿主只发 `theme` 仍工作，`bridge_version` 不变。
- `--theme auto` 在 embed 下解析为 `light`；主题只由 `data-theme` 与父页面消息决定。
- 嵌入不改变 `WithUnsafe`：原始 HTML 仍原样输出，宿主负责 sandbox 与 CSP。
- DBML 暂不支持 embed，返回 `unsupported`。

### DBML

- 解析：`Table`、`Project`、`Enum`、`TableGroup`、`Ref`、`Note`、`indexes`，列级 `pk / not null / unique / increment / default / note / ref / headercolor / comment / name / type / delete / update`，多列 `Ref`（`table.(a,b) > table.(c,d)`）。
- 布局：按 Ref 方向做 DFS 分层，`<` 方向反转，`<>` 不参与分层；每层最多 8 张表，超出拆子列；孤立表放最后一层。回边/同列边走顶部/右侧 lane，避免穿过节点。
- 连线：正交折线 + 圆角；`>` 多对一、`<` 一对多、`-` 一对一、`<>` 多对多；端点 marker 用 `m-one` / `m-many`。
- 页面：顶部统计、主题切换、关系图/数据字典 tabs、画布搜索/缩放/拖拽、字典搜索、索引与外向 Ref、枚举、解析 warnings。页面完全自包含，可离线打开。
- 当前是 v1 布局：没有力导向、没有手工拖拽节点、没有导出 SVG/PNG；表很多时依赖画布缩放与搜索。

### PDF

`internal/pdf` 不引任何第三方包，只用 `os/exec` + `encoding/json` 讲 DevTools 协议：

- **传输**：`--remote-debugging-pipe`（fd 3 读、fd 4 写，NUL 分隔 JSON），不占端口、不写 `/json/list`、进程退出管道即断，不会留下僵尸或锁住的 profile；
- **打印**：`Page.printToPDF` + `printBackground` + `generateDocumentOutline` + `generateTaggedPDF` + `preferCSSPageSize`；
- **纸张**：在 `</head>` 前追加一段 `#md2x-pdf-page` 的 `@page{size;margin}`，只影响打印，不改 HTML 产物；`preferCSSPageSize` 让这段 CSS 优先于协议里的 `paperWidth/Height`；
- **就绪**：轮询 `document.readyState`、`document.fonts.status`、所有 `<img>.complete`、以及「每个 `.mermaid` 都有 `<svg>` 或 `data-processed`」，避免把未渲染的图表印成空白；超时只 warning 不中断；
- **书签修复**：Chromium 在部分分页位置会把书签标题写两遍（`5. 构建与测试5. 构建与测试`）。`RepairOutlineTitles` 用文档里的 h1–h6 文本做白名单，把「正好是某个标题重复两次」的 `/Title` 改回一份；十六进制字符串用空白填充（PDF 忽略十六进制串里的空白），文件长度不变、xref 偏移不动；
- **平台**：macOS 探测 `/Applications/{Google Chrome,Microsoft Edge,Brave Browser,Chromium}.app`，Windows 探测 `ProgramFiles` / `LocalAppData` 下的 Chrome/Edge/Brave，Linux 走 `PATH`；root 或容器里自动加 `--no-sandbox`（Linux 另加 `--disable-dev-shm-usage`）。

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

- `internal/render`：Markdown 基线（标题、Mermaid、图片内联、TOC、无残留占位符）、链接改写、四套内置模板、文件夹聚合（顺序/跨文档锚点/DBML）、Mermaid→D2 转换与图表回退、缺 `{{BODY}}` 的模板报错。
- `internal/dbml`：基线 3 表/3 Ref 解析、渲染包含 SVG/字典/marker、空 schema。
- `internal/preview`：文件夹递归、`.git` 跳过、`.md`/`.dbml` 链接改写、README 作为 index、无 README 时的静态索引、单文件稳定缓存路径、无支持文件报错。
- `cmd/md2x`：位置参数前后混排、类型识别、默认输出、`render --json` 成功/失败契约、config 默认值与命令行覆盖。
- `internal/config`：TOML 子集解析（引号/注释/裸值/非法行）、`MD2X_CONFIG` 与 XDG 路径加载。

基线验证：

- Markdown/DBML 测试使用 `internal/render/testdata/` 与 `internal/dbml/testdata/` 中的固定样本，干净 checkout 可直接跑。
- 需要人工检查时，可执行 `md2x render internal/render/testdata/a.md -o /tmp/a-go.html` 与 `md2x render internal/dbml/testdata/schema.dbml -o /tmp/schema-go.html`。

## 6. 已知差距 / 下一步

1. **Mermaid 体积**：客户端方案让含图文档从 323KB 变成约 3.6MB。后续可选：构建时用 headless Chrome 烘焙 SVG，或按需 CDN/外链运行时；当前优先离线与零 Chrome 依赖。
2. **DBML 布局**：v1 是确定性分层布局；大 schema 的美观度不如 dagre/ELK。可按需引入布局库或增加手工坐标。
3. **字体/模板保真**：Markdown 的排版依赖模板与系统字体；与归档的 Rust 输出做像素级对比尚未自动化。`sample`/`paper` 也没有 highlight.js，需要语法着色时用 `docs` / `catalog` 模板。
4. **MCP**：本版未实现；CLI + skill 已覆盖 AI 调用面，后续可按官方 Go SDK 加薄适配。
5. **文件夹资源**：图片已内联；PDF/附件等非图片相对链接尚未复制到缓存目录。
6. **发布**：当前版本 `1.8.12`；跨平台二进制由 Go CI 构建，tag 时自动生成 `SHA256SUMS.txt` 并按 `.github/release-notes/<tag>.md` 创建 GitHub Release；发版后用 `scripts/install-local.sh` 把新版本装到 `~/.local/bin/md2x`、用 `md2x skill install` 更新 `~/.agents/skills/mdx/SKILL.md`；Homebrew/npm 分发、`md2x skill install` 的默认目录约定待定。

## 7. 验收清单

- [x] `go build ./...`、`go test ./...`、`go vet ./...` 通过。
- [x] `md2x render a.md --json` 输出合法 JSON，HTML 可离线打开，标题不重复，Mermaid 可渲染。
- [x] `md2x render schema.dbml --json` 输出关系图 + 数据字典，3 表/3 Ref 正确。
- [x] `md2x preview <dir> --json --no-open` 生成稳定 `index.html`，首页为根部 `README.md` 的渲染结果，页面可跳转，`.md` / `.dbml` 链接被改写。
- [x] `md2x render <dir> -o bundle.html --json` 输出 `kind:"bundle"`，单文件含目录、章节锚点、跨文档链接与 DBML 数据字典，`docs` 数正确。
- [x] Mermaid 图在构建期烘焙为浅/深双主题 SVG（Chrome），flowchart 在有 `d2` 时转 D2；工具缺失时回退运行时且不中断导出。
- [x] `md2x preview <file> --no-open` 输出路径可直接给浏览器。
- [x] `skills/mdx/SKILL.md` 含 frontmatter、命令决策表、JSON 契约、排错。
- [x] `md2x render a.md -o - --embed --meta=stderr` stdout 为纯 HTML、stderr 为单行元数据；`sha256` 与输出一致；页面无顶栏/品牌/SEO，bridge 在真实浏览器里回传 ready/height 并响应主题切换与本地链接点击。
- [x] `--root` 越界（`../`、绝对路径、symlink）默认 warning 且不读取；`--strict-root` 返回 `root_escape` 且不写出 HTML。
- [x] `--max-output` 超限返回 `output_too_large`，stdout 为空、目标文件不写入。
- [x] `md2x capabilities --json` 含 `features`/`templates`/`limits`/`bridge_version`，且不依赖用户配置。
- [x] `md2x pdf a.md --json` 输出合法 JSON：`pages`、`browser`、`outline:true`、`tagged:true`，PDF 用 PDFKit 打开有 3 级书签、页码正确、内页链接可跳转。
- [x] 无浏览器时 `md2x pdf` 返回 `1` 且错误里带安装提示；`--check` 只报告路径。
- [x] `--paper A3 --landscape` 输出 1191×842 pt，`--no-outline` 的 PDF 没有 `/Outlines`，`-o -` 输出以 `%PDF-` 开头。
- [x] Rust/Tauri 代码已移除；归档 tag `archive/rust-v1.6.0` 指向 1.6.0 的 main。
