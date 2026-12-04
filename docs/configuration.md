# 配置

md2x 有一层很小的用户配置：把常用的模板、主题、图表策略写进一个 `config.toml`，之后 `render` / `preview` / `pdf` 不传对应参数就沿用它。配置只提供默认值，命令行参数永远优先。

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

当前版本没有 `md2x config` 之类的自省命令（见下节）。可以这样间接验证：

```bash
# 主题：看输出 HTML 的 data-theme（在第 2 行）
md2x render doc.md -o /tmp/with-config.html
grep -m1 'data-theme' /tmp/with-config.html

# 模板 / 图表策略：看产物特征或直接对比 --template 显式指定的结果
md2x render doc.md -o /tmp/with-config.html
md2x render doc.md -o /tmp/forced.html --template sample
```

## 已知缺口

- 没有 `md2x config` 子命令打印「生效值 + 来源文件」，排查只能靠上面的间接验证；
- 没有 `--config` 参数，项目级配置只能通过 `MD2X_CONFIG` 环境变量指定；
- 不支持按目录层级叠加配置（例如仓库根一份、子目录再覆盖一份）。

需要的话可以补一个 `md2x config --json`（输出每个键的最终值、来源和候选路径），这是最小改动。