package libvirt

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"time"

	golibvirt "github.com/digitalocean/go-libvirt"
	"github.com/digitalocean/go-libvirt/socket/dialers"

	"vmlab/internal/config"
	"vmlab/internal/metadata"
)

// RPCClient communicates with libvirtd / virtqemud using the pure-Go RPC protocol.
type RPCClient struct {
	conn *golibvirt.Libvirt
}

// Connect resolves the local libvirt UNIX socket for uri, dials, authenticates,
// and opens the libvirt connection.
func Connect(ctx context.Context, uri string) (*RPCClient, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	resolvedURI := config.ResolveURI(uri, os.Getenv)
	sockPath, err := config.ResolveLocalSocket(resolvedURI, os.Getenv, os.Stat)
	if err != nil {
		return nil, err
	}

	dialerOpts := []dialers.LocalOption{dialers.WithSocket(sockPath)}
	if deadline, ok := ctx.Deadline(); ok {
		if timeout := time.Until(deadline); timeout > 0 {
			dialerOpts = append(dialerOpts, dialers.WithLocalTimeout(timeout))
		}
	}

	dialer := dialers.NewLocal(dialerOpts...)
	conn := golibvirt.NewWithDialer(dialer)

	// ConnectToURI handles socket connection, AuthList/AuthPolkit handshake, and ConnectOpen.
	if err := conn.ConnectToURI(golibvirt.ConnectURI(resolvedURI)); err != nil {
		return nil, fmt.Errorf("connect to libvirt (%s via %s): %w", resolvedURI, sockPath, err)
	}

	return &RPCClient{conn: conn}, nil
}

// ListDomains returns all active and inactive domains sorted ascending by Name.
func (c *RPCClient) ListDomains(ctx context.Context) ([]Domain, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c == nil || c.conn == nil {
		return nil, errors.New("libvirt client is not connected")
	}

	flags := golibvirt.ConnectListDomainsActive | golibvirt.ConnectListDomainsInactive
	rawDomains, _, err := c.conn.ConnectListAllDomains(1, flags)
	if err != nil {
		return nil, fmt.Errorf("list libvirt domains: %w", err)
	}

	domains := make([]Domain, 0, len(rawDomains))
	for _, raw := range rawDomains {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		state, maxMem, mem, vcpus, _, err := c.conn.DomainGetInfo(raw)
		if err != nil {
			return nil, fmt.Errorf("get domain info for %q: %w", raw.Name, err)
		}

		groups, err := c.readDomainGroups(raw)
		if err != nil {
			return nil, fmt.Errorf("read metadata for domain %q: %w", raw.Name, err)
		}

		domains = append(domains, Domain{
			Name:         raw.Name,
			UUID:         FormatUUID(raw.UUID),
			State:        MapDomainState(state),
			Groups:       groups,
			VCPUs:        vcpus,
			MemoryKiB:    mem,
			MaxMemoryKiB: maxMem,
		})
	}

	sort.Slice(domains, func(i, j int) bool {
		return domains[i].Name < domains[j].Name
	})

	return domains, nil
}

func (c *RPCClient) readDomainGroups(dom golibvirt.Domain) ([]string, error) {
	rawXML, err := c.conn.DomainGetMetadata(
		dom,
		int32(golibvirt.DomainMetadataElement),
		golibvirt.OptString{metadata.NamespaceURI},
		golibvirt.DomainAffectConfig,
	)
	if err != nil && isConfigUnsupportedError(err) {
		rawXML, err = c.conn.DomainGetMetadata(
			dom,
			int32(golibvirt.DomainMetadataElement),
			golibvirt.OptString{metadata.NamespaceURI},
			golibvirt.DomainAffectCurrent,
		)
	}
	if err != nil {
		if isNoMetadataError(err) {
			return []string{}, nil
		}
		return nil, err
	}

	parsed, err := metadata.Parse(rawXML)
	if err != nil {
		return nil, err
	}
	if parsed.Groups == nil {
		return []string{}, nil
	}
	return parsed.Groups, nil
}

// Close closes the libvirt RPC connection and underlying socket.
func (c *RPCClient) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	err := c.conn.Disconnect()
	c.conn = nil
	return err
}

func isNoMetadataError(err error) bool {
	return hasLibvirtErrorCode(err, uint32(golibvirt.ErrNoDomainMetadata))
}

func isConfigUnsupportedError(err error) bool {
	return hasLibvirtErrorCode(err, uint32(golibvirt.ErrOperationInvalid)) ||
		hasLibvirtErrorCode(err, uint32(golibvirt.ErrConfigUnsupported))
}

func hasLibvirtErrorCode(err error, code uint32) bool {
	if err == nil {
		return false
	}
	var lvErr golibvirt.Error
	if errors.As(err, &lvErr) {
		return lvErr.Code == code
	}
	return false
}
