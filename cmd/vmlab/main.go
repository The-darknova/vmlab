package main

import (
	"context"
	"fmt"
	"os"

	"vmlab/internal/cli"
	"vmlab/internal/libvirt"
)

var version = "dev"

func main() {
	cmd := cli.NewRootCmd(cli.Options{
		Out:     os.Stdout,
		ErrOut:  os.Stderr,
		Version: version,
		ClientFactory: func(ctx context.Context, uri string) (libvirt.Client, error) {
			return libvirt.Connect(ctx, uri)
		},
	})

	if err := cmd.ExecuteContext(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
