# HTTP API 契约（稳定读写面）

契约版本：`2026-11-22.1`（响应头 `X-API-Version`，以及 `GET /v1/meta`）。商用控制面见 [commercial-ops.md](commercial-ops.md)。

服务入口仍是仓库根目录 `cmd/server`（monorepo 边界说明见 `apps/api` / [`docs/monorepo.md`](./monorepo.md)）。无真实 Google/LLM 密钥时可演示；鉴权默认 fail-closed，本地 bypass 需显式 `AUTH_ALLOW_INSECURE_DEV=1`。

## 鉴权（IAM / SSO）

| `AUTH_MODE` | 行为 |
| --- | --- |
| （未设置，默认） | 进程拒绝启动 |
| `bypass` | 仅当 `AUTH_ALLOW_INSECURE_DEV=1`：每个受保护请求注入本地 `Principal`（`AUTH_DEV_*`） |
| `bearer` | 需要 `Authorization: Bearer <AUTH_BEARER_TOKEN>` |
| `oidc` | Bearer JWT 经 JWKS 验签（RS256/ES256），并校验 `iss`/`aud`/`exp`/`sub`。未签名 token 仅在 `AUTH_ALLOW_INSECURE_DEV=1` 且 `AUTH_OIDC_ALLOW_UNSIGNED=1` 时接受 |

公开路径（不鉴权）：`/healthz`、`/livez`、`/readyz`、`/metrics`、`/v1/meta`、`/v1/auth/providers`、所有 `OPTIONS`。

相关端点：

- `GET /v1/auth/providers` → `{ mode, providers[] }`
- `GET /v1/auth/me` → `{ principal: { sub, email, name, roles, tenant, source } }`
- `GET /v1/platform/status` → feature flags + **storage 快照** + infra + commercial 摘要
- `GET /v1/search?q=` / `GET /v1/audit` — 需 `FEATURE_SEARCH` / `FEATURE_AUDIT` 开启
- `GET /v1/commercial/status` · tenants / canary / hitl / lakehouse / sla — 见 [commercial-ops.md](commercial-ops.md)

### 存储并存快照

`GET /v1/meta` 与 `GET /v1/platform/status` 均含：

```json
"storage": {
  "want_mode": "dual",
  "mode": "dual",
  "fail_policy": "all",
  "sheets_kind": "memory",
  "pg_kind": "postgres",
  "notes": []
}
```

用于 Web / iOS / Android 展示「Sheets 旧链路 + PG」并存状态。验收见 [coexistence-acceptance.md](./coexistence-acceptance.md)。OpenAPI lite：`packages/api-types/openapi-lite.json`。

## 读写契约

### 读事实

`GET /v1/facts?ticker=AAPL`

```json
{
  "facts": [
    {
      "idempotency_key": "...",
      "spreadsheet_id": "...",
      "ticker": "AAPL",
      "fiscal_year": 2026,
      "fiscal_quarter": 4,
      "statement": "",
      "line_item": "total_revenue",
      "value": 119.6,
      "unit": ""
    }
  ],
  "meta": { "api_version": "2026-11-22.1", "count": 1, "ticker": "AAPL", "cache_hit": false }
}
```

`FEATURE_REDIS=1` 时 ingest 后再次查询可出现 `"cache_hit": true`（内存或 Redis）。

### 写 / 任务

- `POST /v1/ingest` — multipart 或 JSON；响应 `{ job, error }`
- `GET /v1/jobs/{id}` — `{ job }`
- `POST /v1/watch`、`POST /v1/charts/recommend`、`POST /v1/charts/apply` — 既有形状保持不变

### 运维占位

- `GET /v1/ops/alerts` — 进程内 stub 告警板（非生产 pager）
- `GET /metrics` — Prometheus
- `GET /livez` — 进程存活
- `GET /readyz` — 就绪（observe 已初始化）
- OTLP：`OTEL_EXPORTER_OTLP_ENDPOINT` 可空（noop）；接线见 `docs/observability.md`

### 错误

失败响应统一：`{ "error": "<message>" }`，HTTP 状态码表达类别（400/401/404/422/502/503）。

## 环境变量（鉴权）

```bash
AUTH_MODE=                 # 必填：bearer | oidc；本地 bypass 另需 AUTH_ALLOW_INSECURE_DEV=1
AUTH_ALLOW_INSECURE_DEV=   # 仅本地开发
AUTH_DEV_SUBJECT=dev-user
AUTH_DEV_EMAIL=dev@localhost
AUTH_DEV_NAME=Dev Bypass
AUTH_DEV_ROLES=admin,reader
AUTH_DEV_TENANT=local
AUTH_BEARER_TOKEN=        # bearer 模式必填
AUTH_OIDC_ISSUER=         # oidc 必填
AUTH_OIDC_CLIENT_ID=
AUTH_OIDC_AUDIENCE=       # oidc 必填
AUTH_OIDC_JWKS_URL=       # 可空：从 issuer/.well-known/openid-configuration 发现
AUTH_OIDC_ALLOW_UNSIGNED= # 仅本地，且需 AUTH_ALLOW_INSECURE_DEV=1
```

监听地址：本地 `trpc_go.yaml` 绑定 `127.0.0.1:8090`；容器使用 `trpc_go.container.yaml` 绑定 `0.0.0.0:8090`，由 Service/Ingress 暴露。

## 前端与多端

- `apps/web` → `packages/api-client`（ESM）
- `apps/mobile-ios` → `packages/swift-api-client`
- `apps/mobile-android` → 应用内 OkHttp 客户端（同 JSON 形状）

本地演示需 `AUTH_ALLOW_INSECURE_DEV=1 AUTH_MODE=bypass`。构建说明：[mobile.md](./mobile.md)。
