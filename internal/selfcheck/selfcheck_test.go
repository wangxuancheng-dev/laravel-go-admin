package selfcheck

import (
	"testing"

	"go.laravel.com/config"
)

func TestAppURLNeedsHTTPSOutsideLocalDevelopment(t *testing.T) {
	tests := []struct {
		name string
		url  string
		env  config.Environment
		ok   bool
	}{
		{"https in production", "https://pay.example.com", config.Production, true},
		{"plain http in production", "http://pay.example.com", config.Production, false},
		{"loopback in production", "https://localhost", config.Production, false},
		{"private address in staging", "https://10.0.0.5", config.Staging, false},
		{"no scheme", "pay.example.com", config.Production, false},
		{"plain http locally", "http://localhost:8080", config.Local, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := appURLError(tt.url, tt.env)
			if (err == nil) != tt.ok {
				t.Fatalf("appURLError(%q, %s) = %v", tt.url, tt.env, err)
			}
		})
	}
}

func TestEndpointLabelShowsOnlyTheHost(t *testing.T) {
	if got := endpointLabel(""); got != "AWS S3" {
		t.Errorf("empty endpoint = %q", got)
	}
	if got := endpointLabel("https://cos.ap-shanghai.myqcloud.com/path?X-Key=secret"); got != "cos.ap-shanghai.myqcloud.com" {
		t.Errorf("endpoint = %q", got)
	}
	if got := endpointLabel("://bad"); got != "custom endpoint" {
		t.Errorf("bad endpoint = %q", got)
	}
}
