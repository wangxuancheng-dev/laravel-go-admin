import { defineConfig, type DefaultTheme } from 'vitepress'

const repo = 'laravel-go-admin'
const github = `https://github.com/wangxuancheng-dev/${repo}`
const isPages = process.env.GITHUB_ACTIONS === 'true'
const base = process.env.DOCS_BASE || (isPages ? `/${repo}/` : '/')

function nav(prefix: '' | '/zh'): DefaultTheme.NavItem[] {
    const p = prefix
    if (prefix === '/zh') {
        return [
            { text: '快速开始', link: `${p}/getting-started` },
            {
                text: '指南',
                items: [
                    { text: '模块', link: `${p}/modules` },
                    { text: '插件', link: `${p}/plugins` },
                    { text: '插件目录', link: `${p}/plugins-catalog` },
                    { text: '多租户', link: `${p}/tenancy` },
                    { text: '目录结构', link: `${p}/directory-layout` },
                    { text: '时间与时区', link: `${p}/timezone` },
                ],
            },
            {
                text: 'API',
                items: [
                    { text: 'HTTP API', link: `${p}/api` },
                    { text: 'API 变更记录', link: `${p}/api-changelog` },
                    { text: '实时推送', link: `${p}/realtime` },
                    {
                        text: 'OpenAPI（仓库）',
                        link: `${github}/blob/main/handlers/openapi/openapi.yaml`,
                    },
                ],
            },
            {
                text: '运维',
                items: [
                    { text: '部署', link: `${p}/deploy` },
                    { text: '安全', link: `${p}/security` },
                    { text: '可观测性', link: `${p}/observability` },
                ],
            },
            { text: '路线图', link: `${p}/roadmap` },
            {
                text: '仓库',
                items: [
                    { text: 'GitHub', link: github },
                    { text: 'Changelog', link: `${github}/blob/main/CHANGELOG.md` },
                    { text: '贡献指南', link: `${github}/blob/main/CONTRIBUTING.md` },
                    { text: '升级说明', link: `${github}/blob/main/UPGRADING.md` },
                ],
            },
        ]
    }

    return [
        { text: 'Get started', link: '/getting-started' },
        {
            text: 'Guide',
            items: [
                { text: 'Modules', link: '/modules' },
                { text: 'Plugins', link: '/plugins' },
                { text: 'Plugin catalog', link: '/plugins-catalog' },
                { text: 'Tenancy', link: '/tenancy' },
                { text: 'Directory layout', link: '/directory-layout' },
                { text: 'Time and timezone', link: '/timezone' },
            ],
        },
        {
            text: 'API',
            items: [
                { text: 'HTTP API', link: '/api' },
                { text: 'API changelog', link: '/api-changelog' },
                { text: 'Realtime', link: '/realtime' },
                {
                    text: 'OpenAPI (repo)',
                    link: `${github}/blob/main/handlers/openapi/openapi.yaml`,
                },
            ],
        },
        {
            text: 'Ops',
            items: [
                { text: 'Deploy', link: '/deploy' },
                { text: 'Security', link: '/security' },
                { text: 'Observability', link: '/observability' },
            ],
        },
        { text: 'Roadmap', link: '/roadmap' },
        {
            text: 'Repo',
            items: [
                { text: 'GitHub', link: github },
                { text: 'Changelog', link: `${github}/blob/main/CHANGELOG.md` },
                { text: 'Contributing', link: `${github}/blob/main/CONTRIBUTING.md` },
                { text: 'Upgrading', link: `${github}/blob/main/UPGRADING.md` },
            ],
        },
    ]
}

function sidebar(prefix: '' | '/zh'): DefaultTheme.Sidebar {
    const p = prefix
    if (prefix === '/zh') {
        return [
            {
                text: '开始',
                items: [
                    { text: '概览', link: `${p}/` },
                    { text: '快速开始', link: `${p}/getting-started` },
                    { text: '目录结构', link: `${p}/directory-layout` },
                    { text: '路线图', link: `${p}/roadmap` },
                ],
            },
            {
                text: '架构',
                collapsed: false,
                items: [
                    { text: '模块', link: `${p}/modules` },
                    { text: '插件', link: `${p}/plugins` },
                    { text: '插件目录', link: `${p}/plugins-catalog` },
                    { text: '多租户', link: `${p}/tenancy` },
                    { text: '时间与时区', link: `${p}/timezone` },
                ],
            },
            {
                text: 'HTTP 与 API',
                collapsed: false,
                items: [
                    { text: 'HTTP API', link: `${p}/api` },
                    { text: 'API 变更记录', link: `${p}/api-changelog` },
                    { text: '实时推送', link: `${p}/realtime` },
                ],
            },
            {
                text: '运维',
                collapsed: false,
                items: [
                    { text: '部署', link: `${p}/deploy` },
                    { text: '安全', link: `${p}/security` },
                    { text: '可观测性', link: `${p}/observability` },
                ],
            },
            {
                text: '前端',
                items: [{ text: 'AG Grid（可选）', link: `${p}/ag-grid` }],
            },
        ]
    }

    return [
        {
            text: 'Start',
            items: [
                { text: 'Overview', link: '/' },
                { text: 'Getting started', link: '/getting-started' },
                { text: 'Directory layout', link: '/directory-layout' },
                { text: 'Roadmap', link: '/roadmap' },
            ],
        },
        {
            text: 'Architecture',
            collapsed: false,
            items: [
                { text: 'Modules', link: '/modules' },
                { text: 'Plugins', link: '/plugins' },
                { text: 'Plugin catalog', link: '/plugins-catalog' },
                { text: 'Tenancy', link: '/tenancy' },
                { text: 'Time and timezone', link: '/timezone' },
            ],
        },
        {
            text: 'HTTP & API',
            collapsed: false,
            items: [
                { text: 'HTTP API', link: '/api' },
                { text: 'API changelog', link: '/api-changelog' },
                { text: 'Realtime', link: '/realtime' },
            ],
        },
        {
            text: 'Ops',
            collapsed: false,
            items: [
                { text: 'Deploy', link: '/deploy' },
                { text: 'Security', link: '/security' },
                { text: 'Observability', link: '/observability' },
            ],
        },
        {
            text: 'Frontend',
            items: [{ text: 'AG Grid (optional)', link: '/ag-grid' }],
        },
    ]
}

export default defineConfig({
    title: 'Laravel Go Admin',
    description:
        'Admin starter for Laravel Go — modules, optional tenancy, API, security, and ops.',
    base,
    cleanUrls: true,
    lastUpdated: true,
    metaChunk: true,
    ignoreDeadLinks: [/^\.\.?\//, /^https?:\/\/localhost/],
    head: [
        ['link', { rel: 'icon', href: `${base}favicon.svg`, type: 'image/svg+xml' }],
        ['meta', { name: 'theme-color', content: '#0f766e' }],
        ['meta', { property: 'og:type', content: 'website' }],
        ['meta', { property: 'og:title', content: 'Laravel Go Admin' }],
        [
            'meta',
            {
                property: 'og:description',
                content:
                    'Admin starter for Laravel Go — modules, optional tenancy, API, security, and ops.',
            },
        ],
        ['meta', { name: 'twitter:card', content: 'summary' }],
    ],
    markdown: {
        image: {
            lazyLoading: true,
        },
    },
    locales: {
        root: {
            label: 'English',
            lang: 'en-US',
            themeConfig: {
                siteTitle: 'Laravel Go Admin',
                logo: { src: '/logo.svg', alt: 'Laravel Go Admin' },
                nav: nav(''),
                sidebar: sidebar(''),
                search: {
                    provider: 'local',
                    options: { detailedView: true },
                },
                socialLinks: [{ icon: 'github', link: github }],
                editLink: {
                    pattern: `${github}/edit/main/docs/:path`,
                    text: 'Edit this page on GitHub',
                },
                lastUpdated: {
                    text: 'Updated',
                    formatOptions: { dateStyle: 'medium' },
                },
                outline: { label: 'On this page', level: [2, 3] },
                docFooter: { prev: 'Previous', next: 'Next' },
                returnToTopLabel: 'Back to top',
                sidebarMenuLabel: 'Menu',
                darkModeSwitchLabel: 'Appearance',
                langMenuLabel: 'Language',
                externalLinkIcon: true,
                footer: {
                    message:
                        'Released under the <a href="https://opensource.org/licenses/MIT">MIT License</a>.',
                    copyright: `Copyright © ${new Date().getFullYear()} <a href="${github}">Laravel Go Admin</a>`,
                },
            },
        },
        zh: {
            label: '简体中文',
            lang: 'zh-CN',
            link: '/zh/',
            description:
                '面向 Laravel Go 的管理后台起步项目 — 模块、可选多租户、API、安全与运维。',
            themeConfig: {
                siteTitle: 'Laravel Go Admin',
                logo: { src: '/logo.svg', alt: 'Laravel Go Admin' },
                nav: nav('/zh'),
                sidebar: sidebar('/zh'),
                search: {
                    provider: 'local',
                    options: {
                        detailedView: true,
                        translations: {
                            button: { buttonText: '搜索', buttonAriaLabel: '搜索' },
                            modal: {
                                displayDetails: '显示详细列表',
                                resetButtonTitle: '清除查询',
                                backButtonTitle: '关闭搜索',
                                noResultsText: '没有结果',
                                footer: {
                                    selectText: '选择',
                                    navigateText: '切换',
                                    closeText: '关闭',
                                },
                            },
                        },
                    },
                },
                socialLinks: [{ icon: 'github', link: github }],
                editLink: {
                    pattern: `${github}/edit/main/docs/:path`,
                    text: '在 GitHub 上编辑此页',
                },
                lastUpdated: {
                    text: '更新于',
                    formatOptions: { dateStyle: 'medium' },
                },
                outline: { label: '本页目录', level: [2, 3] },
                docFooter: { prev: '上一页', next: '下一页' },
                returnToTopLabel: '回到顶部',
                sidebarMenuLabel: '菜单',
                darkModeSwitchLabel: '外观',
                langMenuLabel: '切换语言',
                externalLinkIcon: true,
                footer: {
                    message:
                        '基于 <a href="https://opensource.org/licenses/MIT">MIT License</a> 发布。',
                    copyright: `Copyright © ${new Date().getFullYear()} <a href="${github}">Laravel Go Admin</a>`,
                },
            },
        },
    },
})
