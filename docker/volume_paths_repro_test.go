//go:build volumerepro

package docker

import (
	"testing"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyMount "github.com/moby/moby/api/types/mount"
)

// Preserving a named volume already in Binds must not add a second mount.
// Run with -tags volumerepro until the drive-letter case is fixed.
func TestPreserveSingleVolumeDestination(t *testing.T) {
	for _, tc := range []struct {
		name        string
		destination string
		bind        string
	}{
		{name: "Linux short", destination: "/app", bind: "data:/app"},
		{name: "Windows short", destination: `C:\AppData`, bind: `data:C:\AppData`},
		{name: "Windows structured", destination: `C:\AppData`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var binds []string
			var mounts []mobyMount.Mount
			if tc.bind != "" {
				binds = []string{tc.bind}
			} else {
				mounts = []mobyMount.Mount{{Type: mobyMount.TypeVolume, Source: "data", Target: tc.destination}}
			}
			points := []mobyContainer.MountPoint{{Type: mobyMount.TypeVolume, Name: "data", Destination: tc.destination, RW: true}}
			gotBinds, gotMounts, err := PreserveVolumeMounts(t.Context(), binds, mounts, points)
			if err != nil {
				t.Fatal(err)
			}
			if len(gotBinds)+len(gotMounts) != 1 {
				t.Fatalf("expected one entry for %q, got binds=%d mounts=%d", tc.destination, len(gotBinds), len(gotMounts))
			}
			if tc.bind != "" {
				if len(gotBinds) != 1 || gotBinds[0] != tc.bind {
					t.Errorf("expected original bind %q, got %v", tc.bind, gotBinds)
				}
			} else if len(gotMounts) != 1 || gotMounts[0].Target != tc.destination || gotMounts[0].Source != "data" {
				t.Errorf("expected original named volume at %q, got %v", tc.destination, gotMounts)
			}
		})
	}
}
