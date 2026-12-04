package events

// UserCreated is published when an admin adds a user from the console. It
// sends the new user a welcome notification and the user.created webhook.
type UserCreated struct {
	UserID int64
	Email  string
	Name   string
}

func (UserCreated) WebhookEvent() string { return "user.created" }

func (e UserCreated) WebhookPayload() map[string]any {
	return map[string]any{"id": e.UserID, "email": e.Email, "name": e.Name}
}
