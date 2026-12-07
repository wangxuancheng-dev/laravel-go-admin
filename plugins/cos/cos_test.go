package cos_test

import (
	"testing"

	"go.laravel.com/config"

	"plugins/cos"
)

func configure(vars map[string]string) *config.Config {
	cfg := &config.Config{}
	cos.Configure(cfg, config.NewEnv(vars))

	return cfg
}

func TestAddsTheCOSDiskFromTheEnvironment(t *testing.T) {
	cfg := configure(map[string]string{
		"TENCENT_COS_SECRET_ID": "id", "TENCENT_COS_SECRET_KEY": "secret",
		"TENCENT_COS_BUCKET": "acme-1250000000", "TENCENT_COS_REGION": "ap-guangzhou", "TENCENT_COS_URL": "https://cdn.example.com",
	})

	disk, ok := cfg.Filesystems.Disks[cos.DiskName].(config.S3Disk)
	if !ok {
		t.Fatalf("disks = %v", cfg.Filesystems.Disks)
	}
	want := config.S3Disk{
		Bucket: "acme-1250000000", Region: "ap-guangzhou", Endpoint: "https://cos.ap-guangzhou.myqcloud.com",
		URL:         "https://cdn.example.com",
		Credentials: config.AWSCredentials{AccessKeyID: "id", SecretAccessKey: "secret"},
	}
	if disk != want {
		t.Errorf("disk = %+v, want %+v", disk, want)
	}
}

func TestAnExplicitEndpointWins(t *testing.T) {
	cfg := configure(map[string]string{
		"TENCENT_COS_SECRET_ID": "id", "TENCENT_COS_SECRET_KEY": "secret", "TENCENT_COS_BUCKET": "acme-1250000000",
		"TENCENT_COS_REGION": "ap-guangzhou", "TENCENT_COS_ENDPOINT": "https://cos-internal.ap-guangzhou.tencentcos.cn",
	})

	if disk := cfg.Filesystems.Disks[cos.DiskName].(config.S3Disk); disk.Endpoint != "https://cos-internal.ap-guangzhou.tencentcos.cn" {
		t.Errorf("disk = %+v", disk)
	}
}

func TestNoDiskWithoutTheBucketAndKeys(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"empty":     {},
		"no keys":   {"TENCENT_COS_BUCKET": "acme", "TENCENT_COS_REGION": "ap-guangzhou"},
		"no bucket": {"TENCENT_COS_SECRET_ID": "id", "TENCENT_COS_SECRET_KEY": "s", "TENCENT_COS_REGION": "ap-guangzhou"},
	} {
		if disks := configure(vars).Filesystems.Disks; len(disks) != 0 {
			t.Errorf("%s: disks = %v", name, disks)
		}
	}
}
