# 快速开始

需要 Go **1.27.5+**（或 `GOTOOLCHAIN=go1.27.5`）、Node.js 20+，以及 [Laravel CLI](https://laravel.com/go/docs)。

```powershell
$env:GOTOOLCHAIN = "go1.27.5"
$env:Path = "$env:USERPROFILE\.laravel\bin;$env:Path"
copy .env.example .env   # 仅首次克隆；保持 APP_KEY 稳定

laravel migrate
laravel db:seed
npm install
laravel dev
```

打开 http://127.0.0.1:8000/login。

| 邮箱 | 密码 | 角色 |
|------|------|------|
| `admin@example.com` | `Admin123` | 管理员 |
| `demo@example.com` | `Demo1234` | 编辑（关闭租户）/ 平台只读（开启租户） |

Seed 仅在用户不存在时写入 — 重复 seed 不会重置密码。若本地密码被改乱，可用 `laravel admin:create` 或在界面中修改。

| 模式 | URL | 说明 |
|------|-----|------|
| 租户 **关**（默认） | http://127.0.0.1:8000/login | 单控制台 |
| 租户 **开** | http://platform.localhost:8000/login | `127.0.0.1` / 裸 `localhost` → **404**。租户应用：`http://{code}.localhost:8000/login` |

开启租户后，seed 的库是**平台**库；每个新租户的首个管理员来自创建表单（不是上表邮箱）。

## 本地开启租户

```ini
TENANCY_ENABLED=true
PLATFORM_HOST=platform.localhost
TENANCY_BASE_DOMAIN=localhost
```

迁移、seed，然后 `laravel dev`。详见 [多租户](./tenancy)。

## 文档站（本站）

```powershell
cd docs
npm install
cd ..
npm run docs:dev
```

## 接下来读什么

1. [模块](./modules) — 功能如何挂入控制台
2. [多租户](./tenancy) — 双控制台与作用域资源
3. [时间与时区](./timezone) — 瞬间与固定墙上时间、列表范围筛选
4. [HTTP API](./api) — Token、客户端、公开 vs 员工 API
5. [部署](./deploy) — 生产构建、进程与检查清单
6. [安全](./security) / [可观测性](./observability) — 加固与监控

应用 README（Docker、MySQL、CI 徽章）：[GitHub README](https://github.com/wangxuancheng-dev/laravel-go-admin#quick-start)。
