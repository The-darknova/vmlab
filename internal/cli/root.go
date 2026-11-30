package cli

import (
	"context"
	"io"
	"os"

	"github.com/spf13/cobra"

	"vmlab/internal/config"
	"vmlab/internal/libvirt"
)

// ClientFactory connects to libvirt for the given URI.
type ClientFactory func(ctx context.Context, uri string) (libvirt.Client, error)

// Options configures the root vmlab command and its subcommands.
type Options struct {
	Out           io.Writer
	ErrOut        io.Writer
	ClientFactory ClientFactory
	Version       string
}

type rootState struct {
	uriFlag string
	jsonOut bool
	opts    Options
}

func (s *rootState) resolvedURI() string {
	return config.ResolveURI(s.uriFlag, os.Getenv)
}

// NewRootCmd constructs the root vmlab Cobra command.
func NewRootCmd(opts Options) *cobra.Command {
	if opts.Out == nil {
		opts.Out = os.Stdout
	}
	if opts.ErrOut == nil {
		opts.ErrOut = os.Stderr
	}
	if opts.Version == "" {
		opts.Version = "dev"
	}

	state := &rootState{opts: opts}

	cmd := &cobra.Command{
		Use:           "vmlab",
		Short:         "Group and manage KVM/QEMU libvirt virtual machines",
		Long:          "vmlab groups and manages KVM/QEMU libvirt virtual machines configured in virt-manager.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.SetOut(opts.Out)
	cmd.SetErr(opts.ErrOut)

	cmd.PersistentFlags().StringVar(&state.uriFlag, "uri", "", "libvirt connection URI (default: VMLAB_URI, LIBVIRT_DEFAULT_URI, or qemu:///system)")
	cmd.PersistentFlags().BoolVar(&state.jsonOut, "json", false, "output results as JSON")

	cmd.AddCommand(
		newGroupCmd(state),
		newLsCmd(state),
		newVersionCmd(state),
	)

	return cmd
}
