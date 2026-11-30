package libvirt

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	golibvirt "github.com/digitalocean/go-libvirt"
)

func TestFormatUUID(t *testing.T) {
	t.Parallel()

	raw := [16]byte{
		0x12, 0x34, 0x56, 0x78,
		0x9a, 0xbc,
		0xde, 0xf0,
		0x11, 0x22,
		0x33, 0x44, 0x55, 0x66, 0x77, 0x88,
	}
	want := "12345678-9abc-def0-1122-334455667788"
	if got := FormatUUID(raw); got != want {
		t.Fatalf("FormatUUID() = %q, want %q", got, want)
	}
}

func TestMapDomainState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		code uint8
		want State
	}{
		{0, StateNoState},
		{1, StateRunning},
		{2, StateBlocked},
		{3, StatePaused},
		{4, StateShutdown},
		{5, StateShutOff},
		{6, StateCrashed},
		{7, StatePMSuspended},
		{99, StateUnknown},
	}

	for _, tc := range tests {
		if got := MapDomainState(tc.code); got != tc.want {
			t.Errorf("MapDomainState(%d) = %q, want %q", tc.code, got, tc.want)
		}
	}
}

func TestIsNoMetadataError(t *testing.T) {
	t.Parallel()

	noMeta := golibvirt.Error{
		Code:    uint32(golibvirt.ErrNoDomainMetadata),
		Message: "metadata not found",
	}
	wrapped := fmt.Errorf("domain get metadata: %w", noMeta)
	other := golibvirt.Error{
		Code:    uint32(golibvirt.ErrNoDomain),
		Message: "domain not found",
	}

	if !isNoMetadataError(noMeta) {
		t.Error("isNoMetadataError(noMeta) = false, want true")
	}
	if !isNoMetadataError(wrapped) {
		t.Error("isNoMetadataError(wrapped) = false, want true")
	}
	if isNoMetadataError(other) {
		t.Error("isNoMetadataError(other) = true, want false")
	}
	if isNoMetadataError(errors.New("plain error")) {
		t.Error("isNoMetadataError(plain) = true, want false")
	}
	if isNoMetadataError(nil) {
		t.Error("isNoMetadataError(nil) = true, want false")
	}
}

func TestIsNoDomainError(t *testing.T) {
	t.Parallel()

	noDom := golibvirt.Error{
		Code:    uint32(golibvirt.ErrNoDomain),
		Message: "domain not found",
	}
	wrapped := fmt.Errorf("lookup: %w", noDom)
	other := golibvirt.Error{
		Code:    uint32(golibvirt.ErrNoDomainMetadata),
		Message: "metadata not found",
	}

	if !isNoDomainError(noDom) {
		t.Error("isNoDomainError(noDom) = false, want true")
	}
	if !isNoDomainError(wrapped) {
		t.Error("isNoDomainError(wrapped) = false, want true")
	}
	if isNoDomainError(other) {
		t.Error("isNoDomainError(other) = true, want false")
	}
	if isNoDomainError(errors.New("plain error")) {
		t.Error("isNoDomainError(plain) = true, want false")
	}
	if isNoDomainError(nil) {
		t.Error("isNoDomainError(nil) = true, want false")
	}
}

func TestExtractUsedMemoryKiB(t *testing.T) {
	t.Parallel()

	t.Run("prefers available minus unused", func(t *testing.T) {
		t.Parallel()
		stats := []golibvirt.DomainMemoryStat{
			{Tag: int32(golibvirt.DomainMemoryStatAvailable), Val: 4000000},
			{Tag: int32(golibvirt.DomainMemoryStatUnused), Val: 1500000},
			{Tag: int32(golibvirt.DomainMemoryStatRss), Val: 3000000},
		}
		if got := extractUsedMemoryKiB(stats, 4194304, 4194304); got != 2500000 {
			t.Fatalf("got %d, want 2500000", got)
		}
	})

	t.Run("falls back to rss when unused/available unavailable", func(t *testing.T) {
		t.Parallel()
		stats := []golibvirt.DomainMemoryStat{
			{Tag: int32(golibvirt.DomainMemoryStatRss), Val: 2048000},
		}
		if got := extractUsedMemoryKiB(stats, 4194304, 4194304); got != 2048000 {
			t.Fatalf("got %d, want 2048000", got)
		}
	})

	t.Run("falls back to DomainGetInfo mem when stats empty", func(t *testing.T) {
		t.Parallel()
		if got := extractUsedMemoryKiB(nil, 4194304, 8388608); got != 4194304 {
			t.Fatalf("got %d, want 4194304", got)
		}
	})

	t.Run("clamps to maxMem", func(t *testing.T) {
		t.Parallel()
		stats := []golibvirt.DomainMemoryStat{
			{Tag: int32(golibvirt.DomainMemoryStatRss), Val: 9999999},
		}
		if got := extractUsedMemoryKiB(stats, 4194304, 4194304); got != 4194304 {
			t.Fatalf("got %d, want 4194304", got)
		}
	})
}

func TestFilterAndSortIPs(t *testing.T) {
	t.Parallel()

	ifaces := []golibvirt.DomainInterface{
		{
			Name: "lo",
			Addrs: []golibvirt.DomainIPAddr{
				{Addr: "127.0.0.1", Prefix: 8},
				{Addr: "::1", Prefix: 128},
			},
		},
		{
			Name: "eth0",
			Addrs: []golibvirt.DomainIPAddr{
				{Addr: "fe80::1", Prefix: 64},
				{Addr: "169.254.10.2", Prefix: 16},
				{Addr: "fd00::10", Prefix: 64},
				{Addr: "192.168.122.42", Prefix: 24},
				{Addr: "0.0.0.0", Prefix: 0},
				{Addr: "not-an-ip", Prefix: 0},
			},
		},
		{
			Name: "eth0-dup",
			Addrs: []golibvirt.DomainIPAddr{
				{Addr: "192.168.122.42", Prefix: 24},
				{Addr: "10.0.0.5", Prefix: 24},
			},
		},
	}

	got := filterAndSortIPs(ifaces)
	want := []string{"10.0.0.5", "192.168.122.42", "fd00::10"}
	if !slices.Equal(got, want) {
		t.Fatalf("filterAndSortIPs() = %v, want %v", got, want)
	}
}

func TestIsOperationInvalidError(t *testing.T) {
	t.Parallel()

	opInvalid := golibvirt.Error{
		Code:    uint32(golibvirt.ErrOperationInvalid),
		Message: "Requested operation is not valid: domain is already running",
	}
	wrapped := fmt.Errorf("domain create: %w", opInvalid)
	other := golibvirt.Error{
		Code:    uint32(golibvirt.ErrNoDomain),
		Message: "domain not found",
	}

	if !isOperationInvalidError(opInvalid) {
		t.Error("isOperationInvalidError(opInvalid) = false, want true")
	}
	if !isOperationInvalidError(wrapped) {
		t.Error("isOperationInvalidError(wrapped) = false, want true")
	}
	if isOperationInvalidError(other) {
		t.Error("isOperationInvalidError(other) = true, want false")
	}
	if isOperationInvalidError(errors.New("plain error")) {
		t.Error("isOperationInvalidError(plain) = true, want false")
	}
	if isOperationInvalidError(nil) {
		t.Error("isOperationInvalidError(nil) = true, want false")
	}
}
