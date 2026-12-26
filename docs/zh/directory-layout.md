# 目录结构

Laravel Go 将包放在仓库根目录（不在 `app/` 下）；Go 模块名为 `app`。

## 后端

| 路径 | 作用 |
|------|------|
| `main.go` | `laravel.Run(bootstrap.Options())` |
| `bootstrap/app.go` | 装配：模块注册（菜单顺序）、中间件顺序、迁移、Seed、服务、Inertia 共享属性 |
| `routes/web.go` | 登录、登出，以及各控制台在 auth + 操作日志 + 作用域之后的模块路由 |
| `routes/api.go` | 无状态 `/api/*` 路由（`/api/v1` 令牌与 me；按租户解析） |
| `apitoken/` | 个人访问令牌的 Bearer 请求守卫 |
| `docs/api.md` | API 版本、Bearer 认证、面向客户端的多租户 |
| `internal/module/` | 模块注册表：`Module`、`Console`、`Permission`、`MenuItem`，以及插件钩子（`hooks.go`） |
| `internal/i18n/` | 在 `go.laravel.com/lang` 之上补充的部分：存储文案（`Text`）、`Flash` / `Invalid`、cookie `locale` |
| `lang/` | `go.laravel.com/lang` 的服务端翻译，每种语言一个 JSON，以英文原文为键（没有 `en.json`；缺失时回退英文） |
| `internal/tenancy/` | 主机解析、租户连接池、会话守卫、平台库连接 |
| `modules/<name>/` | 功能模块（`core`、`platform` 注册核心处理器；示例含 `articles`、`tasks`、`media`、`dictionaries`、`settings`、`billing`） |
| `handlers/<resource>/` | 核心资源处理器，仅 CRUD 动词；额外操作拆成子资源（`tenantoperations`、`tenantsuspensions`） |
| `actions/` | 处理器、API、Seed 共用的多步领域操作（用户、角色、权限、API 令牌） |
| `actions/tenants/` | 租户生命周期：`Create`、`Migrate`、`SetStatus`、`Backup`、`Restore`、`Delete`、孤儿库清理 |
| `authz/` | 每请求用户与权限、`Permission` 中间件、控制台首页路由 |
| `oplog/` | 操作日志中间件 |
| `models/` | 核心模型及其策略（`DeleteUser`、`DeleteRole`）与枚举（租户状态） |
| `services/` | 进程级服务：租户配置与租户连接池 |
| `database/migrations/` | 核心迁移；`Tenant()` / `All()` 追加模块迁移 |
| `database/seeders/` | `database` Seeder：权限、演示账号、模块演示数据 |
| `database/factories/` | 测试工厂（`User`）；功能模块自己的工厂放在它的测试里 |
| `resources/js/lib/` | `i18n.ts` + `locales/catalog.ts`（语言注册表）+ `locales/*.json`（UI 字符串以英文为键，按语言拉取）、`timezone.ts`（支持的显示时区 — 须与 `clocktz.Supported` 一致 — 以及筛选边界；见 [时间与时区](./timezone.md)）、`utils.ts`（`useCan`、`useBase`） |
| `commands/` | `admin:create`、`tenants:migrate`、`workflow:demo`，以及调度（每租户每日日志裁剪） |
| `jobs/` | 队列任务，各嵌入 `tenancy.Job` 或 `tenancy.PlatformJob`；`RunTenantOperation` 在租户上执行平台操作 |
| `workflows/` | 持久化工作流（`demo.ping` 示例）；在 `bootstrap.Options().Workflows` 注册 |
| `listeners/` | `listeners.All`（Webhook、租户操作告警等）；领域事件可放在模块旁 |

## 前端

| 路径 | 作用 |
|------|------|
| `resources/js/app.tsx` | Inertia 入口；为 `admin/*` 与 `platform/*` 页面应用 `AdminLayout` 作为持久布局 |
| `resources/js/layouts/AdminLayout.tsx` | 双控制台外壳，跨访问只挂载一次；菜单来自服务端 |
| `resources/js/components/page.tsx` | `Page`：页面 `<Head>` 标题、页头操作与 flash 消息 |
| `resources/js/pages/` | `auth/`、`admin/`（租户控制台）、`platform/` |
| `resources/js/components/` | 数据表（可选行选、服务端列排序、工具栏经 `onRefresh` 刷新、可选 `columnSettingsKey` 列显隐；见 Tasks 列表）、列表筛选、分页、表单字段（翻译服务端错误）、记录操作；`ui/` 为 shadcn 风格基元。可选 AG Grid 仅按页使用 — 见 [ag-grid.md](ag-grid.md) |
| `resources/js/lib/utils.ts` | `cn`、`useCan`（仅隐藏 UI；路由强制权限） |
| `resources/js/types/` | 共享属性与模型类型 |

## 运行时（忽略）

`storage/database.sqlite`、`storage/tenants/`、`public/build/`、`node_modules/`、`app.exe`。