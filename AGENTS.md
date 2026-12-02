# AGENTS.md

md2x 是一个把 Markdown / DBML 渲染成自包含单文件 HTML 的 Go CLI（`cmd/md2x`，模板在 `templates/`，渲染逻辑在 `internal/render/`）。

## 常用命令

```bash
go build -o bin/md2x ./cmd/md2x     # 本地产物（bin/ 已 gitignore）
go test ./...                       # 单测
go test -race -count=1 ./...        # CI 同款
go vet ./... && gofmt -l internal cmd
./bin/md2x render <file|dir> -o out.html --json
./bin/md2x pdf <file|dir> -o out.pdf --json   # 需本机 Chromium（Chrome/Edge/Brave），无降级
```

CI 在 `.github/workflows/go.yml`：push 到任意分支跑 build/vet/race-test；推 `v*` tag 时五平台交叉编译并自动创建 GitHub Release（正文取 `.github/release-notes/<tag>.md`）。

## 发布流程（一次闭环）

1. **版本号**：沿用 1.x.y 补丁节奏（功能升级也按补丁发，例如 v1.7.3 的目录册模板）。
2. **代码提交**：`fix(scope): ...` / `feat: ...`，一次发布一个主题，不夹带无关改动。
3. **发版提交**：`chore(release): v<version>`，只改三处：`assets.go` 的 `Version`、`docs/implementation.md` 的「当前版本」、新增 `.github/release-notes/v<version>.md`（结构照上一版：简介 → 本版变更 → 实测 → 安装 → 验证 → 文档链接）。
4. **推送**：`git push origin main`；tag 用注释 tag 并推 `origin`：
   ```bash
   git tag -a v<version> -m "release v<version> ..." && git push origin v<version>
   ```
   推完等 CI：`gh run watch <run-id> --exit-status`，release job 失败就 `gh run rerun <run-id> --failed`（macOS runner 排队久了会被 cancel，重跑即可）。
5. **回验**：`gh release view v<version>` 确认非草稿、附件 5 个二进制 + `SHA256SUMS.txt`、正文与 notes 一致。
6. **更新本地版本（必须做，别让用户手动同步）**：推 `v*` tag 时 `pre-push` hook 会自动执行 `scripts/install-local.sh`；hook 没装或安装失败时手动补跑：
   ```bash
   ./scripts/setup-hooks.sh     # 新 clone / 新机器跑一次，链接 pre-push
   ./scripts/install-local.sh   # build 后 install 到 ~/.local/bin/md2x 并打印 version --json
   ```
   发版结束的标志是 `md2x version --json` 已等于新版本。
7. **gitee 镜像**（可选，代理常挂）：默认 `git push gitee` 会因 `127.0.0.1:7897` 代理失败，绕过代理直连：
   ```bash
   git -c http.proxy= -c https.proxy= push https://gitee.com/yujinping8620/md2x.git main v<version>
   ```

## Git hooks

`./scripts/setup-hooks.sh` 把版本化的 `scripts/hooks/pre-push` 链到 `.git/hooks/pre-push`（不覆盖其它 hook）：

- 推 `v*` tag 时自动跑 `scripts/install-local.sh`，把新版本装到 `~/.local/bin/md2x`；
- 安装失败只告警，不阻断发布推送；分支推送、tag 删除不触发；
- 临时跳过：`MD2X_SKIP_LOCAL_INSTALL=1 git push origin v<version>`。

## 约定

- 不改 `bin/`、`.gocache/` 等本地产物，不提交密钥。
- 图表改动要跑真浏览器验证（headless Chrome 截图 + 交互探测），不能只跑单测。
- 发版后工作区必须干净，tag、`origin/main`、`gitee/main` 指向同一提交。