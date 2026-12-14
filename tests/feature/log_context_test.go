package feature_test

import (
	"testing"

	"app/tests"
)

// The request log context reads the caller's user ID, which must not panic
// for guests: an unauthenticated API call should get its normal answer.
func TestGuestRequestsPassTheLogContext(t *testing.T) {
	t.Parallel()
	client := tests.New(t)

	client.Get("/api/version").AssertOK()
	client.Get("/api/v1/tasks").AssertUnauthorized()
	client.Get("/login").AssertOK()
}
