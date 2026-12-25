package articles

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/head"
	"go.laravel.com/head/jsonld"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/str"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/internal/features"
	"app/internal/module"
	"app/internal/queryutil"
	"app/internal/tenancy"
	"app/modules/media"
	"app/modules/settings"
)

func publicRoutes(route *routing.Router) {
	route.Middleware(features.Require{Flag: Feature}).Group(func(route *routing.Router) {
		route.Get("/articles", PublicIndex).Name("public.articles.index")
		route.Get("/articles/{article}", PublicShow).Name("public.articles.show")
	})
}

type publicCategory struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// publicArticle is what visitors see of an article: nothing of its author's account.
type publicArticle struct {
	ID          int64           `json:"id"`
	Title       string          `json:"title"`
	Excerpt     string          `json:"excerpt"`
	Category    *publicCategory `json:"category"`
	PublishedAt *time.Time      `json:"published_at"`
}

func presentPublic(article Article) publicArticle {
	out := publicArticle{ID: article.ID, Title: article.Title, PublishedAt: article.PublishedAt}
	if article.Body != nil {
		out.Excerpt = excerpt(*article.Body)
	}
	if article.Category != nil {
		out.Category = &publicCategory{ID: article.Category.ID, Name: article.Category.Name}
	}
	return out
}

func published(q *model.Builder[Article]) *model.Builder[Article] {
	return q.WhereNull("deleted_at").Where("published", "=", true)
}

// listed are the published articles visitors find without a link.
func listed(q *model.Builder[Article]) *model.Builder[Article] {
	return published(q).Where("unlisted", "=", false)
}

func PublicIndex(r *web.Request) *web.Response {
	category := r.URL.Query().Get("category")
	// Only categories with something to read, so drafts don't give theirs away.
	categories, err := model.Query[ArticleCategory]().HasWhere("articles", listed).
		OrderBy("position").OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	shown := make([]publicCategory, len(categories))
	for i, c := range categories {
		shown[i] = publicCategory{ID: c.ID, Name: c.Name}
	}

	query := model.Query[Article]().Scope(listed).With("category").OrderByDesc("published_at").OrderByDesc("id")
	title, params := lang.Get(r, "Articles"), url.Values{}
	if category != "" {
		at := slices.IndexFunc(categories, func(c ArticleCategory) bool { return strconv.FormatInt(c.ID, 10) == category })
		if at < 0 {
			return web.Abort(http.StatusNotFound)
		}
		query = query.Where("category_id", "=", categories[at].ID)
		title = categories[at].Name
		params.Set("category", category)
	}
	articles, err := query.Paginate(r, queryutil.Page(r, 12))
	if err != nil {
		return web.Fail(err)
	}

	if page := articles.CurrentPage(); page > 1 {
		if page > articles.LastPage() {
			return web.Abort(http.StatusNotFound)
		}
		params.Set("page", strconv.Itoa(page))
	}
	path := "/articles"
	if len(params) > 0 {
		path += "?" + params.Encode()
	}
	settings.VisitorHead(r, path, head.Head{Title: title})
	return inertia.Render("public/articles/Index", inertia.Props{
		"articles":   articles.WithQueryString().Map(presentPublic),
		"categories": shown,
		"category":   category,
	})
}

func articlePath(id int64) string { return "/articles/" + strconv.FormatInt(id, 10) }

func PublicShow(r *web.Request) *web.Response {
	article, err := model.Query[Article]().Scope(published).With("category").FromRoute(r, "article")
	if err != nil {
		return web.Fail(err)
	}
	shown := presentPublic(article)
	body := ""
	if article.Body != nil {
		body, _ = media.ResolveBody(r, *article.Body, article.WatermarkImages)
		body = privateImage.ReplaceAllString(body, "")
	}
	h := head.Head{
		Title: cmp.Or(article.SeoTitle, article.Title), Description: cmp.Or(article.SeoDescription, shown.Excerpt), Type: "article",
	}
	schema := jsonld.Article{
		Headline: article.Title, Description: h.Description, DateModified: article.UpdatedAt,
		Publisher: &jsonld.Organization{Name: settings.SiteName(r)},
	}
	if article.PublishedAt != nil {
		schema.DatePublished = *article.PublishedAt
	}
	if image := firstImage.FindStringSubmatch(body); image != nil {
		schema.Image = image[2]
		if strings.HasPrefix(schema.Image, "/") {
			schema.Image = urls.To(r, schema.Image)
		}
		h.Images = []head.Image{{URL: schema.Image, Alt: image[1]}}
	}
	h.Schemas = []head.Schema{schema}
	settings.VisitorHead(r, articlePath(article.ID), h)
	res := inertia.Render("public/articles/Show", inertia.Props{"article": shown, "body": body})
	if article.HideFromSearch {
		return res.WithHeader("X-Robots-Tag", "noindex")
	}
	return res
}

// sitemap is the list and every article on it search engines may list, newest first.
func sitemap(ctx context.Context) ([]module.SitemapEntry, error) {
	if !features.Enabled(ctx, Feature) {
		return nil, nil
	}
	rows, err := model.Query[Article]().Scope(listed).Where("hide_from_search", "=", false).OrderByDesc("published_at").OrderByDesc("id").Limit(50_000).
		Select("id", "updated_at").Get[struct {
		ID        int64
		UpdatedAt time.Time
	}](ctx)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	entries := []module.SitemapEntry{{Path: "/articles"}}
	for _, row := range rows {
		entries = append(entries, module.SitemapEntry{Path: articlePath(row.ID), UpdatedAt: row.UpdatedAt})
	}
	return entries, nil
}

// shareProps tells the site header whether there are articles to link to, and
// gives the home page, which the app owns, the latest ones.
func shareProps(r *web.Request) (inertia.Props, error) {
	shown := false
	if tenancy.ScopeOf(r) == module.Tenant && features.Enabled(r, Feature) {
		var err error
		if shown, err = model.Query[Article]().Scope(listed).Exists(r); err != nil {
			return nil, err
		}
	}
	props := inertia.Props{"articles_page": shown}
	if shown && r.URL.Path == "/" {
		latest, err := model.Query[Article]().Scope(listed).With("category").OrderByDesc("published_at").OrderByDesc("id").Limit(5).Get(r)
		if err != nil {
			return nil, err
		}
		cards := make([]publicArticle, len(latest))
		for i, article := range latest {
			cards[i] = presentPublic(article)
		}
		props["latest_articles"] = cards
	}
	return props, nil
}

var (
	// privateImage is an image only signed-in staff may load; visitors would see it broken.
	privateImage = regexp.MustCompile(`!\[[^\]]*\]\([^)\s]*/media/\d+/(?:file|thumb|medium)[^)]*\)`)

	// firstImage is a body image with an address a link preview can load.
	firstImage = regexp.MustCompile(`!\[([^\]]*)\]\((https?://[^)\s]+|/[^/)\s][^)\s]*)`)

	markdownImage = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	markdownLink  = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	markdownMark  = regexp.MustCompile("(?m)^\\s*(?:#{1,6}|>|[-*+]|\\d+\\.)\\s+|<[^>]*>|[*`~|]")
)

// excerpt is the start of a Markdown body as plain text.
func excerpt(body string) string {
	body = markdownImage.ReplaceAllString(body, " ")
	body = markdownLink.ReplaceAllString(body, "$1")
	body = markdownMark.ReplaceAllString(body, "")
	return strings.TrimSpace(str.Limit(str.Squish(body), 160))
}
