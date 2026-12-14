package feature_test

import (
	"testing"

	"app/tests"
)

func TestTheHomePageRedirectsGuestsToLogin(t *testing.T) {
	t.Parallel()
	client := tests.New(t)
	client.Get("/").AssertRedirect("/login")
}
