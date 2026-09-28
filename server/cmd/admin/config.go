package main

import (
	"errors"
	"fmt"
	"net/url"

	"github.com/osiobomighie/onsite/server/internal/middleware"
)

type config struct {
	clerkKey     string
	databaseURL  string
	generatorURL string
	admins       map[string]struct{}
	port         string
	docsEnabled  bool
}

// loadConfig reads the service's settings through getenv and refuses anything
// that would leave the service running but unusable: a missing secret, an
// unparseable generator address, or an allowlist that admits nobody.
func loadConfig(getenv func(string) string) (config, error) {
	cfg := config{
		clerkKey:     getenv("CLERK_SECRET_KEY"),
		databaseURL:  getenv("DATABASE_URL"),
		generatorURL: getenv("GENERATOR_URL"),
		admins:       middleware.ParseAdminAllowlist(getenv("ADMIN_USER_IDS")),
		port:         getenv("PORT"),
		docsEnabled:  getenv("ENABLE_API_DOCS") == "true",
	}
	if cfg.port == "" {
		cfg.port = "3002"
	}

	switch {
	case cfg.clerkKey == "":
		return config{}, errors.New("CLERK_SECRET_KEY is required")
	case cfg.databaseURL == "":
		return config{}, errors.New("DATABASE_URL is required")
	case cfg.generatorURL == "":
		return config{}, errors.New("GENERATOR_URL is required")
	case len(cfg.admins) == 0:
		return config{}, errors.New("ADMIN_USER_IDS must list at least one Clerk user ID")
	}

	u, err := url.Parse(cfg.generatorURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return config{}, fmt.Errorf("GENERATOR_URL must be an absolute http(s) URL, got %q", cfg.generatorURL)
	}
	return cfg, nil
}
