package libvirt

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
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

		dom, err := c.buildDomain(raw)
		if err != nil {
			return nil, err
		}
		domains = append(domains, dom)
	}

	sort.Slice(domains, func(i, j int) bool {
		return domains[i].Name < domains[j].Name
	})

	return domains, nil
}

// GetDomain looks up a single domain by name and loads its info and vmlab groups.
func (c *RPCClient) GetDomain(ctx context.Context, name string) (Domain, error) {
	raw, err := c.lookupRawDomain(ctx, name)
	if err != nil {
		return Domain{}, err
	}

	return c.buildDomain(raw)
}

// SetDomainGroups replaces the vmlab group metadata on the named domain.
// Passing an empty groups slice removes the vmlab metadata element.
func (c *RPCClient) SetDomainGroups(ctx context.Context, name string, groups []string) error {
	for _, g := range groups {
		if err := metadata.ValidateGroupName(g); err != nil {
			return err
		}
	}

	raw, err := c.lookupRawDomain(ctx, name)
	if err != nil {
		return err
	}

	active, err := c.conn.DomainIsActive(raw)
	if err != nil {
		return fmt.Errorf("check active state for domain %q: %w", name, err)
	}

	flags := golibvirt.DomainAffectConfig
	if active == 1 {
		flags = golibvirt.DomainAffectConfig | golibvirt.DomainAffectLive
	}

	if len(groups) == 0 {
		err = c.conn.DomainSetMetadata(
			raw,
			int32(golibvirt.DomainMetadataElement),
			nil,
			nil,
			golibvirt.OptString{metadata.NamespaceURI},
			flags,
		)
		if err != nil && isConfigUnsupportedError(err) && active == 1 {
			err = c.conn.DomainSetMetadata(
				raw,
				int32(golibvirt.DomainMetadataElement),
				nil,
				nil,
				golibvirt.OptString{metadata.NamespaceURI},
				golibvirt.DomainAffectLive,
			)
		}
		if err != nil && !isNoMetadataError(err) {
			return fmt.Errorf("clear metadata for domain %q: %w", name, err)
		}
		return nil
	}

	xmlPayload, err := (metadata.Metadata{Groups: groups}).Marshal()
	if err != nil {
		return fmt.Errorf("marshal metadata for domain %q: %w", name, err)
	}

	err = c.conn.DomainSetMetadata(
		raw,
		int32(golibvirt.DomainMetadataElement),
		golibvirt.OptString{xmlPayload},
		golibvirt.OptString{metadata.Prefix},
		golibvirt.OptString{metadata.NamespaceURI},
		flags,
	)
	if err != nil && isConfigUnsupportedError(err) && active == 1 {
		err = c.conn.DomainSetMetadata(
			raw,
			int32(golibvirt.DomainMetadataElement),
			golibvirt.OptString{xmlPayload},
			golibvirt.OptString{metadata.Prefix},
			golibvirt.OptString{metadata.NamespaceURI},
			golibvirt.DomainAffectLive,
		)
	}
	if err != nil {
		return fmt.Errorf("set metadata for domain %q: %w", name, err)
	}

	return nil
}

// StartDomain boots an inactive domain.
func (c *RPCClient) StartDomain(ctx context.Context, name string) error {
	raw, err := c.lookupRawDomain(ctx, name)
	if err != nil {
		return err
	}
	if err := c.conn.DomainCreate(raw); err != nil {
		if isOperationInvalidError(err) {
			if active, activeErr := c.conn.DomainIsActive(raw); activeErr == nil && active == 1 {
				return fmt.Errorf("%w: %s", ErrDomainAlreadyRunning, name)
			}
		}
		return fmt.Errorf("start domain %q: %w", name, err)
	}
	return nil
}

// ResumeDomain resumes a paused domain.
func (c *RPCClient) ResumeDomain(ctx context.Context, name string) error {
	raw, err := c.lookupRawDomain(ctx, name)
	if err != nil {
		return err
	}
	if err := c.conn.DomainResume(raw); err != nil {
		return c.mapInactiveOperationError(raw, name, "resume", err)
	}
	return nil
}

// ShutdownDomain requests a graceful ACPI/guest-agent shutdown of an active domain.
func (c *RPCClient) ShutdownDomain(ctx context.Context, name string) error {
	raw, err := c.lookupRawDomain(ctx, name)
	if err != nil {
		return err
	}
	if err := c.conn.DomainShutdown(raw); err != nil {
		return c.mapInactiveOperationError(raw, name, "shutdown", err)
	}
	return nil
}

// DestroyDomain immediately forces off an active domain without guest shutdown.
func (c *RPCClient) DestroyDomain(ctx context.Context, name string) error {
	raw, err := c.lookupRawDomain(ctx, name)
	if err != nil {
		return err
	}
	if err := c.conn.DomainDestroy(raw); err != nil {
		return c.mapInactiveOperationError(raw, name, "destroy", err)
	}
	return nil
}

// RebootDomain requests a graceful reboot of an active domain.
func (c *RPCClient) RebootDomain(ctx context.Context, name string) error {
	raw, err := c.lookupRawDomain(ctx, name)
	if err != nil {
		return err
	}
	if err := c.conn.DomainReboot(raw, golibvirt.DomainRebootDefault); err != nil {
		return c.mapInactiveOperationError(raw, name, "reboot", err)
	}
	return nil
}

// ResetDomain immediately resets an active domain without guest shutdown.
func (c *RPCClient) ResetDomain(ctx context.Context, name string) error {
	raw, err := c.lookupRawDomain(ctx, name)
	if err != nil {
		return err
	}
	if err := c.conn.DomainReset(raw, 0); err != nil {
		return c.mapInactiveOperationError(raw, name, "reset", err)
	}
	return nil
}

func (c *RPCClient) mapInactiveOperationError(raw golibvirt.Domain, name, action string, err error) error {
	if isOperationInvalidError(err) {
		if active, activeErr := c.conn.DomainIsActive(raw); activeErr == nil && active == 0 {
			return fmt.Errorf("%w: %s", ErrDomainNotRunning, name)
		}
	}
	return fmt.Errorf("%s domain %q: %w", action, name, err)
}

// GetDomainStats retrieves current vCPU count, cumulative CPU time, and memory usage for name.
func (c *RPCClient) GetDomainStats(ctx context.Context, name string) (DomainStats, error) {
	raw, err := c.lookupRawDomain(ctx, name)
	if err != nil {
		return DomainStats{}, err
	}

	state, maxMem, mem, vcpus, cpuTime, err := c.conn.DomainGetInfo(raw)
	if err != nil {
		return DomainStats{}, fmt.Errorf("get domain info for %q: %w", name, err)
	}

	mappedState := MapDomainState(state)
	var memUsed uint64
	if mappedState != StateShutOff {
		memUsed = mem
		if maxMem > 0 && memUsed > maxMem {
			memUsed = maxMem
		}
		if stats, err := c.conn.DomainMemoryStats(raw, 12, 0); err == nil {
			memUsed = extractUsedMemoryKiB(stats, mem, maxMem)
		}
	}

	return DomainStats{
		State:         mappedState,
		VCPUs:         vcpus,
		CPUTimeNs:     cpuTime,
		MemoryUsedKiB: memUsed,
		MemoryMaxKiB:  maxMem,
	}, nil
}

// GetDomainIPs discovers active domain IP addresses from DHCP leases, guest agent, and ARP sources.
func (c *RPCClient) GetDomainIPs(ctx context.Context, name string) ([]string, error) {
	raw, err := c.lookupRawDomain(ctx, name)
	if err != nil {
		return nil, err
	}

	active, err := c.conn.DomainIsActive(raw)
	if err != nil {
		return nil, fmt.Errorf("check active state for domain %q: %w", name, err)
	}
	if active != 1 {
		return []string{}, nil
	}

	sources := []golibvirt.DomainInterfaceAddressesSource{
		golibvirt.DomainInterfaceAddressesSrcLease,
		golibvirt.DomainInterfaceAddressesSrcAgent,
		golibvirt.DomainInterfaceAddressesSrcArp,
	}

	var allIfaces []golibvirt.DomainInterface
	for _, src := range sources {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ifaces, err := c.conn.DomainInterfaceAddresses(raw, uint32(src), 0)
		if err != nil {
			// Skip sources unsupported by the hypervisor/network or missing guest agent.
			continue
		}
		allIfaces = append(allIfaces, ifaces...)
	}

	return filterAndSortIPs(allIfaces), nil
}

func extractUsedMemoryKiB(stats []golibvirt.DomainMemoryStat, fallbackMem, maxMem uint64) uint64 {
	var (
		hasAvail  bool
		hasUnused bool
		hasRSS    bool
		avail     uint64
		unused    uint64
		rss       uint64
	)

	for _, st := range stats {
		switch golibvirt.DomainMemoryStatTags(st.Tag) {
		case golibvirt.DomainMemoryStatAvailable:
			hasAvail = true
			avail = st.Val
		case golibvirt.DomainMemoryStatUnused:
			hasUnused = true
			unused = st.Val
		case golibvirt.DomainMemoryStatRss:
			hasRSS = true
			rss = st.Val
		}
	}

	var used uint64
	switch {
	case hasAvail && hasUnused && avail >= unused:
		used = avail - unused
	case hasRSS && rss > 0:
		used = rss
	default:
		used = fallbackMem
	}

	if maxMem > 0 && used > maxMem {
		used = maxMem
	}
	return used
}

func filterAndSortIPs(ifaces []golibvirt.DomainInterface) []string {
	seen := make(map[netip.Addr]struct{})
	addrs := make([]netip.Addr, 0)

	for _, iface := range ifaces {
		for _, a := range iface.Addrs {
			ip, err := netip.ParseAddr(a.Addr)
			if err != nil {
				continue
			}
			ip = ip.Unmap()
			if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
				continue
			}
			if _, ok := seen[ip]; ok {
				continue
			}
			seen[ip] = struct{}{}
			addrs = append(addrs, ip)
		}
	}

	sort.Slice(addrs, func(i, j int) bool {
		if addrs[i].Is4() != addrs[j].Is4() {
			return addrs[i].Is4()
		}
		return addrs[i].String() < addrs[j].String()
	})

	out := make([]string, len(addrs))
	for i, ip := range addrs {
		out[i] = ip.String()
	}
	return out
}

func (c *RPCClient) lookupRawDomain(ctx context.Context, name string) (golibvirt.Domain, error) {
	if err := ctx.Err(); err != nil {
		return golibvirt.Domain{}, err
	}
	if c == nil || c.conn == nil {
		return golibvirt.Domain{}, errors.New("libvirt client is not connected")
	}

	raw, err := c.conn.DomainLookupByName(name)
	if err != nil {
		if isNoDomainError(err) {
			return golibvirt.Domain{}, fmt.Errorf("%w: %s", ErrDomainNotFound, name)
		}
		return golibvirt.Domain{}, fmt.Errorf("lookup domain %q: %w", name, err)
	}
	return raw, nil
}

func (c *RPCClient) buildDomain(raw golibvirt.Domain) (Domain, error) {
	state, maxMem, mem, vcpus, _, err := c.conn.DomainGetInfo(raw)
	if err != nil {
		return Domain{}, fmt.Errorf("get domain info for %q: %w", raw.Name, err)
	}

	groups, err := c.readDomainGroups(raw)
	if err != nil {
		return Domain{}, fmt.Errorf("read metadata for domain %q: %w", raw.Name, err)
	}

	return Domain{
		Name:         raw.Name,
		UUID:         FormatUUID(raw.UUID),
		State:        MapDomainState(state),
		Groups:       groups,
		VCPUs:        vcpus,
		MemoryKiB:    mem,
		MaxMemoryKiB: maxMem,
	}, nil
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

func isNoDomainError(err error) bool {
	return hasLibvirtErrorCode(err, uint32(golibvirt.ErrNoDomain))
}

func isOperationInvalidError(err error) bool {
	return hasLibvirtErrorCode(err, uint32(golibvirt.ErrOperationInvalid))
}

func isConfigUnsupportedError(err error) bool {
	return isOperationInvalidError(err) ||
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
