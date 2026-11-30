package metadata

import (
	"slices"
	"strings"
	"testing"
)

func TestValidateGroupName(t *testing.T) {
	t.Parallel()

	valid := []string{
		"a",
		"ncortex",
		"lab-01",
		"k8s.cluster_1",
		strings.Repeat("a", 64),
	}
	for _, name := range valid {
		if err := ValidateGroupName(name); err != nil {
			t.Errorf("ValidateGroupName(%q) unexpected error: %v", name, err)
		}
	}

	invalid := []string{
		"",
		"-leading-dash",
		".leading-dot",
		"_leading-underscore",
		"has space",
		"has/slash",
		strings.Repeat("a", 65),
	}
	for _, name := range invalid {
		if err := ValidateGroupName(name); err == nil {
			t.Errorf("ValidateGroupName(%q) expected error, got nil", name)
		}
	}
}

func TestParseAndMarshal(t *testing.T) {
	t.Parallel()

	t.Run("empty input returns empty metadata", func(t *testing.T) {
		t.Parallel()
		m, err := Parse("   \n\t ")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(m.Groups) != 0 {
			t.Fatalf("got groups %v, want empty", m.Groups)
		}
	})

	t.Run("parse trims, deduplicates, and sorts groups", func(t *testing.T) {
		t.Parallel()
		raw := `<meta xmlns="https://the-darknova.github.io/vmlab/xmlns/v1"><groups><group> zebra </group><group>alpha</group><group>zebra</group><group></group></groups></meta>`
		m, err := Parse(raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []string{"alpha", "zebra"}
		if !slices.Equal(m.Groups, want) {
			t.Fatalf("got %v, want %v", m.Groups, want)
		}
	})

	t.Run("parse accepts libvirt prefixed namespace form", func(t *testing.T) {
		t.Parallel()
		raw := `<meta xmlns:vmlab="https://the-darknova.github.io/vmlab/xmlns/v1"><groups><group>vmlab-e2e-test</group></groups></meta>`
		m, err := Parse(raw)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := []string{"vmlab-e2e-test"}
		if !slices.Equal(m.Groups, want) {
			t.Fatalf("got %v, want %v", m.Groups, want)
		}
	})

	t.Run("round-trip marshal and parse", func(t *testing.T) {
		t.Parallel()
		orig := Metadata{Groups: []string{"beta", "alpha", "beta"}}
		encoded, err := orig.Marshal()
		if err != nil {
			t.Fatalf("Marshal() error: %v", err)
		}
		if !strings.Contains(encoded, NamespaceURI) {
			t.Fatalf("encoded XML missing namespace %q:\n%s", NamespaceURI, encoded)
		}
		decoded, err := Parse(encoded)
		if err != nil {
			t.Fatalf("Parse() error: %v", err)
		}
		want := []string{"alpha", "beta"}
		if !slices.Equal(decoded.Groups, want) {
			t.Fatalf("got %v, want %v", decoded.Groups, want)
		}
	})

	t.Run("invalid XML returns error", func(t *testing.T) {
		t.Parallel()
		if _, err := Parse("<meta><unclosed>"); err == nil {
			t.Fatal("expected error for malformed XML, got nil")
		}
	})
}

func TestAddRemoveHasGroup(t *testing.T) {
	t.Parallel()

	var m Metadata
	if err := m.AddGroup("zeta"); err != nil {
		t.Fatalf("AddGroup(zeta) error: %v", err)
	}
	if err := m.AddGroup("alpha"); err != nil {
		t.Fatalf("AddGroup(alpha) error: %v", err)
	}
	if err := m.AddGroup("alpha"); err != nil {
		t.Fatalf("AddGroup(alpha) duplicate error: %v", err)
	}
	if err := m.AddGroup("-bad"); err == nil {
		t.Fatal("expected validation error for -bad")
	}

	if !slices.Equal(m.Groups, []string{"alpha", "zeta"}) {
		t.Fatalf("got %v, want [alpha zeta]", m.Groups)
	}
	if !m.HasGroup("alpha") || m.HasGroup("missing") {
		t.Fatalf("HasGroup returned unexpected result for %v", m.Groups)
	}

	if removed := m.RemoveGroup("missing"); removed {
		t.Fatal("RemoveGroup(missing) = true, want false")
	}
	if removed := m.RemoveGroup("alpha"); !removed {
		t.Fatal("RemoveGroup(alpha) = false, want true")
	}
	if !slices.Equal(m.Groups, []string{"zeta"}) {
		t.Fatalf("got %v, want [zeta]", m.Groups)
	}
}
