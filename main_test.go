package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

// A failure to set up the S3 downloader used to be wrapped from a nil variable, so
// getAnsibleRepository returned nil and the caller carried on as if the pull had worked.
func TestGetAnsibleRepositoryReportsS3ConfigFailure(t *testing.T) {
	badConfig := filepath.Join(t.TempDir(), "aws-config")
	if err := os.WriteFile(badConfig, []byte("this is not an ini file\n[unclosed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_CONFIG_FILE", badConfig)
	t.Setenv("AWS_PROFILE", "definitely-not-a-profile")

	viper.Set("http-url", "")
	viper.Set("s3-arn", "arn:aws:s3:::bucket/playbooks.tgz")
	viper.Set("s3-conn-region", "")

	err := getAnsibleRepository(t.TempDir())
	if err == nil {
		t.Fatal("getAnsibleRepository returned nil when the S3 downloader could not be created")
	}
	if !strings.Contains(err.Error(), "unable to pull Ansible repo") {
		t.Fatalf("unexpected error: %v", err)
	}
}
