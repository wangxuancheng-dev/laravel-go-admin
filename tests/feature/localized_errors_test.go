package feature_test

import (
	"net/url"
	"testing"

	"app/tests"
)

// A handler that fails with r.Validate's error, as most do, still answers in
// the visitor's language.
func TestValidationErrorsFollowTheVisitorsLanguage(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	acting := client.ActingAs(&admin)
	blank := url.Values{"title": {""}, "status": {"open"}}

	acting.Post("/tasks", blank).AssertInvalidMessage("title", "The title field is required.")
	// The language saved with the user beats this browser's cookie.
	acting.WithCookie("locale", "zh").Post("/tasks", blank).AssertInvalidMessage("title", "The title field is required.")
	acting.PutJSON("/profile/preferences", map[string]any{"locale": "zh"}).AssertNoContent()
	acting.Post("/tasks", blank).AssertInvalidMessage("title", "标题不能为空。")
	acting.WithCookie("locale", "en").PostJSON("/tasks", map[string]any{"title": "", "status": "open"}).
		AssertStatus(422).AssertInvalidMessage("title", "标题不能为空。")

	// Signed out, the cookie is all there is.
	client.NewBrowser().WithCookie("locale", "zh").Post("/login", url.Values{"email": {""}, "password": {""}}).
		AssertInvalidMessage("email", "邮箱不能为空。")
}
