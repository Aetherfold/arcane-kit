package docker

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	mobyContainer "github.com/moby/moby/api/types/container"
	mobyMount "github.com/moby/moby/api/types/mount"
	mobyVolume "github.com/moby/moby/api/types/volume"
	mobyClient "github.com/moby/moby/client"

	"kit.getarcane.app"
	"kit.getarcane.app/cache"
)

type (
	// VolumeUsageCacheConfig configures a VolumeUsageCache. Zero fields use defaults.
	VolumeUsageCacheConfig struct {
		Logger         *slog.Logger
		Capacity       int
		TTL            time.Duration
		RefreshTimeout time.Duration
	}

	// VolumeUsageCache caches Docker daemon volume usage snapshots per daemon host,
	// sharing in-flight refreshes across concurrent callers.
	VolumeUsageCache struct {
		cache          *cache.Cache[string, []mobyVolume.Volume]
		logger         *slog.Logger
		refreshTimeout time.Duration
	}
)

const (
	defaultVolumeUsageCacheCapacity   = 16
	volumeUsageCacheTTL               = 30 * time.Second
	volumeUsageRefreshFallbackTimeout = 30 * time.Second
)

// NewVolumeUsageCache constructs a VolumeUsageCache with the given configuration.
func NewVolumeUsageCache(cfg VolumeUsageCacheConfig) *VolumeUsageCache {
	return &VolumeUsageCache{
		cache: &cache.Cache[string, []mobyVolume.Volume]{
			Capacity: kit.Ternary(cfg.Capacity > 0, cfg.Capacity, defaultVolumeUsageCacheCapacity),
			TTL:      kit.Ternary(cfg.TTL > 0, cfg.TTL, volumeUsageCacheTTL),
			Clone:    cloneVolumes,
		},
		logger:         cmp.Or(cfg.Logger, slog.Default()),
		refreshTimeout: kit.Ternary(cfg.RefreshTimeout > 0, cfg.RefreshTimeout, volumeUsageRefreshFallbackTimeout),
	}
}

// The cache and every reader must own separate copies of daemon metadata.
func cloneVolumes(src []mobyVolume.Volume) []mobyVolume.Volume {
	out := slices.Clone(src)
	for i, v := range src {
		out[i].Labels = maps.Clone(v.Labels)
		out[i].Options = maps.Clone(v.Options)
		if v.UsageData != nil {
			out[i].UsageData = new(*v.UsageData)
		}
		if v.Status != nil {
			out[i].Status = cloneStatus(v.Status).(map[string]any)
		}
		if v.ClusterVolume != nil {
			out[i].ClusterVolume = cloneClusterVolume(*v.ClusterVolume)
		}
	}
	return out
}

// Driver status is arbitrary JSON, including nested arrays and objects.
func cloneStatus(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			out[k] = cloneStatus(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = cloneStatus(item)
		}
		return out
	default:
		return value
	}
}

func cloneClusterVolume(v mobyVolume.ClusterVolume) *mobyVolume.ClusterVolume {
	cloneTopology := func(src []mobyVolume.Topology) []mobyVolume.Topology {
		out := slices.Clone(src)
		for i, t := range src {
			out[i].Segments = maps.Clone(t.Segments)
		}
		return out
	}
	v.Spec.Secrets = slices.Clone(v.Spec.Secrets)
	if r := v.Spec.CapacityRange; r != nil {
		v.Spec.CapacityRange = new(*r)
	}
	if r := v.Spec.AccessibilityRequirements; r != nil {
		v.Spec.AccessibilityRequirements = &mobyVolume.TopologyRequirement{Requisite: cloneTopology(r.Requisite), Preferred: cloneTopology(r.Preferred)}
	}
	if mode := v.Spec.AccessMode; mode != nil {
		v.Spec.AccessMode = new(*mode)
		if m := mode.MountVolume; m != nil {
			v.Spec.AccessMode.MountVolume = &mobyVolume.TypeMount{FsType: m.FsType, MountFlags: slices.Clone(m.MountFlags)}
		}
	}
	v.PublishStatus = slices.Clone(v.PublishStatus)
	for i, p := range v.PublishStatus {
		if p != nil {
			v.PublishStatus[i] = new(*p)
			v.PublishStatus[i].PublishContext = maps.Clone(p.PublishContext)
		}
	}
	if info := v.Info; info != nil {
		v.Info = new(*info)
		v.Info.VolumeContext = maps.Clone(info.VolumeContext)
		v.Info.AccessibleTopology = cloneTopology(info.AccessibleTopology)
	}
	return &v
}

// Get returns current volume usage data, sharing an in-flight refresh with
// concurrent callers while allowing each caller to honor its own context.
func (c *VolumeUsageCache) Get(ctx context.Context, dockerClient *mobyClient.Client) ([]mobyVolume.Volume, error) {
	if dockerClient == nil {
		return nil, errors.New("failed to get disk usage: Docker client is nil")
	}

	key := volumeUsageCacheKey(dockerClient)
	stale, staleFound := c.cache.Peek(key)
	if cached, found, _ := c.cache.Get(key); found {
		c.logger.DebugContext(ctx, "returning cached volume usage data", "volumeCount", len(cached), "dockerHost", key)
		return cached, nil
	}

	type refreshResult struct {
		err     error
		volumes []mobyVolume.Volume
		found   bool
	}
	result := make(chan refreshResult, 1)
	refreshCtx, cancel := c.refreshContext(ctx)
	go func() {
		defer cancel()
		volumes, found, err := c.load(refreshCtx, dockerClient, key)
		result <- refreshResult{
			volumes: volumes,
			found:   found,
			err:     err,
		}
	}()

	select {
	case <-ctx.Done():
		if staleFound {
			c.logger.WarnContext(ctx, "volume usage refresh timed out; returning stale cache", "error", ctx.Err(), "volumeCount", len(stale), "dockerHost", key)
			return stale, nil
		}
		return nil, ctx.Err()
	case refreshed := <-result:
		if refreshed.err != nil {
			if staleFound {
				c.logger.WarnContext(ctx, "volume usage refresh failed; returning stale cache", "error", refreshed.err, "volumeCount", len(stale), "dockerHost", key)
				return stale, nil
			}
			return nil, refreshed.err
		}
		if !refreshed.found {
			return nil, errors.New("volume usage cache loader returned no data")
		}
		return refreshed.volumes, nil
	}
}

// GetStaleWhileRevalidate returns immediately with any cached snapshot and
// starts a bounded refresh when the snapshot is stale or missing.
func (c *VolumeUsageCache) GetStaleWhileRevalidate(ctx context.Context, dockerClient *mobyClient.Client) kit.Option[[]mobyVolume.Volume] {
	if dockerClient == nil {
		return kit.None[[]mobyVolume.Volume]()
	}

	key := volumeUsageCacheKey(dockerClient)
	cached, found := c.cache.Peek(key)
	if fresh, freshFound, _ := c.cache.Get(key); freshFound {
		c.logger.DebugContext(ctx, "volume usage cache lookup",
			"dockerHost", key,
			"cacheState", "fresh",
			"volumeCount", len(fresh),
			"refreshRequested", false,
		)
		return kit.Some(fresh)
	}
	c.logger.DebugContext(ctx, "volume usage cache lookup",
		"dockerHost", key,
		"cacheState", kit.Ternary(found, "stale", "miss"),
		"volumeCount", len(cached),
		"refreshRequested", true,
	)
	refreshCtx, cancel := c.refreshContext(ctx)
	go func() {
		defer cancel()
		if _, _, err := c.load(refreshCtx, dockerClient, key); err != nil {
			c.logger.WarnContext(refreshCtx, "failed to refresh volume usage cache", "error", err, "dockerHost", key)
		}
	}()
	if !found {
		return kit.None[[]mobyVolume.Volume]()
	}
	return kit.Some(cached)
}

// Invalidate removes cached usage data for the Docker daemon used by dockerClient.
func (c *VolumeUsageCache) Invalidate(dockerClient *mobyClient.Client) {
	if dockerClient == nil {
		return
	}
	c.cache.Delete(volumeUsageCacheKey(dockerClient))
}

// refreshContext bounds a refresh by RefreshTimeout only: the refresh is shared, so one caller's deadline must not end it.
func (c *VolumeUsageCache) refreshContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), c.refreshTimeout)
}

func (c *VolumeUsageCache) load(refreshCtx context.Context, dockerClient *mobyClient.Client, key string) ([]mobyVolume.Volume, bool, error) {
	return c.cache.GetOrLoad(key, func(string) ([]mobyVolume.Volume, bool, error) {
		loaded, loadErr := FetchVolumeUsageData(refreshCtx, dockerClient)
		return loaded, loadErr == nil, loadErr
	})
}

func volumeUsageCacheKey(dockerClient *mobyClient.Client) string {
	return cmp.Or(dockerClient.DaemonHost(), fmt.Sprintf("client:%p", dockerClient))
}

// FetchVolumeUsageData queries the daemon for volume usage, bypassing the cache.
func FetchVolumeUsageData(ctx context.Context, dockerClient *mobyClient.Client) ([]mobyVolume.Volume, error) {
	diskUsage, err := dockerClient.DiskUsage(ctx, mobyClient.DiskUsageOptions{
		Volumes: true,
		Verbose: true,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get disk usage: %w", err)
	}

	slog.DebugContext(ctx, "disk usage returned volumes", "volumeCount", len(diskUsage.Volumes.Items))
	return slices.Clone(diskUsage.Volumes.Items), nil
}

// FilterContainersUsingVolume returns the IDs of containers in the provided slice that mount the named volume.
// Use this when checking many volumes in a row — list containers once and reuse the slice.
func FilterContainersUsingVolume(containers []mobyContainer.Summary, volumeName string) []string {
	containerIDs := make([]string, 0)
	for _, c := range containers {
		if slices.ContainsFunc(c.Mounts, func(m mobyContainer.MountPoint) bool {
			return m.Type == mobyMount.TypeVolume && m.Name == volumeName
		}) {
			containerIDs = append(containerIDs, c.ID)
		}
	}
	return containerIDs
}

// GetContainersUsingVolume lists all containers and returns IDs that mount the named volume.
// For batch checks (multiple volumes), prefer listing containers once via dockerClient.ContainerList
// and calling FilterContainersUsingVolume per volume.
func GetContainersUsingVolume(ctx context.Context, dockerClient *mobyClient.Client, volumeName string) ([]string, error) {
	containerList, err := dockerClient.ContainerList(ctx, mobyClient.ContainerListOptions{All: true})
	if err != nil {
		return nil, fmt.Errorf("failed to list containers: %w", err)
	}

	containerIDs := FilterContainersUsingVolume(containerList.Items, volumeName)
	slog.DebugContext(ctx, "found containers using volume", "volume", volumeName, "containerCount", len(containerIDs))
	return containerIDs, nil
}
