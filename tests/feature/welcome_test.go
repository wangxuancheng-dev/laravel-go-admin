package feature_test

import (
	"testing"

	"app/tests"
)

func TestTheHomePageRedirectsGuestsToLogin(t *testing.T) {
	client := tests.New(t)
	client.Get("/").AssertRedirect("/login")
}
