import { defineConfig } from "vitepress";

const repo = "laravel-go-admin";
const github = `https://github.com/wangxuancheng-dev/${repo}`;
const isPages = process.env.GITHUB_ACTIONS === "true";
const base = process.env.DOCS_BASE || (isPages ? `/${repo}/` : "/");

export default defineConfig({
  title: "Laravel Go Admin",
  description:
    "SaaS admin starter for Laravel Go — modules, tenancy, API, security, and ops.",
  base,
  cleanUrls: true,
  lastUpdated: true,
  metaChunk: true,
  // Markdown also links into app source (plugins/, modules/, resources/) for GitHub readers.
  ignoreDeadLinks: [/^\.\.?\//, /^https?:\/\/localhost/],
  head: [
    [
      "link",
      { rel: "icon", href: `${base}favicon.svg`, type: "image/svg+xml" },
    ],
    ["meta", { name: "theme-color", content: "#0f766e" }],
    ["meta", { property: "og:type", content: "website" }],
    ["meta", { property: "og:title", content: "Laravel Go Admin" }],
    [
      "meta",
      {
        property: "og:description",
        content:
          "SaaS admin starter for Laravel Go — modules, tenancy, API, security, and ops.",
      },
    ],
    ["meta", { name: "twitter:card", content: "summary" }],
  ],
  markdown: {
    image: {
      lazyLoading: true,
    },
  },
  themeConfig: {
    siteTitle: "Laravel Go Admin",
    logo: { src: "/logo.svg", alt: "Laravel Go Admin" },
    nav: [
      { text: "Get started", link: "/getting-started" },
      {
        text: "Guide",
        items: [
          { text: "Modules", link: "/modules" },
          { text: "Plugins", link: "/plugins" },
          { text: "Plugin catalog", link: "/plugins-catalog" },
          { text: "Tenancy", link: "/tenancy" },
          { text: "Directory layout", link: "/directory-layout" },
        ],
      },
      {
        text: "API",
        items: [
          { text: "HTTP API", link: "/api" },
          { text: "API changelog", link: "/api-changelog" },
          { text: "Realtime", link: "/realtime" },
          {
            text: "OpenAPI (repo)",
            link: `${github}/blob/main/handlers/openapi/openapi.yaml`,
          },
        ],
      },
      {
        text: "Ops",
        items: [
          { text: "Security", link: "/security" },
          { text: "Observability", link: "/observability" },
        ],
      },
      { text: "Roadmap", link: "/roadmap" },
      {
        text: "Repo",
        items: [
          { text: "GitHub", link: github },
          { text: "Changelog", link: `${github}/blob/main/CHANGELOG.md` },
          { text: "Contributing", link: `${github}/blob/main/CONTRIBUTING.md` },
          { text: "Upgrading", link: `${github}/blob/main/UPGRADING.md` },
        ],
      },
    ],
    sidebar: [
      {
        text: "Start",
        items: [
          { text: "Overview", link: "/" },
          { text: "Getting started", link: "/getting-started" },
          { text: "Directory layout", link: "/directory-layout" },
          { text: "Roadmap", link: "/roadmap" },
        ],
      },
      {
        text: "Architecture",
        collapsed: false,
        items: [
          { text: "Modules", link: "/modules" },
          { text: "Plugins", link: "/plugins" },
          { text: "Plugin catalog", link: "/plugins-catalog" },
          { text: "Tenancy", link: "/tenancy" },
        ],
      },
      {
        text: "HTTP & API",
        collapsed: false,
        items: [
          { text: "HTTP API", link: "/api" },
          { text: "API changelog", link: "/api-changelog" },
          { text: "Realtime", link: "/realtime" },
        ],
      },
      {
        text: "Ops",
        collapsed: false,
        items: [
          { text: "Security", link: "/security" },
          { text: "Observability", link: "/observability" },
        ],
      },
      {
        text: "Frontend",
        items: [{ text: "AG Grid (optional)", link: "/ag-grid" }],
      },
    ],
    search: {
      provider: "local",
      options: {
        detailedView: true,
      },
    },
    socialLinks: [{ icon: "github", link: github }],
    editLink: {
      pattern: `${github}/edit/main/docs/:path`,
      text: "Edit this page on GitHub",
    },
    lastUpdated: {
      text: "Updated",
      formatOptions: {
        dateStyle: "medium",
      },
    },
    outline: {
      label: "On this page",
      level: [2, 3],
    },
    docFooter: {
      prev: "Previous",
      next: "Next",
    },
    returnToTopLabel: "Back to top",
    sidebarMenuLabel: "Menu",
    darkModeSwitchLabel: "Appearance",
    externalLinkIcon: true,
    footer: {
      message:
        'Released under the <a href="https://opensource.org/licenses/MIT">MIT License</a>.',
      copyright: `Copyright © ${new Date().getFullYear()} <a href="${github}">Laravel Go Admin</a>`,
    },
  },
});
