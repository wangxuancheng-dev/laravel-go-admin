package feature_test

import (
	"net/url"
	"strconv"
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

	acting.Post("/admin/tasks", blank).AssertInvalidMessage("title", "The title field is required.")
	// The language saved with the user beats this browser's cookie.
	acting.WithCookie("locale", "zh").Post("/admin/tasks", blank).AssertInvalidMessage("title", "The title field is required.")
	acting.PutJSON("/admin/profile/preferences", map[string]any{"locale": "zh"}).AssertNoContent()
	acting.Post("/admin/tasks", blank).AssertInvalidMessage("title", "标题不能为空。")
	acting.WithCookie("locale", "en").PostJSON("/admin/tasks", map[string]any{"title": "", "status": "open"}).
		AssertStatus(422).AssertInvalidMessage("title", "标题不能为空。")

	// Signed out, the cookie is all there is.
	client.NewBrowser().WithCookie("locale", "zh").Post("/login", url.Values{"email": {""}, "password": {""}}).
		AssertInvalidMessage("email", "邮箱不能为空。")
}

// auth.Deny copy is English in code and reaches people in their language.
func TestDenialsFollowTheVisitorsLanguage(t *testing.T) {
	t.Parallel()
	client, admin := tests.Seeded(t, "admin@example.com")
	acting := client.ActingAs(&admin)
	path := "/admin/users/" + strconv.FormatInt(admin.ID, 10) + "/disable"

	acting.PostJSON(path, nil).AssertForbidden().AssertJSONPath("message", "You can't disable your own account.")
	acting.PutJSON("/admin/profile/preferences", map[string]any{"locale": "zh"}).AssertNoContent()
	acting.PostJSON(path, nil).AssertForbidden().AssertJSONPath("message", "不能禁用自己的账号。")
}
