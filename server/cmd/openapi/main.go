package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/go-chi/chi/v5"
	"github.com/osiobomighie/onsite/server/cmd/api/handlers"
)

func main() {
	out := flag.String("o", "", "output file (default: stdout)")
	flag.Parse()

	api := handlers.NewAPI(chi.NewRouter(), false)
	handlers.Register(api, handlers.Deps{})

	spec, err := api.OpenAPI().DowngradeYAML()
	if err != nil {
		fmt.Fprintln(os.Stderr, "openapi: rendering spec:", err)
		os.Exit(1)
	}

	if *out == "" {
		_, _ = os.Stdout.Write(spec)
		return
	}
	if err := os.WriteFile(*out, spec, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "openapi: writing spec:", err)
		os.Exit(1)
	}
}
