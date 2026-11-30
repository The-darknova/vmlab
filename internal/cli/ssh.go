package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"vmlab/internal/libvirt"
)

const defaultSSHPort = 22

type sshTargetReport struct {
	VM      string   `json:"vm"`
	IP      string   `json:"ip"`
	IPs     []string `json:"ips"`
	User    string   `json:"user,omitempty"`
	Port    int      `json:"port"`
	Command []string `json:"command"`
}

func defaultSSHRunner(ctx context.Context, args []string) error {
	sshBin, err := exec.LookPath("ssh")
	if err != nil {
		return fmt.Errorf("find ssh client: %w", err)
	}
	proc := exec.CommandContext(ctx, sshBin, args...)
	proc.Stdin = os.Stdin
	proc.Stdout = os.Stdout
	proc.Stderr = os.Stderr
	return proc.Run()
}

func (s *rootState) sshRunner() SSHRunner {
	if s.opts.SSHRunner != nil {
		return s.opts.SSHRunner
	}
	return defaultSSHRunner
}

func newSSHCmd(state *rootState) *cobra.Command {
	var (
		userFlag string
		port     int
		identity string
		printIP  bool
	)

	cmd := &cobra.Command{
		Use:     "ssh [user@]<vm> [-- <ssh-args>...]",
		GroupID: "core",
		Short:   "Open an SSH session to a VM using its discovered IP",
		Long: `Resolve a running virtual machine's primary IP address from libvirt (via DHCP
leases, QEMU guest agent, or host ARP) and launch an interactive OpenSSH client
session.

Pass arguments or remote commands after "--" to forward them directly to ssh.
Use --print-ip or --json to resolve the target IP and command without launching
an SSH process.`,
		Example: `  # Open an interactive SSH session using the VM's primary IP
  vmlab ssh ncortex-kali

  # Specify an SSH username via user@vm syntax or -l/--user
  vmlab ssh kali@ncortex-kali
  vmlab ssh ncortex-kali -l kali

  # Forward custom port, identity file, or remote command
  vmlab ssh ncortex-kali -p 2222 -i ~/.ssh/id_lab -- uname -a

  # Print only the resolved primary IP address
  vmlab ssh ncortex-kali --print-ip

  # Emit structured JSON target metadata and command
  vmlab ssh kali@ncortex-kali --json`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			vmName, user, err := parseSSHTarget(args[0], userFlag)
			if err != nil {
				return err
			}
			if port < 1 || port > 65535 {
				return errors.New("--port must be between 1 and 65535")
			}

			ctx := cmd.Context()
			client, err := openClient(ctx, state)
			if err != nil {
				return err
			}

			dom, err := client.GetDomain(ctx, vmName)
			if err != nil {
				_ = client.Close()
				return err
			}
			if dom.State != libvirt.StateRunning {
				_ = client.Close()
				return fmt.Errorf("VM %q is not running (state: %s); start it first", dom.Name, dom.State)
			}

			ips, err := client.GetDomainIPs(ctx, dom.Name)
			// Close the libvirt socket before exec'ing an interactive SSH session.
			_ = client.Close()
			if err != nil {
				return err
			}
			if len(ips) == 0 {
				return fmt.Errorf("no IP address found for VM %q (ensure DHCP lease, qemu-guest-agent, or ARP entry is available)", dom.Name)
			}

			ip := ips[0]
			sshArgs := make([]string, 0, len(args)+4)
			if cmd.Flags().Changed("port") {
				sshArgs = append(sshArgs, "-p", strconv.Itoa(port))
			}
			if identity != "" {
				sshArgs = append(sshArgs, "-i", identity)
			}

			dest := ip
			if user != "" {
				dest = user + "@" + ip
			}
			sshArgs = append(sshArgs, dest)
			sshArgs = append(sshArgs, args[1:]...)

			if state.jsonOut {
				return writeJSON(state.opts.Out, sshTargetReport{
					VM:      dom.Name,
					IP:      ip,
					IPs:     ips,
					User:    user,
					Port:    port,
					Command: append([]string{"ssh"}, sshArgs...),
				})
			}

			if printIP {
				_, err := fmt.Fprintln(state.opts.Out, ip)
				return err
			}

			return state.sshRunner()(ctx, sshArgs)
		},
	}

	cmd.Flags().StringVarP(&userFlag, "user", "l", "", "SSH login username (cannot be combined with user@vm)")
	cmd.Flags().IntVarP(&port, "port", "p", defaultSSHPort, "SSH port on the target VM")
	cmd.Flags().StringVarP(&identity, "identity", "i", "", "path to SSH private key identity file")
	cmd.Flags().BoolVar(&printIP, "print-ip", false, "print resolved primary IP and exit without launching ssh")
	return cmd
}

func parseSSHTarget(raw, userFlag string) (vmName, user string, err error) {
	if strings.Contains(raw, "@") {
		if userFlag != "" {
			return "", "", errors.New("cannot specify user both in target argument (user@vm) and via --user")
		}
		u, vm, _ := strings.Cut(raw, "@")
		if u == "" || vm == "" {
			return "", "", fmt.Errorf("invalid SSH target %q: expected [user@]<vm>", raw)
		}
		return vm, u, nil
	}
	if raw == "" {
		return "", "", errors.New("VM name cannot be empty")
	}
	return raw, userFlag, nil
}
