package events

// UserCreated is published when a console user is added: by an admin, or by
// the person themselves signing up (directly or through a login provider). It
// welcomes the new user, tells the other user managers, and sends the
// user.created webhook.
type UserCreated struct {
	UserID int64
	Email  string
	Name   string
	By     int64 // the admin who added them; 0 when they signed up
}

func (UserCreated) WebhookEvent() string { return "user.created" }

func (e UserCreated) WebhookPayload() map[string]any {
	return map[string]any{"id": e.UserID, "email": e.Email, "name": e.Name}
}
