package docker

import (
	"testing"

	"github.com/go-openapi/testify/v2/require"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyMount "github.com/moby/moby/api/types/mount"
)

func TestMountForDestination(t *testing.T) {
	tests := []struct {
		name       string
		dest       string
		target     string
		wantType   mobyMount.Type
		wantSource string
		wantTarget string
		mounts     []mobyContainer.MountPoint
		wantNil    bool
		wantRO     bool
	}{
		{
			name: "returns bind mount",
			mounts: []mobyContainer.MountPoint{
				{Type: mobyMount.TypeBind, Source: "/host/backups", Destination: "/backups", RW: true},
			},
			dest:       "/backups",
			target:     "/volume",
			wantType:   mobyMount.TypeBind,
			wantSource: "/host/backups",
			wantTarget: "/volume",
		},
		{
			name: "returns named volume mount",
			mounts: []mobyContainer.MountPoint{
				{Type: mobyMount.TypeVolume, Name: "arcane-backups", Destination: "/backups"},
			},
			dest:       "/backups",
			target:     "/restores",
			wantType:   mobyMount.TypeVolume,
			wantSource: "arcane-backups",
			wantTarget: "/restores",
			wantRO:     true,
		},
		{
			name: "defaults target to destination",
			mounts: []mobyContainer.MountPoint{
				{Type: mobyMount.TypeBind, Source: "/host/backups", Destination: "/backups", RW: true},
			},
			dest:       "/backups",
			wantType:   mobyMount.TypeBind,
			wantSource: "/host/backups",
			wantTarget: "/backups",
		},
		{
			name: "ignores unsupported mount types",
			mounts: []mobyContainer.MountPoint{
				{Type: mobyMount.TypeTmpfs, Destination: "/backups"},
			},
			dest:    "/backups",
			wantNil: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MountForDestination(tt.mounts, tt.dest, tt.target)
			if tt.wantNil {
				require.Nil(t, got)
				return
			}

			require.NotNil(t, got)
			require.Equal(t, tt.wantType, got.Type)
			require.Equal(t, tt.wantSource, got.Source)
			require.Equal(t, tt.wantTarget, got.Target)
			require.Equal(t, tt.wantRO, got.ReadOnly)
		})
	}
}

func TestMountForSubpath(t *testing.T) {
	hostBind := mobyContainer.MountPoint{
		Type:        mobyMount.TypeBind,
		Source:      "/host/projects-root",
		Destination: "/app/data",
		RW:          true,
	}
	namedVolume := mobyContainer.MountPoint{
		Type:        mobyMount.TypeVolume,
		Name:        "arcane-dev-data",
		Destination: "/app/data",
		RW:          true,
	}
	nestedBind := mobyContainer.MountPoint{
		Type:        mobyMount.TypeBind,
		Source:      "/host/projects-only",
		Destination: "/app/data/projects",
		RW:          true,
	}
	readOnlyVolume := mobyContainer.MountPoint{
		Type:        mobyMount.TypeVolume,
		Name:        "ro-vol",
		Destination: "/app/data",
	}
	tmpfsMount := mobyContainer.MountPoint{Type: mobyMount.TypeTmpfs, Destination: "/app/data"}

	t.Run("bind mount with subpath joins host source", func(t *testing.T) {
		got := MountForSubpath([]mobyContainer.MountPoint{hostBind}, "/app/data/projects/foo", "/workspace")
		require.NotNil(t, got)
		require.Equal(t, mobyMount.TypeBind, got.Type)
		require.Equal(t, "/host/projects-root/projects/foo", got.Source)
		require.Equal(t, "/workspace", got.Target)
		require.False(t, got.ReadOnly)
		require.Nil(t, got.VolumeOptions)
	})

	t.Run("named volume with subpath uses VolumeOptions.Subpath", func(t *testing.T) {
		got := MountForSubpath([]mobyContainer.MountPoint{namedVolume}, "/app/data/projects/foo", "/workspace")
		require.NotNil(t, got)
		require.Equal(t, mobyMount.TypeVolume, got.Type)
		require.Equal(t, "arcane-dev-data", got.Source)
		require.Equal(t, "/workspace", got.Target)
		require.NotNil(t, got.VolumeOptions)
		require.Equal(t, "projects/foo", got.VolumeOptions.Subpath)
	})

	t.Run("picks the most-specific matching mount", func(t *testing.T) {
		got := MountForSubpath([]mobyContainer.MountPoint{hostBind, nestedBind}, "/app/data/projects/foo", "/workspace")
		require.NotNil(t, got)
		// nestedBind's destination is more specific, so the relative subpath is "foo"
		require.Equal(t, "/host/projects-only/foo", got.Source)
	})

	t.Run("exact-destination match has no subpath", func(t *testing.T) {
		got := MountForSubpath([]mobyContainer.MountPoint{namedVolume}, "/app/data", "/workspace")
		require.NotNil(t, got)
		require.Equal(t, mobyMount.TypeVolume, got.Type)
		require.Equal(t, "arcane-dev-data", got.Source)
		require.Nil(t, got.VolumeOptions, "exact destination match shouldn't add VolumeOptions")
	})

	t.Run("preserves read-only", func(t *testing.T) {
		got := MountForSubpath([]mobyContainer.MountPoint{readOnlyVolume}, "/app/data/projects/foo", "/workspace")
		require.NotNil(t, got)
		require.True(t, got.ReadOnly)
	})

	t.Run("defaults target to containerPath", func(t *testing.T) {
		got := MountForSubpath([]mobyContainer.MountPoint{hostBind}, "/app/data/projects/foo", "")
		require.NotNil(t, got)
		require.Equal(t, "/app/data/projects/foo", got.Target)
	})

	t.Run("rejects unsupported mount types", func(t *testing.T) {
		require.Nil(t, MountForSubpath([]mobyContainer.MountPoint{tmpfsMount}, "/app/data/projects/foo", "/workspace"))
	})

	t.Run("returns nil when no mount destination is a prefix", func(t *testing.T) {
		require.Nil(t, MountForSubpath([]mobyContainer.MountPoint{hostBind}, "/elsewhere/foo", "/workspace"))
	})

	t.Run("does not match similar-looking destinations", func(t *testing.T) {
		// "/app/datax" must not match "/app/data".
		require.Nil(t, MountForSubpath([]mobyContainer.MountPoint{hostBind}, "/app/datax/foo", "/workspace"))
	})

	t.Run("rejects traversal out of the mount", func(t *testing.T) {
		require.Nil(t, MountForSubpath([]mobyContainer.MountPoint{hostBind}, "/app/data/projects/../../../etc", "/workspace"))
		require.Nil(t, MountForSubpath([]mobyContainer.MountPoint{namedVolume}, "/app/data/../etc", "/workspace"))
	})

	t.Run("cleans containerPath before joining", func(t *testing.T) {
		got := MountForSubpath([]mobyContainer.MountPoint{hostBind}, "/app/data/projects/../other//foo/", "/workspace")
		require.NotNil(t, got)
		require.Equal(t, "/host/projects-root/other/foo", got.Source)
	})

	t.Run("rejects empty containerPath", func(t *testing.T) {
		require.Nil(t, MountForSubpath([]mobyContainer.MountPoint{hostBind}, "", "/workspace"))
	})

	t.Run("rejects bind mount with empty source", func(t *testing.T) {
		bad := mobyContainer.MountPoint{Type: mobyMount.TypeBind, Destination: "/app/data"}
		require.Nil(t, MountForSubpath([]mobyContainer.MountPoint{bad}, "/app/data/projects/foo", "/workspace"))
	})

	t.Run("rejects named volume with empty name", func(t *testing.T) {
		bad := mobyContainer.MountPoint{Type: mobyMount.TypeVolume, Destination: "/app/data"}
		require.Nil(t, MountForSubpath([]mobyContainer.MountPoint{bad}, "/app/data/projects/foo", "/workspace"))
	})
}

func TestPreserveVolumeMounts(t *testing.T) {
	anon := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	mountPoints := []mobyContainer.MountPoint{
		{Type: mobyMount.TypeVolume, Name: anon, Destination: "/app/data", RW: true},
		{Type: mobyMount.TypeVolume, Name: "named", Destination: "/data", RW: true},
		{Type: mobyMount.TypeVolume, Name: "ro", Destination: "/ro"},
		{Type: mobyMount.TypeBind, Source: "/host", Destination: "/bind", RW: true},
	}

	tests := []struct {
		name       string
		binds      []string
		mounts     []mobyMount.Mount
		points     []mobyContainer.MountPoint
		wantBinds  []string
		wantMounts []mobyMount.Mount
		wantErr    bool
	}{
		{
			name:   "image-declared volume gains explicit mount",
			points: mountPoints[:1],
			wantMounts: []mobyMount.Mount{
				{Type: mobyMount.TypeVolume, Source: anon, Target: "/app/data"},
			},
		},
		{
			name:      "anonymous bind gains volume name, explicit binds preserved",
			binds:     []string{"/app/data", "named:/data", "/host:/bind:ro"},
			points:    mountPoints,
			wantBinds: []string{anon + ":/app/data", "named:/data", "/host:/bind:ro"},
			wantMounts: []mobyMount.Mount{
				{Type: mobyMount.TypeVolume, Source: "ro", Target: "/ro", ReadOnly: true},
			},
		},
		{
			name: "structured mount keeps options and gets source",
			mounts: []mobyMount.Mount{
				{Type: mobyMount.TypeVolume, Target: "/app/data/", VolumeOptions: &mobyMount.VolumeOptions{Subpath: "sub"}},
				{Type: mobyMount.TypeTmpfs, Target: "/tmp"},
			},
			points: mountPoints[:1],
			wantMounts: []mobyMount.Mount{
				{Type: mobyMount.TypeVolume, Source: anon, Target: "/app/data/", VolumeOptions: &mobyMount.VolumeOptions{Subpath: "sub"}},
				{Type: mobyMount.TypeTmpfs, Target: "/tmp"},
			},
		},
		{
			name:    "volume without name fails",
			points:  []mobyContainer.MountPoint{{Type: mobyMount.TypeVolume, Destination: "/app/data"}},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			origBinds := append([]string(nil), tt.binds...)
			origMounts := append([]mobyMount.Mount(nil), tt.mounts...)

			binds, mounts, err := PreserveVolumeMounts(t.Context(), tt.binds, tt.mounts, tt.points)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantBinds, binds)
			require.Equal(t, tt.wantMounts, mounts)
			require.Equal(t, origBinds, tt.binds)
			require.Equal(t, origMounts, tt.mounts)
		})
	}
}

func TestBindMountsKeepPropagation(t *testing.T) {
	mounts := []mobyContainer.MountPoint{
		{Type: mobyMount.TypeBind, Source: "/host/data", Destination: "/app/data", RW: true, Propagation: mobyMount.PropagationRShared},
	}
	want := &mobyMount.BindOptions{Propagation: mobyMount.PropagationRShared}

	require.Equal(t, want, MountForDestination(mounts, "/app/data", "/target").BindOptions)
	require.Equal(t, want, MountForSubpath(mounts, "/app/data/sub", "/target").BindOptions)
}

func TestMountForEnclosingPath(t *testing.T) {
	mounts := []mobyContainer.MountPoint{
		{Type: mobyMount.TypeVolume, Name: "arcane-data", Destination: "/app/data", RW: true},
		{Type: mobyMount.TypeBind, Source: "/host/projects", Destination: "/app/data/projects", RW: true},
		{Type: mobyMount.TypeTmpfs, Destination: "/app/data/tmp"},
	}
	enclosing, relative := MountForEnclosingPath(mounts, "/app/data/custom/projects", "/restore")
	require.Equal(t, &mobyMount.Mount{Type: mobyMount.TypeVolume, Source: "arcane-data", Target: "/restore"}, enclosing)
	require.Equal(t, "custom/projects", relative)

	enclosing, relative = MountForEnclosingPath(mounts, "/app/data/projects/demo", "/restore")
	require.Equal(t, &mobyMount.Mount{Type: mobyMount.TypeBind, Source: "/host/projects", Target: "/restore"}, enclosing)
	require.Equal(t, "demo", relative)

	enclosing, relative = MountForEnclosingPath(mounts, "/app/data", "/restore")
	require.Equal(t, "arcane-data", enclosing.Source)
	require.Empty(t, relative)

	enclosing, _ = MountForEnclosingPath(mounts, "/app/data/tmp/x", "/restore")
	require.Nil(t, enclosing)
	enclosing, _ = MountForEnclosingPath(mounts, "/srv/projects", "/restore")
	require.Nil(t, enclosing)
	enclosing, _ = MountForEnclosingPath(mounts, "", "/restore")
	require.Nil(t, enclosing)
	enclosing, relative = MountForEnclosingPath(mounts, "/app/data/projects/../../../etc", "/restore")
	require.Nil(t, enclosing)
	require.Empty(t, relative)

	enclosing, relative = MountForEnclosingPath(mounts, "/app/data/projects/demo/../other/", "/restore")
	require.Equal(t, "/host/projects", enclosing.Source)
	require.Equal(t, "other", relative)
}

func TestNestedMounts(t *testing.T) {
	mounts := []mobyContainer.MountPoint{
		{Type: mobyMount.TypeBind, Source: "/host/deep", Destination: "/app/data/projects/deep"},
		{Type: mobyMount.TypeVolume, Name: "arcane-data", Destination: "/app/data", RW: true},
		{Type: mobyMount.TypeBind, Source: "/host/projects", Destination: "/app/data/projects", RW: true},
		{Type: mobyMount.TypeTmpfs, Destination: "/app/data/tmp"},
		{Type: mobyMount.TypeBind, Source: "/host/other", Destination: "/app/datasets", RW: true},
	}
	require.Equal(t, []mobyMount.Mount{
		{Type: mobyMount.TypeBind, Source: "/host/projects", Target: "/data/projects"},
		{Type: mobyMount.TypeBind, Source: "/host/deep", Target: "/data/projects/deep", ReadOnly: true},
	}, NestedMounts(mounts, "/app/data", "/data"))
	require.Equal(t, []mobyMount.Mount{
		{Type: mobyMount.TypeBind, Source: "/host/deep", Target: "/projects/deep", ReadOnly: true},
	}, NestedMounts(mounts, "/app/data/projects/", "/projects"))
	require.Empty(t, NestedMounts(mounts, "/app/data/projects/deep", "/x"))
	require.Empty(t, NestedMounts(mounts, "", "/x"))
	require.Equal(t, []mobyMount.Mount{{Type: mobyMount.TypeVolume, Source: "arcane-data", Target: "/copy/app/data"}}, NestedMounts(mounts[1:2], "/", "/copy"))
}
