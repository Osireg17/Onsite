package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	adminhandlers "github.com/osiobomighie/onsite/server/cmd/admin/handlers"
	"github.com/osiobomighie/onsite/server/cmd/api/handlers"
)

func main() {
	out := flag.String("o", "", "candidate API spec output file (default: stdout)")
	adminOut := flag.String("admin-o", "", "also write the admin API spec to this file")
	flag.Parse()

	api := handlers.NewAPI(chi.NewRouter(), false)
	handlers.Register(api, handlers.Deps{}, handlers.DefaultGradingLimits)
	writeSpec(api, *out)

	if *adminOut != "" {
		admin := adminhandlers.NewAPI(chi.NewRouter(), false)
		adminhandlers.Register(admin, adminhandlers.Deps{}, nil)
		writeSpec(admin, *adminOut)
	}
}

// writeSpec renders api's OpenAPI document to path, or to stdout when path is
// empty, and exits non-zero on failure so `make generate` stops.
func writeSpec(api huma.API, path string) {
	spec, err := api.OpenAPI().DowngradeYAML()
	if err != nil {
		fmt.Fprintln(os.Stderr, "openapi: rendering spec:", err)
		os.Exit(1)
	}

	if path == "" {
		_, _ = os.Stdout.Write(spec)
		return
	}
	if err := os.WriteFile(path, spec, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "openapi: writing spec:", err)
		os.Exit(1)
	}
}
