package tenants

import (
	"errors"
	"testing"
)

func TestValidateStorageEndpointRejectsMetadata(t *testing.T) {
	t.Parallel()
	err := validateStorageEndpoint("http://169.254.169.254/")
	if !errors.Is(err, ErrUnusableStorage) {
		t.Fatalf("got %v", err)
	}
	if err := validateStorageEndpoint("http://10.0.0.5:9000"); err != nil {
		t.Fatal(err)
	}
	if err := validateStorageEndpoint("local:/tmp/bucket"); err != nil {
		t.Fatal(err)
	}
}
