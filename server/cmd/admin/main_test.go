package main

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func envOf(vars map[string]string) func(string) string {
	return func(key string) string { return vars[key] }
}

func validEnv() map[string]string {
	return map[string]string{
		"CLERK_SECRET_KEY": "sk_test_x",
		"DATABASE_URL":     "postgres://localhost/onsite",
		"GENERATOR_URL":    "http://onsite-82f2.railway.internal:3001",
		"ADMIN_USER_IDS":   "user_a, user_b,",
	}
}

func TestLoadConfig_ValidEnv(t *testing.T) {
	cfg, err := loadConfig(envOf(validEnv()))
	if err != nil {
		t.Fatalf("loadConfig() error = %v", err)
	}
	if cfg.port != "3002" {
		t.Errorf("port = %q, want default 3002", cfg.port)
	}
	if _, ok := cfg.admins["user_b"]; !ok || len(cfg.admins) != 2 {
		t.Errorf("admins = %v, want {user_a, user_b}", cfg.admins)
	}
	if cfg.docsEnabled {
		t.Error("docs must be off unless ENABLE_API_DOCS=true")
	}
}

func TestLoadConfig_RefusesToStartWhenMisconfigured(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(map[string]string)
		wantErr string
	}{
		{"missing clerk key", func(e map[string]string) { delete(e, "CLERK_SECRET_KEY") }, "CLERK_SECRET_KEY"},
		{"missing database url", func(e map[string]string) { delete(e, "DATABASE_URL") }, "DATABASE_URL"},
		{"missing generator url", func(e map[string]string) { delete(e, "GENERATOR_URL") }, "GENERATOR_URL"},
		{"generator url without scheme", func(e map[string]string) { e["GENERATOR_URL"] = "onsite-82f2.railway.internal:3001" }, "GENERATOR_URL"},
		{"generator url with wrong scheme", func(e map[string]string) { e["GENERATOR_URL"] = "ftp://host" }, "GENERATOR_URL"},
		{"generator url without host", func(e map[string]string) { e["GENERATOR_URL"] = "http://" }, "GENERATOR_URL"},
		{"missing admin ids", func(e map[string]string) { delete(e, "ADMIN_USER_IDS") }, "ADMIN_USER_IDS"},
		{"admin ids only separators", func(e map[string]string) { e["ADMIN_USER_IDS"] = " , ," }, "ADMIN_USER_IDS"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := validEnv()
			tt.mutate(env)

			_, err := loadConfig(envOf(env))

			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("loadConfig() error = %v, want it to mention %s", err, tt.wantErr)
			}
		})
	}
}

func TestLoadConfig_HonoursPortAndDocsFlag(t *testing.T) {
	env := validEnv()
	env["PORT"] = "9000"
	env["ENABLE_API_DOCS"] = "true"

	cfg, err := loadConfig(envOf(env))
	if err != nil {
		t.Fatalf("loadConfig() error = %v", err)
	}
	if cfg.port != "9000" || !cfg.docsEnabled {
		t.Errorf("port = %q docs = %v, want 9000 and true", cfg.port, cfg.docsEnabled)
	}
}

func TestNewServer_WriteTimeoutExceedsGeneratorClientTimeout(t *testing.T) {
	srv := newServer(":3002", http.NewServeMux())

	if srv.ReadHeaderTimeout != 10*time.Second {
		t.Errorf("ReadHeaderTimeout = %s, want 10s", srv.ReadHeaderTimeout)
	}
	if srv.WriteTimeout <= 10*time.Second {
		t.Errorf("WriteTimeout = %s, want it to exceed the generator client's 10s timeout", srv.WriteTimeout)
	}
}
