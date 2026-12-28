package cmd

import (
	"fmt"

	"github.com/dector/oir/internal/catalog"
	"github.com/urfave/cli/v3"
)

// Catalog construction is shared by all registry consumers. Tests substitute
// hermetic HTTP sources without changing the production registry list.
var makeCatalog = catalog.New

func commandCatalog(cmd *cli.Command) (*catalog.Catalog, error) {
	return makeCatalog(catalog.Options{
		Bundled: []catalog.Entry{
			{Key: "android", Spec: "vendor:android", Source: catalog.BundledSource},
			{Key: "flutter", Spec: "vendor:flutter", Source: catalog.BundledSource},
		},
		Warn: func(err error) { fmt.Fprintf(cmd.ErrWriter, "warning: %v; using cached registry\n", err) },
	})
}
