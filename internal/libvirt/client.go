package libvirt

import (
	"context"
	"errors"
	"fmt"
)

// ErrDomainNotFound indicates that the requested libvirt domain does not exist.
var ErrDomainNotFound = errors.New("domain not found")

// ErrDomainAlreadyRunning indicates that an inactive-only operation targeted an active domain.
var ErrDomainAlreadyRunning = errors.New("domain is already running")

// ErrDomainNotRunning indicates that an active-only operation targeted an inactive domain.
var ErrDomainNotRunning = errors.New("domain is not running")

// State represents the operational state of a libvirt domain.
type State string

const (
	StateNoState     State = "nostate"
	StateRunning     State = "running"
	StateBlocked     State = "blocked"
	StatePaused      State = "paused"
	StateShutdown    State = "shutdown"
	StateShutOff     State = "shut off"
	StateCrashed     State = "crashed"
	StatePMSuspended State = "pmsuspended"
	StateUnknown     State = "unknown"
)

// Domain represents a libvirt VM domain enriched with vmlab group metadata.
type Domain struct {
	Name         string   `json:"name"`
	UUID         string   `json:"uuid"`
	State        State    `json:"state"`
	Groups       []string `json:"groups"`
	VCPUs        uint16   `json:"vcpus"`
	MemoryKiB    uint64   `json:"memory_kib"`
	MaxMemoryKiB uint64   `json:"max_memory_kib"`
}

// DomainStats holds instantaneous CPU, memory, and power-state telemetry for a VM.
type DomainStats struct {
	State         State
	VCPUs         uint16
	CPUTimeNs     uint64
	MemoryUsedKiB uint64
	MemoryMaxKiB  uint64
}

// Client abstracts libvirt domain inspection, group metadata, and lifecycle operations.
type Client interface {
	ListDomains(ctx context.Context) ([]Domain, error)
	GetDomain(ctx context.Context, name string) (Domain, error)
	GetDomainStats(ctx context.Context, name string) (DomainStats, error)
	GetDomainIPs(ctx context.Context, name string) ([]string, error)
	SetDomainGroups(ctx context.Context, name string, groups []string) error
	StartDomain(ctx context.Context, name string) error
	ResumeDomain(ctx context.Context, name string) error
	ShutdownDomain(ctx context.Context, name string) error
	DestroyDomain(ctx context.Context, name string) error
	RebootDomain(ctx context.Context, name string) error
	ResetDomain(ctx context.Context, name string) error
	Close() error
}

// FormatUUID formats a 16-byte libvirt UUID into a standard hyphenated RFC 4122 string.
func FormatUUID(raw [16]byte) string {
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		raw[0:4],
		raw[4:6],
		raw[6:8],
		raw[8:10],
		raw[10:16],
	)
}

// MapDomainState converts a numeric libvirt virDomainState value into a State string.
func MapDomainState(state uint8) State {
	switch state {
	case 0:
		return StateNoState
	case 1:
		return StateRunning
	case 2:
		return StateBlocked
	case 3:
		return StatePaused
	case 4:
		return StateShutdown
	case 5:
		return StateShutOff
	case 6:
		return StateCrashed
	case 7:
		return StatePMSuspended
	default:
		return StateUnknown
	}
}
