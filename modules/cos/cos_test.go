package cos_test

import (
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"

	"app/tests"
)

func TestTheCOSDiskExistsOnceItsBucketIsConfigured(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", laraveltest.Env(map[string]string{
		"TENCENT_COS_SECRET_ID": "id", "TENCENT_COS_SECRET_KEY": "secret",
		"TENCENT_COS_BUCKET": "acme-1250000000", "TENCENT_COS_REGION": "ap-guangzhou", "TENCENT_COS_URL": "https://cdn.example.com",
	}))

	url, err := storage.Use("cos").URL(client.Context(), "avatars/1.png")
	if err != nil || url != "https://cdn.example.com/avatars/1.png" {
		t.Fatalf("url = %q, err = %v", url, err)
	}
}
