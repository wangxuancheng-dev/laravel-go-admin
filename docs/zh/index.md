---
layout: home

hero:
  name: Laravel Go Admin
  text: 管理后台起步项目
  tagline: RBAC、模块、API、支付与运维 — 需要时再打开多租户做成 SaaS。基于 Laravel Go + Inertia。
  actions:
    - theme: brand
      text: 快速开始
      link: /zh/getting-started
    - theme: alt
      text: 模块
      link: /zh/modules
    - theme: alt
      text: HTTP API
      link: /zh/api

features:
  - title: 进程内模块
    details: 功能包通过进程内注册表挂载路由、菜单与权限 — 没有进程外插件运行时。
    link: /zh/modules
    linkText: 阅读模块
  - title: 可选多租户
    details: 默认单控制台；打开后为「每租户独立库」的平台与工作区控制台，缓存、限流键与存储路径按租户隔离。
    link: /zh/tenancy
    linkText: 阅读多租户
  - title: 插件
    details: 登录、邮件、存储、支付、短信等可选集成通过模块钩子接入，删除即可卸干净。
    link: /zh/plugins
    linkText: 阅读插件
  - title: HTTP API
    details: Bearer `/api/v1`、访客公开 API、OpenAPI、配额与 Webhook。
    link: /zh/api
    linkText: 阅读 API
  - title: 安全
    details: IP 白名单、Webhook SSRF 校验、生产环境 HSTS/CSP，以及 CI 中的租户作用域检查。
    link: /zh/security
    linkText: 阅读安全
  - title: 可观测性
    details: 本地 Jaeger / Prometheus / Grafana，以及追踪与指标的生产配置建议。
    link: /zh/observability
    linkText: 阅读可观测性
---

## 截图

<div class="screenshot-grid">
  <figure>
    <img src="../screenshots/login.png" alt="登录" />
    <figcaption>登录</figcaption>
  </figure>
  <figure>
    <img src="../screenshots/console.png" alt="平台控制台" />
    <figcaption>平台仪表盘</figcaption>
  </figure>
  <figure>
    <img src="../screenshots/tenants.png" alt="租户" />
    <figcaption>租户生命周期</figcaption>
  </figure>
  <figure>
    <img src="../screenshots/users.png" alt="用户" />
    <figcaption>用户与角色</figcaption>
  </figure>
  <figure>
    <img src="../screenshots/tenant.png" alt="租户控制台" />
    <figcaption>租户控制台</figcaption>
  </figure>
  <figure>
    <img src="../screenshots/support.png" alt="客服聊天" />
    <figcaption>客服聊天</figcaption>
  </figure>
</div>

## 浏览

| 主题 | 页面 |
|------|------|
| 快速开始 | [getting-started](/zh/getting-started) |
| 模块 | [modules](/zh/modules) |
| 插件 | [plugins](/zh/plugins) · [目录](/zh/plugins-catalog) |
| 多租户 | [tenancy](/zh/tenancy) |
| 时间与时区 | [timezone](/zh/timezone) |
| HTTP API | [api](/zh/api) · [变更记录](/zh/api-changelog) |
| 部署 | [deploy](/zh/deploy) |
| 安全 | [security](/zh/security) |
| 目录结构 | [directory-layout](/zh/directory-layout) |
| 可观测性 | [observability](/zh/observability) |
| 实时推送 | [realtime](/zh/realtime) |
| AG Grid | [ag-grid](/zh/ag-grid) |
| 路线图 | [roadmap](/zh/roadmap) |

<div class="home-note">

本地预览：在仓库根目录执行 <code>npm run docs:dev</code>（先在 <code>docs/</code> 下 <code>npm install</code>）。应用安装步骤见 <a href="./getting-started">快速开始</a>。

</div>
