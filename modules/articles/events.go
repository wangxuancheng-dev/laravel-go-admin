package articles

// Created, Updated and Deleted are published once the change is saved, from
// the console and the API alike.
type Created struct{ Article Article }

type Updated struct{ Article Article }

type Deleted struct{ Article Article }

func (Created) WebhookEvent() string { return "article.created" }
func (Updated) WebhookEvent() string { return "article.updated" }
func (Deleted) WebhookEvent() string { return "article.deleted" }

func (e Created) WebhookPayload() map[string]any { return webhookPayload(e.Article) }
func (e Updated) WebhookPayload() map[string]any { return webhookPayload(e.Article) }
func (e Deleted) WebhookPayload() map[string]any { return webhookPayload(e.Article) }

func webhookPayload(a Article) map[string]any {
	return map[string]any{"id": a.ID, "title": a.Title, "slug": a.Slug, "category_id": a.CategoryID}
}
