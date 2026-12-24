# 网页端使用指南

`apps/web` 是 earnings-sync 的网页界面：可以直接**上传财报文件**、**手动同步**最新公开财报，并查看、筛选、导出已整理的财务数据。

## 本地快速开始

```bash
# 终端 1：启动服务（默认 http://127.0.0.1:8090）
go run ./cmd/server -conf trpc_go.yaml

# 终端 2：在仓库根目录启动静态页面（页面会加载 ../../packages/api-client）
make web
# 打开 http://127.0.0.1:5173/apps/web/
```

如果加固分支要求本地演示显式开启开发鉴权，请按该分支 README 的启动命令加上对应环境变量。

打开页面后，顶部的状态条会显示三件事：

- **服务连接**：绿色表示已连上服务；红色时按提示检查服务是否启动、以及「连接设置」里的服务地址。
- **访问状态**：「本地演示模式 · 无需登录」表示不需要令牌；显示「需要访问令牌」时，在「连接设置」中填写访问令牌。
- **存储位置**：显示数据会保存到 Google 表格、数据库，或本地演示存储。

## 上传财报文件

1. 把文件拖进虚线框（或拖到页面任意位置），也可以点击虚线框选择文件。
2. 填写公司代码（例如 `AAPL`）。文件名形如 `aapl_2026q4.csv` 时会自动识别。
3. 点击「上传并导入」。上传过程显示进度，解析写入期间显示处理中；完成后右下角提示结果，下方表格自动刷新。
4. 只想看看解析结果、不写入表格时，勾选「仅预览，不写入表格」。

支持的格式：CSV、Excel（`.xlsx`）、PDF、HTML、TXT；单个文件不超过 20 MB。页面会在上传前检查类型和大小。可以先用 `testdata/aapl_2026q4.csv` 体验。

## 手动同步

「手动同步」会从 `configs/companies.yaml` 中为公司配置的公开来源（如 SEC 公告）拉取最新财报。

- 填写公司代码只同步这一家；留空则同步全部已配置公司。
- 勾选「仅检查，不写入表格」可以先看会拉到什么。
- 同步结束后会列出每家公司的结果；失败项会附上原因（例如未配置模型时无法解析非表格格式的公告）。
- 没有公开来源的公司（例如 SpaceX）请直接上传文件。

## 连接 Google 表格

没有配置 Google 凭据时，服务使用本地演示存储，页面状态条会显示「本地演示存储（未连接 Google 表格）」；重启服务后需要重新导入。

- **服务账号（适合改已有表格、CI / 无人值守）**：按 [google-sheets-setup.md](google-sheets-setup.md) 创建服务账号、下载 JSON 密钥，把密钥里的 `client_email` 加为目标表格的编辑者，并在 `.env` 写入 `GOOGLE_APPLICATION_CREDENTIALS`。
- **用户 OAuth（推荐，适合新建表格或服务账号遇到网盘配额问题时）**：按 [connect.md](connect.md) 第 4 节创建「桌面应用」OAuth 客户端，运行 `go run ./cmd/googleauth` 完成授权，并在 `.env` 写入 `GOOGLE_OAUTH_CLIENT` / `GOOGLE_OAUTH_TOKEN`。用你自己的 Google 账号写入时，不必再把每张表共享给服务账号。
- 新建表格还需要启用 Google Drive API，见 [connect.md](connect.md) 第 4 节。

密钥和令牌只保存在你自己的电脑上，不要提交到 Git，也不要发到聊天里。配置完成后运行：

```bash
go run ./cmd/doctor
```

「Google 表格」显示通过后，回到网页上传文件或点击「立即同步」，状态条会显示「保存到 Google 表格」。

## 页面调用的接口

| 操作 | 接口 |
| --- | --- |
| 上传文件 | `POST /v1/ingest`（multipart：`ticker`、`file`，可选 `dry_run`） |
| 手动同步 | `POST /v1/watch`（JSON：`ticker`、`dry_run`） |
| 查看数据 | `GET /v1/facts?ticker=` |
| 状态 | `GET /v1/meta`、`GET /v1/auth/me`、`GET /v1/platform/status` |

页面与服务通常不在同一端口，浏览器会先发 CORS 预检请求；`OPTIONS /v1/ingest`、`OPTIONS /v1/watch`、`OPTIONS /v1/jobs/{id}` 会返回允许跨域的响应。
