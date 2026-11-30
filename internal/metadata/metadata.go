package metadata

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const (
	// NamespaceURI is the XML namespace URI for vmlab domain metadata.
	NamespaceURI = "https://the-darknova.github.io/vmlab/xmlns/v1"
	// Prefix is the XML namespace prefix used when registering vmlab metadata in libvirt.
	Prefix = "vmlab"
)

var groupNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

// Metadata represents vmlab's per-domain XML metadata stored in libvirt.
type Metadata struct {
	XMLName xml.Name `xml:"meta"`
	Groups  []string `xml:"groups>group"`
}

// ValidateGroupName checks that name is a valid vmlab group identifier.
func ValidateGroupName(name string) error {
	if !groupNamePattern.MatchString(name) {
		return fmt.Errorf("invalid group name %q: must be 1-64 chars matching ^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$", name)
	}
	return nil
}

// Parse unmarshals vmlab XML domain metadata and normalizes its groups.
func Parse(raw string) (Metadata, error) {
	if strings.TrimSpace(raw) == "" {
		return Metadata{Groups: []string{}}, nil
	}

	var m Metadata
	if err := xml.Unmarshal([]byte(raw), &m); err != nil {
		return Metadata{}, fmt.Errorf("parse vmlab metadata XML: %w", err)
	}
	if m.XMLName.Space != "" && m.XMLName.Space != NamespaceURI {
		return Metadata{}, fmt.Errorf("unexpected metadata namespace %q (want %q)", m.XMLName.Space, NamespaceURI)
	}
	m.Groups = normalizeGroups(m.Groups)
	return m, nil
}

// Marshal serializes Metadata into indented XML with deduplicated, sorted groups.
func (m Metadata) Marshal() (string, error) {
	normalized := struct {
		XMLName xml.Name `xml:"https://the-darknova.github.io/vmlab/xmlns/v1 meta"`
		Groups  []string `xml:"groups>group"`
	}{
		Groups: normalizeGroups(m.Groups),
	}
	out, err := xml.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal vmlab metadata XML: %w", err)
	}
	return string(out), nil
}

// HasGroup reports whether the metadata includes the named group.
func (m Metadata) HasGroup(name string) bool {
	return slices.Contains(m.Groups, name)
}

// AddGroup validates and inserts name into Groups, preserving sorted order.
func (m *Metadata) AddGroup(name string) error {
	if err := ValidateGroupName(name); err != nil {
		return err
	}
	if !m.HasGroup(name) {
		m.Groups = append(m.Groups, name)
	}
	m.Groups = normalizeGroups(m.Groups)
	return nil
}

// RemoveGroup deletes name from Groups and reports whether it was present.
func (m *Metadata) RemoveGroup(name string) bool {
	idx := slices.Index(m.Groups, name)
	if idx < 0 {
		return false
	}
	m.Groups = slices.Delete(m.Groups, idx, idx+1)
	m.Groups = normalizeGroups(m.Groups)
	return true
}

func normalizeGroups(groups []string) []string {
	if len(groups) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(groups))
	out := make([]string, 0, len(groups))
	for _, g := range groups {
		trimmed := strings.TrimSpace(g)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	sort.Strings(out)
	return out
}
