# md2x 渲染基线样本 A

本样本用于 v2 迁移的**渲染保真度**对照，覆盖 Mermaid 图、本地图片、中英混排、宽表格与代码块。
This sample deliberately mixes Chinese and English so that line breaking, punctuation and font fallback are all exercised.

## 1. 中英混排段落

md2x 把 Markdown 与 DBML 转换成可交付的文档：HTML 是主产物，PDF 只是浏览器打印的派生结果。
当一段文字里出现 `inline code`、**加粗**、*斜体*、[链接](https://example.com) 以及 English words like
"self-contained single-file HTML" 时，断行与标点挤压（punctuation squeezing）都应当保持稳定。

> 引用块：产物是文件，不是窗口。生成完成后一个 `open report.html` 就完成了预览。
> 浏览器本身就是渲染器，不需要再包一层。

## 2. 宽表格

| 模块 | 行数 | 职责 | 输入 | 输出 | 依赖 | 风险 | 备注 |
|---|---:|---|---|---|---|---|---|
| md2x-core | 4970 | 渲染引擎 | Markdown / DBML | HTML / PDF | Chrome | 高 | 保真度是验收核心 |
| md2x-cli | 254 | 命令行入口 | 文件 / 目录 | 产物路径 | clap | 低 | 机器可读契约待补 |
| md2x-gui | 3949 | Tauri 桌面壳 | 拖拽 / 设置 | 窗口 | Tauri 2 | 中 | 维护成本偏高 |
| md2x-serve | 新增 | 本地预览服务 | HTTP | 预览页 | axum | 低 | 本计划新增 |

## 3. Mermaid 图

```mermaid
graph TD
    A[Markdown / DBML] --> B[md2x-core]
    B --> C{输出格式}
    C -->|html| D[自包含 HTML]
    C -->|pdf| E[Chrome 打印]
    C -->|docx| F[OOXML 包]
    C -->|png| G[Chrome 截图]
    D --> H[浏览器预览 / 交付]
    E --> H
```

```mermaid
sequenceDiagram
    participant U as 用户
    participant CLI as md2x CLI
    participant S as serve 守护进程
    participant B as 浏览器
    U->>CLI: md2x show report.html
    CLI->>S: POST /api/show
    S-->>B: SSE event: show
    B->>S: GET /view?p=report.html
    S-->>B: HTML 字节流
```

## 4. 本地图片

下图来自同目录的相对路径 `assets.png`，导出 HTML 时应被内联为 base64，确保单文件自包含。

![渐变测试图](assets.png)

## 5. 代码块

```rust
fn run() -> Result<(), error::MpeError> {
    let cli = Cli::parse();
    let path = Path::new(&cli.file);
    if !path.exists() {
        return Err(error::MpeError::FileNotFound(cli.file));
    }
    Ok(())
}
```

## 6. 列表与任务

- 有序列表项一
- 有序列表项二
  1. 嵌套项 A
  2. 嵌套项 B

- [x] 建立基线样本
- [ ] 补齐 `--json` 契约
- [ ] 常驻预览页