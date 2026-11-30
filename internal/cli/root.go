package cli

import (
	"context"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"vmlab/internal/config"
	"vmlab/internal/libvirt"
)

const defaultPollInterval = 500 * time.Millisecond

// ClientFactory connects to libvirt for the given URI.
type ClientFactory func(ctx context.Context, uri string) (libvirt.Client, error)

// ProbeFunc measures TCP reachability latency to addr within timeout.
type ProbeFunc func(ctx context.Context, addr string, timeout time.Duration) (time.Duration, error)

// SSHRunner invokes the external ssh command with resolved arguments.
type SSHRunner func(ctx context.Context, args []string) error

// Options configures the root vmlab command and its subcommands.
type Options struct {
	Out           io.Writer
	ErrOut        io.Writer
	ClientFactory ClientFactory
	Version       string
	PollInterval  time.Duration
	ProbeFunc     ProbeFunc
	SSHRunner     SSHRunner
}

type rootState struct {
	uriFlag string
	jsonOut bool
	opts    Options
}

func (s *rootState) resolvedURI() string {
	return config.ResolveURI(s.uriFlag, os.Getenv)
}

func (s *rootState) pollInterval() time.Duration {
	if s.opts.PollInterval > 0 {
		return s.opts.PollInterval
	}
	return defaultPollInterval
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
		Use:   "vmlab",
		Short: "Group and manage KVM/QEMU libvirt virtual machines",
		Long: `vmlab groups and manages KVM/QEMU libvirt virtual machines configured in virt-manager without altering VM hardware configuration.

Group memberships are stored in libvirt domain XML metadata under namespace
https://the-darknova.github.io/vmlab/xmlns/v1, keeping full compatibility with virt-manager and virsh.`,
		Example: `  # List all VMs and their groups
  vmlab ls

  # Add VMs to a group and check its status
  vmlab group add lab debian13 kali
  vmlab status lab

  # Start, restart, or stop all VMs in a group or an individual VM
  vmlab start lab
  vmlab stop lab --wait
  vmlab start debian13
  vmlab stop --ungrouped

  # Inspect parallel CPU, memory, IPs, and reachability
  vmlab top lab

  # Connect to a running VM over SSH
  vmlab ssh kali@ncortex-kali

  # List all groups and member counts
  vmlab group ls

  # Emit machine-readable JSON
  vmlab ls --json`,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.SetOut(opts.Out)
	cmd.SetErr(opts.ErrOut)
	cmd.SetUsageTemplate(usageTemplate)

	cmd.PersistentFlags().StringVar(&state.uriFlag, "uri", "", "libvirt connection URI (default: VMLAB_URI, LIBVIRT_DEFAULT_URI, or qemu:///system)")
	cmd.PersistentFlags().BoolVar(&state.jsonOut, "json", false, "output results as JSON")

	cmd.AddGroup(&cobra.Group{ID: "core", Title: "Core Commands:"})

	cmd.AddCommand(
		newGroupCmd(state),
		newLsCmd(state),
		newRestartCmd(state),
		newSSHCmd(state),
		newStartCmd(state),
		newStatusCmd(state),
		newStopCmd(state),
		newTopCmd(state),
		newVersionCmd(state),
	)

	return cmd
}

const usageTemplate = `Usage:{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [command]{{end}}{{if gt (len .Aliases) 0}}

Aliases:
  {{.NameAndAliases}}{{end}}{{if .HasAvailableSubCommands}}{{$cmds := .Commands}}{{if eq (len .Groups) 0}}

Available Commands:{{range $cmds}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{else}}{{range $group := .Groups}}

{{.Title}}{{range $cmds}}{{if (and (eq .GroupID $group.ID) (or .IsAvailableCommand (eq .Name "help")))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{end}}{{if not .AllChildCommandsHaveGroup}}

Additional Commands:{{range $cmds}}{{if (and (eq .GroupID "") (or .IsAvailableCommand (eq .Name "help")))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

Flags:
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

Global Flags:
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasHelpSubCommands}}

Additional help topics:{{range .Commands}}{{if .IsAdditionalHelpTopicCommand}}
  {{rpad .CommandPath .CommandPathPadding}} {{.Short}}{{end}}{{end}}{{end}}{{if not .HasParent}}

Connection URI precedence:
  1. --uri flag
  2. VMLAB_URI environment variable
  3. LIBVIRT_DEFAULT_URI environment variable
  4. qemu:///system (default){{end}}{{if .HasExample}}

Examples:
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}

Use "{{.CommandPath}} [command] --help" for more information about a command.{{end}}
`
