package oss_test

import (
	"testing"

	"go.laravel.com/config"

	"plugins/oss"
)

func configure(vars map[string]string) *config.Config {
	cfg := &config.Config{}
	oss.Configure(cfg, config.NewEnv(vars))

	return cfg
}

func TestAddsTheOSSDiskFromTheEnvironment(t *testing.T) {
	cfg := configure(map[string]string{
		"ALIYUN_OSS_ACCESS_KEY_ID": "id", "ALIYUN_OSS_ACCESS_KEY_SECRET": "secret",
		"ALIYUN_OSS_BUCKET": "acme", "ALIYUN_OSS_REGION": "cn-hangzhou", "ALIYUN_OSS_URL": "https://cdn.example.com",
	})

	disk, ok := cfg.Filesystems.Disks[oss.DiskName].(config.S3Disk)
	if !ok {
		t.Fatalf("disks = %v", cfg.Filesystems.Disks)
	}
	want := config.S3Disk{
		Bucket: "acme", Region: "oss-cn-hangzhou", Endpoint: "https://s3.oss-cn-hangzhou.aliyuncs.com",
		URL:         "https://cdn.example.com",
		Credentials: config.AWSCredentials{AccessKeyID: "id", SecretAccessKey: "secret"},
	}
	if disk != want {
		t.Errorf("disk = %+v, want %+v", disk, want)
	}
}

func TestAnExplicitEndpointWins(t *testing.T) {
	cfg := configure(map[string]string{
		"ALIYUN_OSS_ACCESS_KEY_ID": "id", "ALIYUN_OSS_ACCESS_KEY_SECRET": "secret", "ALIYUN_OSS_BUCKET": "acme",
		"ALIYUN_OSS_REGION": "oss-cn-hangzhou", "ALIYUN_OSS_ENDPOINT": "https://s3.oss-cn-hangzhou-internal.aliyuncs.com",
	})

	disk := cfg.Filesystems.Disks[oss.DiskName].(config.S3Disk)
	if disk.Endpoint != "https://s3.oss-cn-hangzhou-internal.aliyuncs.com" || disk.Region != "oss-cn-hangzhou" {
		t.Errorf("disk = %+v", disk)
	}
}

func TestNoDiskWithoutTheBucketAndKeys(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"empty":     {},
		"no keys":   {"ALIYUN_OSS_BUCKET": "acme", "ALIYUN_OSS_REGION": "cn-hangzhou"},
		"no bucket": {"ALIYUN_OSS_ACCESS_KEY_ID": "id", "ALIYUN_OSS_ACCESS_KEY_SECRET": "s", "ALIYUN_OSS_REGION": "cn-hangzhou"},
		"no region": {"ALIYUN_OSS_ACCESS_KEY_ID": "id", "ALIYUN_OSS_ACCESS_KEY_SECRET": "s", "ALIYUN_OSS_BUCKET": "acme"},
	} {
		if disks := configure(vars).Filesystems.Disks; len(disks) != 0 {
			t.Errorf("%s: disks = %v", name, disks)
		}
	}
}
