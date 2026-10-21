package bootstrap

import (
	"os/exec"
	"strings"
	"testing"
)

// TestCoreDependencyRule fails when the inner layers reach outward. The
// domain knows nothing but the standard library, the ports know the domain,
// and the application core knows the domain, the ports and the stdlib-only
// logging utility. No framework, no driver, no adapter, no composition root.
func TestCoreDependencyRule(t *testing.T) {
	const module = "my-gotion/internal/"
	packages := []struct {
		path      string
		forbidden []string
	}{
		{
			path: module + "domain",
			forbidden: []string{
				module,
			},
		},
		{
			path: module + "ports",
			forbidden: []string{
				module + "app",
				module + "bootstrap",
				module + "logging",
				module + "adapters",
			},
		},
		{
			path: module + "app",
			forbidden: []string{
				module + "adapters",
				module + "bootstrap",
				"github.com/egoist/mygo",
				"modernc.org/sqlite",
				"net/http",
			},
		},
	}

	out, err := exec.Command(
		"go", "list", "-f", `{{.ImportPath}} {{join .Imports " "}}`,
		module+"domain", module+"ports", module+"app",
	).Output()
	if err != nil {
		t.Fatalf("go list failed: %v", err)
	}

	seen := make(map[string]bool, len(packages))
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		seen[fields[0]] = true
		for _, rule := range packages {
			if fields[0] != rule.path {
				continue
			}
			for _, imported := range fields[1:] {
				for _, forbidden := range rule.forbidden {
					if forbidden == module || imported == forbidden || strings.HasPrefix(imported, forbidden) {
						// The domain may use its own sibling files only: an
						// import of any other my-gotion package breaks it.
						if forbidden == module && strings.HasPrefix(imported, module) {
							t.Errorf("%s imports %s: the domain must be standard library only", fields[0], imported)
							continue
						}
						if forbidden != module {
							t.Errorf("%s imports %s: forbidden by the dependency rule", fields[0], imported)
						}
					}
				}
			}
		}
	}
	for _, rule := range packages {
		if !seen[rule.path] {
			t.Errorf("go list reported no imports for %s", rule.path)
		}
	}
}
