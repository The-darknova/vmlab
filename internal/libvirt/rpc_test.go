package libvirt

import (
	"errors"
	"fmt"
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
