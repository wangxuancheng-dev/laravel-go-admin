package feature_test

import (
	"net/url"
	"testing"

	"app/tests"
)

// A handler that fails with r.Validate's error, as most do, still answers in
// the visitor's language.
func TestValidationErrorsFollowTheVisitorsLanguage(t *testing.T) {
	client, admin := tests.Seeded(t, "admin@example.com")
	acting := client.ActingAs(&admin)
	blank := url.Values{"title": {""}, "status": {"open"}}

	acting.Post("/tasks", blank).AssertInvalidMessage("title", "The title field is required.")
	acting.WithCookie("locale", "zh").Post("/tasks", blank).AssertInvalidMessage("title", "标题不能为空。")
	acting.WithCookie("locale", "zh").PostJSON("/tasks", map[string]any{"title": "", "status": "open"}).
		AssertStatus(422).AssertInvalidMessage("title", "标题不能为空。")
}
