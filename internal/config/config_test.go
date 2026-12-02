package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	// Use a temporary working directory so the test never reads the local secret.
	previous, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(previous); err != nil {
			t.Error(err)
		}
	})
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("# Local configuration\nCOOKIE_SECRET=file-secret\nADDR=:9090\nBASE_URL=https://example.com/\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"COOKIE_SECRET", "ADDR", "BASE_URL"} {
		// t.Setenv registers cleanup before unsetting a possibly inherited value.
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := Load()
	if err != nil || cfg.CookieSecret != "file-secret" || cfg.Addr != ":9090" || cfg.BaseURL != "https://example.com" {
		t.Fatalf("unexpected file configuration: %+v, err=%v", cfg, err)
	}
	t.Setenv("COOKIE_SECRET", "environment-secret")
	cfg, err = Load()
	if err != nil || cfg.CookieSecret != "environment-secret" {
		t.Fatalf("environment did not override .env: %v", err)
	}

	for _, tc := range []struct {
		key   string
		value string
	}{
		{"COOKIE_SECRET", ""},
		{"COOKIE_SECRET", "replace-with-a-random-secret"},
		{"ADDR", "bad-address"},
		{"BASE_URL", "/relative"},
		{"BASE_URL", "http://localhost:8080/path"},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil {
				t.Fatal("invalid configuration was accepted")
			}
		})
	}
	if err := os.Remove(filepath.Join(dir, ".env")); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load()
	if err != nil || cfg.Addr != ":8080" || cfg.BaseURL != "http://localhost:8080" {
		t.Fatalf("environment-only configuration with defaults failed: %+v, err=%v", cfg, err)
	}
}
