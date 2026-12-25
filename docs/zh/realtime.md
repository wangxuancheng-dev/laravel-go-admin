# 实时（Reverb）

广播属于框架能力，无需安装插件。通知铃铛始终使用其服务端推送流（`/admin/notifications/stream`），与所设连接无关。

## CSV 导出 / 导入进度

排队的 CSV 导出与用户导入在**私有**频道向已登录用户发布 `events.CsvJobUpdated`（`csv-job.updated`）：

| 控制台 | 频道 |
| --- | --- |
| 单库 / 租户（无多租户主机） | `users.{userId}.csv-jobs` |
| 平台 | `platform.users.{userId}.csv-jobs` |
| 租户工作区 | `tenants.{tenantId}.users.{userId}.csv-jobs` |

任务调用 `events.Publish`，因此 Reverb 缺失或宕机不会导致 CSV 任务失败。导出/导入页保留 **3 秒轮询** 作为回退，并将列表标为 Inertia **live 属性**，Echo 连接时也会刷新。仅当 `VITE_REVERB_APP_KEY` 非空时，在 `resources/js/app.tsx` 配置 Echo。

不运行 Reverb 时保持 `BROADCAST_CONNECTION=log`（默认）：任务仍会完成，列表仍会轮询，SSE 通知流不变。

| `BROADCAST_CONNECTION` | 效果 |
| --- | --- |
| `log`（默认） | 事件仅写日志；不向外界发送，私有或 presence 频道订阅返回 `403`。 |
| `discard` | 丢弃事件。 |
| `reverb` | 事件发布到 Reverb 服务器。 |

## 本地开发

在本机尝试 live 更新时，在 `.env` 设置连接与凭证（占位见 `.env.example`）：

```ini
BROADCAST_CONNECTION=reverb
REVERB_APP_ID=my-app
REVERB_APP_KEY=my-key
REVERB_APP_SECRET=my-secret
REVERB_HOST=localhost
REVERB_PORT=8080
REVERB_SCHEME=http
```

然后用 `npm run dev` 启动开发进程。它会跑应用、队列 worker（CSV 进度广播入队）、Vite 与 Reverb（`dev:reverb`，执行 `go run . reverb:start --debug` 并记录每次连接）。仅当 `BROADCAST_CONNECTION=reverb` 时 Reverb 才启动；否则该进程空闲。单独运行 `npm run dev:reverb` 只启动服务器。

`VITE_REVERB_*` 变量向浏览器提供 key、主机与端口，**从不**包含 secret。修改 `.env` 后重启 `npm run dev` 以便 Vite 读取。在 `routes/channels.go` 授权私有频道。其余见框架 `broadcasting.md` 与 `websockets.md`。

## 生产

**默认建议：** 在确有 live 更新需求前，生产保持 `BROADCAST_CONNECTION=log`。轮询已覆盖导出/导入。

需要实时时：

1. 优先使用**托管** Reverb / WebSocket 服务（含 TLS 与扩缩）。
2. 仅当托管不可行时自托管。`laravel reverb:start` 面向本地：单进程、内存状态，不能跨主机扩展。

### 环境变量清单（托管或自托管）

```ini
BROADCAST_CONNECTION=reverb
REVERB_APP_ID=...
REVERB_APP_KEY=...
REVERB_APP_SECRET=...          # 仅服务端；勿暴露给 Vite
REVERB_HOST=ws.example.com     # 浏览器与应用使用的主机名
REVERB_PORT=443
REVERB_SCHEME=https            # scheme 为 https 时浏览器用 wss://
REVERB_APP_ALLOWED_ORIGINS=example.com,*.example.com

VITE_REVERB_APP_KEY="${REVERB_APP_KEY}"
VITE_REVERB_HOST="${REVERB_HOST}"
VITE_REVERB_PORT="${REVERB_PORT}"
VITE_REVERB_SCHEME="${REVERB_SCHEME}"
```

还需要：

- **队列 worker**（广播入队）。
- 修改 `VITE_REVERB_*` 后重新构建前端资源。
- 频道认证留在应用：Echo 向与控制台相同主机的 `POST /broadcasting/auth` 发起（已在 `routes/channels.go` 接好）。

### 托管 Reverb

将 `REVERB_*` / `VITE_REVERB_*` 指向提供商集群。不要在应用服务器上跑 `reverb:start`。HTTPS 页面需要 `REVERB_SCHEME=https` 以便 Echo 打开 `wss://`。

### nginx 后的自托管

在回环（或私有网络）运行 Reverb，在 nginx 终结 TLS，并代理 WebSocket 与 Reverb 的 HTTP 发布 API：

```ini
# App + Vite（公网主机名）
REVERB_HOST=example.com
REVERB_PORT=443
REVERB_SCHEME=https

# reverb:start 绑定（私有）
REVERB_SERVER_HOST=127.0.0.1
REVERB_SERVER_PORT=8080
# 若代理将 Reverb 挂在 /reverb 下，可选路径前缀：
# REVERB_SERVER_PATH=/reverb
```

示例 nginx 站点（与应用相同证书；按上游端口/路径调整）：

```nginx
# 公网主机上的 WebSocket + Reverb HTTP API。
# Echo 连接 wss://example.com/app/...；应用经 https:// 发布。
map $http_upgrade $connection_upgrade {
    default upgrade;
    ''      close;
}

upstream reverb {
    server 127.0.0.1:8080;
}

server {
    listen 443 ssl http2;
    server_name example.com;

    # ssl_certificate / ssl_certificate_key ...

    # Reverb 提供的 Pusher 兼容路径（WebSocket + HTTP API）。
    location /app/ {
        proxy_pass http://reverb;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $connection_upgrade;
        proxy_read_timeout 60s;
    }

    location /apps/ {
        proxy_pass http://reverb;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }

    # 你现有的应用代理（Go 二进制）保持现状...
}
```

若将 Reverb 挂在路径前缀下，将 `REVERB_SERVER_PATH` 设为该前缀并把相同前缀代理到 Reverb。保持 `TRUSTED_PROXIES` 正确，以便应用在代理后识别 HTTPS。

自托管流程清单：

1. 应用（HTTPS）+ 队列 worker + `laravel reverb:start`（或受监管等价物）。
2. 如上 nginx，对 `/app/` 配置 `Upgrade` / `Connection`。
3. 匹配的 `REVERB_*` 与重新构建的 `VITE_REVERB_*` 资源。
4. 冒烟：打开导出页同时排队 CSV 导出；Reverb 运行时列表应在 3 秒轮询前刷新。