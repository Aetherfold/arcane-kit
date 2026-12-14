package updater

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/docker/cli/cli/config"
	mobyRegistry "github.com/moby/moby/api/types/registry"

	"kit.getarcane.app/updater/refs"
)

// defaultDockerConfigRegistryAuthConfig loads usable Docker config credentials for imageRef's registry,
// reporting false when the request should go out anonymously.
func defaultDockerConfigRegistryAuthConfig(ctx context.Context, logger *slog.Logger, imageRef string) (mobyRegistry.AuthConfig, bool, error) {
	logger = cmp.Or(logger, slog.Default())
	parsed, err := refs.NormalizeReference(imageRef)
	if err != nil {
		return mobyRegistry.AuthConfig{}, false, fmt.Errorf("get registry address: %w", err)
	}
	configFile, err := config.Load(strings.TrimSpace(os.Getenv(config.EnvOverrideConfigDir)))
	if err != nil {
		return mobyRegistry.AuthConfig{}, false, fmt.Errorf("load Docker config: %w", err)
	}

	authConfig, err := configFile.GetAuthConfig(parsed.RegistryHost)
	if err != nil {
		logger.DebugContext(ctx, "registry credentials unavailable; proceeding anonymously", "imageRef", imageRef, "reason", "credential lookup failed", "error", err)
		return mobyRegistry.AuthConfig{}, false, nil
	}
	// docker/cli decodes "auth" into Username and Password when it loads the config.
	credential := mobyRegistry.AuthConfig{
		Username:      strings.TrimSpace(authConfig.Username),
		Password:      strings.TrimSpace(authConfig.Password),
		Auth:          authConfig.Auth,
		ServerAddress: strings.TrimSpace(authConfig.ServerAddress),
		IdentityToken: strings.TrimSpace(authConfig.IdentityToken),
		RegistryToken: strings.TrimSpace(authConfig.RegistryToken),
	}
	if (credential.Username == "" || credential.Password == "") && credential.IdentityToken == "" && credential.RegistryToken == "" {
		logger.DebugContext(ctx, "registry credentials unavailable; proceeding anonymously", "imageRef", imageRef, "reason", "no usable username/password or token")
		return mobyRegistry.AuthConfig{}, false, nil
	}
	return credential, true, nil
}
