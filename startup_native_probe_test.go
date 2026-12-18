//go:build startup_native_probe

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"my-gotion/internal/ports"
)

// TestMain supports an isolated native lifecycle check without touching user settings.
// Build with go test -c -tags startup_native_probe, then set MYGOTION_NATIVE_PROBE
// to a temporary directory; MYGOTION_NATIVE_PROBE_MODE=missing exercises recovery.
func TestMain(m *testing.M) {
	root := os.Getenv("MYGOTION_NATIVE_PROBE")
	if root == "" {
		os.Exit(m.Run())
	}
	path := filepath.Join(root, "workspace")
	if os.Getenv("MYGOTION_NATIVE_PROBE_MODE") == "missing" {
		path = filepath.Join(root, "unavailable")
	} else if err := os.MkdirAll(filepath.Join(path, "pages"), 0700); err != nil {
		panic(err)
	}
	registry := &startupRegistryFixture{reg: ports.WorkspaceRegistry{ActiveID: "probe", Items: []ports.WorkspaceEntry{{ID: "probe", Path: path}}}}
	choose := func(problem error) (string, error) {
		fmt.Println("NATIVE_RECOVERY_REQUESTED")
		// A manual click must never let a probe initialize a real user directory.
		_, err := chooseStartupDirectory(problem)
		if err != nil {
			return "", err
		}
		return "", errStartupCanceled
	}
	if err := runApplication(registry, choose); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if registry.backups != 0 || registry.reg.Items[0].Path != path {
		panic("native probe changed workspace registry")
	}
	fmt.Println("NATIVE_PROBE_EXITED_CLEANLY")
}
