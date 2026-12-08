// Command difolio compares two fixed-layout PDF documents and writes a side-by-side semantic diff PDF.
package main

import (
	"context"
	"os"

	"github.com/alberto-cerato/difolio/internal/cli"
)

func main() {
	os.Exit(cli.Run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}
