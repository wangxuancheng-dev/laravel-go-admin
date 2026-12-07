// Package oss adds an Alibaba Cloud OSS storage disk to a Laravel for Go
// application. OSS speaks the S3 protocol, so the disk is the framework's own
// S3 disk pointed at OSS's S3-compatible endpoint; there is no SDK.
//
// A package's Register can't add a disk, because the configuration is final by
// then, so the host application calls [Configure] from its Configure option:
//
//	Configure: func(cfg *config.Config, env *config.Env) {
//		oss.Configure(cfg, env)
//	},
//
// Set ALIYUN_OSS_BUCKET and the keys, and the disk "oss" exists; set
// FILESYSTEM_DISK=oss to make it the default.
//
//	ALIYUN_OSS_ACCESS_KEY_ID      the RAM user's AccessKey ID
//	ALIYUN_OSS_ACCESS_KEY_SECRET  its secret
//	ALIYUN_OSS_BUCKET             the bucket's name
//	ALIYUN_OSS_REGION             such as cn-hangzhou
//	ALIYUN_OSS_ENDPOINT           overrides https://s3.oss-{region}.aliyuncs.com
//	                              (use the internal endpoint on ECS, say)
//	ALIYUN_OSS_URL                the start of public file URLs, such as a CDN
//
// OSS signs S3 requests with the region "oss-{region}".
package oss

import (
	"cmp"
	"strings"

	"go.laravel.com/config"
)

// DiskName is the disk Configure adds.
const DiskName = "oss"

// Config holds the OSS settings, read by [ConfigFromEnv].
type Config struct {
	AccessKeyID     string
	AccessKeySecret string
	Bucket          string
	Region          string
	Endpoint        string
	URL             string
}

// ConfigFromEnv reads the ALIYUN_OSS_* settings.
func ConfigFromEnv(env *config.Env) Config {
	return Config{
		AccessKeyID:     env.String("ALIYUN_OSS_ACCESS_KEY_ID", ""),
		AccessKeySecret: env.String("ALIYUN_OSS_ACCESS_KEY_SECRET", ""),
		Bucket:          env.String("ALIYUN_OSS_BUCKET", ""),
		Region:          env.String("ALIYUN_OSS_REGION", ""),
		Endpoint:        env.String("ALIYUN_OSS_ENDPOINT", ""),
		URL:             env.String("ALIYUN_OSS_URL", ""),
	}
}

// Enabled reports whether the bucket and its keys are set.
func (c Config) Enabled() bool {
	return c.Bucket != "" && c.AccessKeyID != "" && c.AccessKeySecret != "" && (c.Region != "" || c.Endpoint != "")
}

// Disk is the S3 disk for the bucket.
func (c Config) Disk() config.S3Disk {
	region := strings.TrimPrefix(c.Region, "oss-")
	endpoint := c.Endpoint
	signing := ""
	if region != "" {
		signing = "oss-" + region
		endpoint = cmp.Or(endpoint, "https://s3.oss-"+region+".aliyuncs.com")
	}

	return config.S3Disk{
		Bucket:   c.Bucket,
		Region:   signing,
		Endpoint: endpoint,
		URL:      c.URL,
		Credentials: config.AWSCredentials{
			AccessKeyID:     c.AccessKeyID,
			SecretAccessKey: c.AccessKeySecret,
		},
	}
}

// Configure adds the "oss" disk when ALIYUN_OSS_* is set.
func Configure(cfg *config.Config, env *config.Env) {
	if env == nil {
		return
	}
	oss := ConfigFromEnv(env)
	if !oss.Enabled() {
		return
	}
	if cfg.Filesystems.Disks == nil {
		cfg.Filesystems.Disks = map[string]config.Disk{}
	}
	cfg.Filesystems.Disks[DiskName] = oss.Disk()
}
