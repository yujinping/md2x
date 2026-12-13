# 配置

md2x 有一层很小的用户配置：把常用的模板、主题、图表策略写进一个 `config.toml`，之后 `render` / `preview` / `pdf` 不传对应参数就沿用它。配置只提供默认值，命令行参数永远优先。

不确定当前读的是哪份文件、某个键到底来自文件还是内置默认值，直接跑 `md2x config`（人读）或 `md2x config --json`（机器读），见下文「查看生效配置」。

- 样例文件：[`config.example.toml`](../config.example.toml)
- 解析实现：[`internal/config/config.go`](../internal/config/config.go)

## 文件放在哪

按下面的顺序找，**只使用第一个存在的文件**，多个文件不会合并：

| 顺序 | 位置 | 说明 |
| --- | --- | --- |
| 1 | `$MD2X_CONFIG` | 显式路径。设置后只认它，文件不存在直接报错，不会再往下找 |
| 2 | `$XDG_CONFIG_HOME/md2x/config.toml` | `XDG_CONFIG_HOME` 为空时跳过 |
| 3 | `~/.config/md2x/config.toml` | 最常见的位置 |
| 4 | `os.UserConfigDir()/md2x/config.toml` | macOS 为 `~/Library/Application Support/md2x/config.toml` |

只缺文件不会打扰你：2–4 找不到就静默跳过，等于没有配置。第 1 项是例外——既然明确指了路径，md2x 会把它当作错误报出来，避免「以为读到了，其实没读」。

## 能配什么

| 键 | 取值 | 未配置时 | 生效命令 |
| --- | --- | --- | --- |
| `template` | `docs` / `catalog` / `paper` / `sample`，或模板目录、`template.html` 的路径 | 单文件 `sample`；文件夹聚合 `catalog` | `render` / `preview` / `pdf` |
| `theme` | `auto` / `light` / `dark` | `auto` | `render` / `preview` / `pdf` |
| `diagram` | `auto` / `d2` / `svg` / `mermaid` | `auto` | `render` / `preview` / `pdf` |
| `bundle` | `true` / `false` | `true` | 仅 `preview` 的目录输入 |

几点容易误解的地方：

- **`theme` 只管首屏。** 四个内置模板都有主题按钮，读者点过之后选择记在 `localStorage["md2x.theme"]`，下次打开优先于配置；`auto` 也不再读 `prefers-color-scheme`，首屏固定亮色。想验证配置是否生效，用无痕窗口。
- **`bundle` 只影响 `preview`。** `md2x render <目录>` 始终聚合出一个 HTML，没有逐页模式；`bundle = false` 只让 `preview` 回到「每篇一个页面 + 文件索引」。
- **`template` 可以是路径。** 相对路径按**当前工作目录**解析，不是配置文件所在目录；写在配置里建议用绝对路径。
- 其余参数（`--var`、`--exclude`、`--full-width`、`--title`、`--paper`、`--chrome` 等）没有配置键，只能写在命令行。
- `templates`、`skill`、`version` 不读配置。

## 写法

md2x 只实现 TOML 的一个子集，够用但比标准 TOML 窄：

```toml
# 注释
template = "catalog"      # 行尾注释也支持
theme = 'dark'            # 单引号、双引号等价
diagram = d2              # 裸值；不能带空格
bundle = false            # false / 0 / no / off / disabled 都算关闭
```

规则与边界：

- 只解析顶层 `key = value`。`[section]` 这样的表头会被跳过，但**它下面的键仍按顶层读取**——不要用分节来隔离配置，直接平铺。
- 键名大小写不敏感。模板 id 精确匹配、区分大小写；`theme` / `diagram` 会先转小写再校验，所以 `DARK` 也能用。
- 未知键静默忽略，便于配置文件向前兼容。
- 空值（`theme =`、`theme = ""`）视为没写，回落到命令行默认值。
- 裸值不能含空格：`template = my template` 会报错，要写成 `template = "my template"`。
- 双引号里只处理 `\"` 和 `\\` 两个转义；单引号内原样保留。不支持数组、多行字符串、嵌套表。
- 文件可以带 UTF-8 BOM。
- 语法错误会让命令直接失败，报错带行号，例如 `line 3: expected key = value`、`line 5: unquoted value "two words"`。

## 优先级

```
命令行参数  >  config.toml  >  命令自身的默认值
```

对每个键单独判断：只传了 `--theme`，`template` / `diagram` 仍从配置取。`--theme auto` 也算「显式传了」，会压掉配置里的 `dark`。

配置里的 `theme` / `diagram` 非法（比如 `theme = "amoled"`）时，只要该键没在命令行给出，命令会在启动阶段报错退出：

```
md2x render: invalid theme "amoled" (want auto, light or dark)
```

`bundle` 不做校验：除上面那几个否定词外，任何值都当 `true`，所以 `bundle = flase` 会静默失效。

## 临时忽略配置（--no-config）

`md2x render --no-config` 会完全跳过配置加载：不读 `$MD2X_CONFIG`、`$XDG_CONFIG_HOME`、`~/.config`、`os.UserConfigDir()`，`template` / `theme` / `diagram` 只用命令行值与内置默认值。

这是给宿主（比如编辑器右栏预览）的正式契约：宿主不应当依赖用户机器上的模板和主题，否则同一份 Markdown 在不同机器上产物不同。

```bash
md2x render /abs/doc.md -o - --embed --theme dark --meta=stderr --no-config --root /abs/workspace
```

注意：

- `--no-config` 只影响当前这一次调用，不修改、不迁移配置文件；
- 它不改变 `md2x config` 的行为——`config` 命令仍然是用来查看配置的，会照常读取；
- `MD2X_CONFIG=/dev/null` 的旧绕行方式仍然可用，但正式场景请用 `--no-config`。

## 三个常用场景

**1. 个人默认：目录册 + 深色**

```toml
# ~/.config/md2x/config.toml
template = "catalog"
theme = "dark"
```

**2. 文档仓库用项目级配置**

不想污染全局配置时，把配置放进仓库，再用环境变量指过去（`direnv` 可以自动加载）：

```bash
# .envrc
export MD2X_CONFIG="$PWD/md2x.toml"
```

```toml
# md2x.toml
template = "docs"
theme = "light"
diagram = "svg"    # 团队机器不一定装了 d2，统一走 Chrome 烘焙
```

注意 `MD2X_CONFIG` 指向的文件必须存在，删掉配置后记得同时清掉这个变量。

**3. 逐页预览**

```toml
bundle = false
```

之后 `md2x preview docs/` 输出每篇一个 HTML 加文件索引，适合要按页分享或逐页校对时使用；临时想合并回来仍然可以 `--bundle`。

## 查看生效配置

```bash
md2x config          # 文件、四个键的取值与来源、搜索顺序
md2x config --json   # 同样的内容，一行 JSON
```

人读输出：

```text
config file: /Users/you/.config/md2x/config.toml
  template = "catalog"    [file]
  theme    = "dark"       [file]
  diagram  = "auto"       [default]
  bundle   = true         [default]

search order (first existing file wins):
  * /Users/you/.config/md2x/config.toml
    /Users/you/Library/Application Support/md2x/config.toml  (missing)
```

- `[file]` 表示值来自配置文件，`[default]` 表示该键没写、用的是内置默认值；
- `template` 未设置时显示 `(unset: sample for a file, catalog for a folder)`，因为单文件和文件夹的默认模板不同；
- `bundle` 未设置时按 `true` 显示；
- `search order` 里 `*` 标出实际读取的文件，`(missing)` 标出不存在的候选；一个文件都没有时显示 `(none; built-in defaults)`；
- `MD2X_CONFIG` 指了不存在的文件时，`md2x config` 和渲染命令一样返回 `1`。

JSON 契约：

```json
{
  "ok": true,
  "command": "config",
  "file": "/Users/you/.config/md2x/config.toml",
  "found": true,
  "values": {"template": "catalog", "theme": "dark", "diagram": "auto", "bundle": true},
  "sources": {"template": "file", "theme": "file", "diagram": "default", "bundle": "default"},
  "candidates": [
    {"path": "/Users/you/.config/md2x/config.toml", "exists": true, "used": true},
    {"path": "/Users/you/Library/Application Support/md2x/config.toml", "exists": false, "used": false}
  ]
}
```

没有配置文件时 `file` 是空串、`found` 是 `false`、`values.template` 是空串（表示交给命令决定），其余 `values` 是内置默认值。

`md2x config` 只**报告**配置内容，不校验 `theme` / `diagram` 是否合法；非法值仍会在 `render` / `preview` / `pdf` 启动时报错。

## 排错

**改完没生效**

1. 命令里是不是已经显式给了对应的 `--template` / `--theme` / `--diagram` / `--bundle` / `--no-bundle`？
2. `echo $MD2X_CONFIG` 是否指到了别处（它一旦设置，其余路径全部失效）？
3. 文件是不是落在了第 4 项（`~/Library/Application Support/md2x/config.toml`），而你改的是 `~/.config/md2x/config.toml`？
4. 主题类问题先换无痕窗口：浏览器里的 `md2x.theme` 会盖过首屏配置。

**报 `config file not found`**

`MD2X_CONFIG` 指了不存在的路径。要么补齐文件，要么 `unset MD2X_CONFIG` 回到默认搜索。

**配置写坏了，连渲染都起不来**

先绕过配置跑一次，确认问题在配置而不是输入：

```bash
MD2X_CONFIG=/dev/null md2x render doc.md -o /tmp/doc.html
```

能跑通就按报错行号改配置；`/dev/null` 是合法的空配置。

**想确认最终用了哪份配置**

先跑 `md2x config` 或 `md2x config --json`（见「查看生效配置」），不用再靠产物反推。

## 还不支持

- 没有 `--config` 参数（指定另一份配置文件），项目级配置只能通过 `MD2X_CONFIG` 环境变量指定；忽略配置用 `--no-config`；
- 不支持按目录层级叠加配置（例如仓库根一份、子目录再覆盖一份）。
