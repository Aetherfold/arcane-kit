package api

import "log/slog"

type (
	// Config configures Service.
	Config struct {
		SettingsProvider     SettingsProvider
		DockerClientProvider DockerClientProvider
		RegistryAuthProvider RegistryAuthProvider
		Logger               *slog.Logger
	}
)
