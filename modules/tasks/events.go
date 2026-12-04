package tasks

// Created, Updated and Deleted are published once the change is saved, from
// the console, the API and the bulk actions alike.
type Created struct{ Task Task }

type Updated struct{ Task Task }

type Deleted struct{ Task Task }

func (Created) WebhookEvent() string { return "task.created" }
func (Updated) WebhookEvent() string { return "task.updated" }
func (Deleted) WebhookEvent() string { return "task.deleted" }

func (e Created) WebhookPayload() map[string]any { return webhookPayload(e.Task) }
func (e Updated) WebhookPayload() map[string]any { return webhookPayload(e.Task) }

func (e Deleted) WebhookPayload() map[string]any {
	return map[string]any{"id": e.Task.ID, "title": e.Task.Title}
}

func webhookPayload(t Task) map[string]any {
	return map[string]any{"id": t.ID, "title": t.Title, "status": t.Status}
}
