// Package cos adds a Tencent Cloud COS storage disk to a Laravel for Go
// application. COS speaks the S3 protocol, so the disk is the framework's own
// S3 disk pointed at COS's S3-compatible endpoint; there is no SDK.
//
// A package's Register can't add a disk, because the configuration is final by
// then, so the host application calls [Configure] from its Configure option:
//
//	Configure: func(cfg *config.Config, env *config.Env) {
//		cos.Configure(cfg, env)
//	},
//
// Set TENCENT_COS_BUCKET and the keys, and the disk "cos" exists; set
// FILESYSTEM_DISK=cos to make it the default.
//
//	TENCENT_COS_SECRET_ID   the CAM user's SecretId
//	TENCENT_COS_SECRET_KEY  its SecretKey
//	TENCENT_COS_BUCKET      the bucket's name with its APPID, bucket-1250000000
//	TENCENT_COS_REGION      such as ap-guangzhou
//	TENCENT_COS_ENDPOINT    overrides https://cos.{region}.myqcloud.com
//	TENCENT_COS_URL         the start of public file URLs, such as a CDN
package cos

import (
	"cmp"

	"go.laravel.com/config"
)

// DiskName is the disk Configure adds.
const DiskName = "cos"

// Config holds the COS settings, read by [ConfigFromEnv].
type Config struct {
	SecretID  string
	SecretKey string
	Bucket    string
	Region    string
	Endpoint  string
	URL       string
}

// ConfigFromEnv reads the TENCENT_COS_* settings.
func ConfigFromEnv(env *config.Env) Config {
	return Config{
		SecretID:  env.String("TENCENT_COS_SECRET_ID", ""),
		SecretKey: env.String("TENCENT_COS_SECRET_KEY", ""),
		Bucket:    env.String("TENCENT_COS_BUCKET", ""),
		Region:    env.String("TENCENT_COS_REGION", ""),
		Endpoint:  env.String("TENCENT_COS_ENDPOINT", ""),
		URL:       env.String("TENCENT_COS_URL", ""),
	}
}

// Enabled reports whether the bucket and its keys are set.
func (c Config) Enabled() bool {
	return c.Bucket != "" && c.SecretID != "" && c.SecretKey != "" && (c.Region != "" || c.Endpoint != "")
}

// Disk is the S3 disk for the bucket.
func (c Config) Disk() config.S3Disk {
	return config.S3Disk{
		Bucket:   c.Bucket,
		Region:   c.Region,
		Endpoint: cmp.Or(c.Endpoint, "https://cos."+c.Region+".myqcloud.com"),
		URL:      c.URL,
		Credentials: config.AWSCredentials{
			AccessKeyID:     c.SecretID,
			SecretAccessKey: c.SecretKey,
		},
	}
}

// Configure adds the "cos" disk when TENCENT_COS_* is set.
func Configure(cfg *config.Config, env *config.Env) {
	if env == nil {
		return
	}
	cos := ConfigFromEnv(env)
	if !cos.Enabled() {
		return
	}
	if cfg.Filesystems.Disks == nil {
		cfg.Filesystems.Disks = map[string]config.Disk{}
	}
	cfg.Filesystems.Disks[DiskName] = cos.Disk()
}
