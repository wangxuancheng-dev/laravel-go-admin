package oss_test

import (
	"testing"

	"go.laravel.com/laraveltest"
	"go.laravel.com/storage"

	"app/tests"
)

func TestTheOSSDiskExistsOnceItsBucketIsConfigured(t *testing.T) {
	t.Parallel()
	client, _ := tests.Seeded(t, "admin@example.com", laraveltest.Env(map[string]string{
		"ALIYUN_OSS_ACCESS_KEY_ID": "id", "ALIYUN_OSS_ACCESS_KEY_SECRET": "secret",
		"ALIYUN_OSS_BUCKET": "acme", "ALIYUN_OSS_REGION": "cn-hangzhou", "ALIYUN_OSS_URL": "https://cdn.example.com",
	}))

	url, err := storage.Use("oss").URL(client.Context(), "avatars/1.png")
	if err != nil || url != "https://cdn.example.com/avatars/1.png" {
		t.Fatalf("url = %q, err = %v", url, err)
	}
}
