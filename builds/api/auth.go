package api

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/distribution/reference"
	"github.com/docker/cli/cli/config/configfile"
	mobyAuthConfig "github.com/moby/moby/api/pkg/authconfig"
	mobyRegistry "github.com/moby/moby/api/types/registry"

	"kit.getarcane.app"
	"kit.getarcane.app/registry"
)

type (
	cachedRegistryAuthProvider struct {
		provider RegistryAuthProvider
		configs  map[string]mobyRegistry.AuthConfig
		err      error
		once     sync.Once
	}
)

func cacheRegistryAuthProvider(provider RegistryAuthProvider) RegistryAuthProvider {
	if provider == nil {
		return nil
	}
	if _, ok := provider.(*cachedRegistryAuthProvider); ok {
		return provider
	}
	return &cachedRegistryAuthProvider{provider: provider}
}

func (c *cachedRegistryAuthProvider) GetAllRegistryAuthConfigs(ctx context.Context) (map[string]mobyRegistry.AuthConfig, error) {
	c.once.Do(func() {
		c.configs, c.err = c.provider.GetAllRegistryAuthConfigs(ctx)
	})
	return c.configs, c.err
}

func lookupRegistryAuth(authConfigs map[string]mobyRegistry.AuthConfig, host string) (mobyRegistry.AuthConfig, bool) {
	for _, key := range registry.LookupKeys(host) {
		if cfg, ok := authConfigs[key]; ok {
			return cfg, true
		}
	}
	normalized := registry.Normalize(host)
	if normalized == "" {
		return mobyRegistry.AuthConfig{}, false
	}
	for key, cfg := range authConfigs {
		if registry.Normalize(key) == normalized {
			return cfg, true
		}
	}
	return mobyRegistry.AuthConfig{}, false
}

func registryAuthHeaderForImage(authConfigs map[string]mobyRegistry.AuthConfig, dockerConfig *configfile.ConfigFile, imageRef string) (string, error) {
	named, err := reference.ParseNormalizedNamed(imageRef)
	if err != nil {
		return "", err
	}
	registryHost := kit.Ternary(reference.Domain(named) == "docker.io", "index.docker.io", reference.Domain(named))

	cfg, ok := lookupRegistryAuth(authConfigs, registryHost)
	if !ok && dockerConfig != nil {
		defaultCfg, cfgErr := dockerConfig.GetAuthConfig(registryHost)
		if cfgErr != nil {
			return "", cfgErr
		}
		if defaultCfg.Username != "" || defaultCfg.Password != "" || defaultCfg.Auth != "" || defaultCfg.IdentityToken != "" || defaultCfg.RegistryToken != "" {
			cfg = mobyRegistry.AuthConfig{
				Username:      defaultCfg.Username,
				Password:      defaultCfg.Password,
				Auth:          defaultCfg.Auth,
				ServerAddress: defaultCfg.ServerAddress,
				IdentityToken: defaultCfg.IdentityToken,
				RegistryToken: defaultCfg.RegistryToken,
			}
			ok = true
		}
	}
	if !ok {
		return "", nil
	}

	encoded, err := mobyAuthConfig.Encode(
		mobyRegistry.AuthConfig{
			Username:      cfg.Username,
			Password:      cfg.Password,
			Auth:          cfg.Auth,
			ServerAddress: kit.Ternary(strings.TrimSpace(cfg.ServerAddress) == "", registryHost, cfg.ServerAddress),
			IdentityToken: cfg.IdentityToken,
			RegistryToken: cfg.RegistryToken,
		},
	)
	if err != nil {
		return "", fmt.Errorf("encode registry auth header: %w", err)
	}
	return encoded, nil
}
