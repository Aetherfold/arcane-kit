package docker

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-openapi/testify/v2/require"
	mobyContainer "github.com/moby/moby/api/types/container"
	mobyNetwork "github.com/moby/moby/api/types/network"
	mobyClient "github.com/moby/moby/client"
)

func TestSelectAutoNetworkMode(t *testing.T) {
	t.Run("prefers explicit host network mode", func(t *testing.T) {
		mode := SelectAutoNetworkMode(&mobyContainer.InspectResponse{
			HostConfig: &mobyContainer.HostConfig{NetworkMode: "host"},
		})

		require.Equal(t, "host", mode)
	})

	t.Run("prefers attached custom network over bridge", func(t *testing.T) {
		mode := SelectAutoNetworkMode(&mobyContainer.InspectResponse{
			HostConfig: &mobyContainer.HostConfig{NetworkMode: "bridge"},
			NetworkSettings: &mobyContainer.NetworkSettings{
				Networks: map[string]*mobyNetwork.EndpointSettings{
					"bridge":          {},
					"arcane-internal": {},
				},
			},
		})

		require.Equal(t, "arcane-internal", mode)
	})

	t.Run("falls back to bridge when no custom network is attached", func(t *testing.T) {
		mode := SelectAutoNetworkMode(&mobyContainer.InspectResponse{
			HostConfig: &mobyContainer.HostConfig{NetworkMode: "bridge"},
			NetworkSettings: &mobyContainer.NetworkSettings{
				Networks: map[string]*mobyNetwork.EndpointSettings{
					"bridge": {},
				},
			},
		})

		require.Equal(t, "bridge", mode)
	})
}

func TestSelectDockerHostReachableNetworkMode(t *testing.T) {
	// Server container on an external tunnel network plus a compose-prefixed
	// socket-proxy network. Plain alphabetical selection picks the tunnel (#3533).
	inspect := &mobyContainer.InspectResponse{
		NetworkSettings: &mobyContainer.NetworkSettings{
			Networks: map[string]*mobyNetwork.EndpointSettings{
				"cloudflare-tunnel":       {},
				"myproj_socket-proxy-net": {},
			},
		},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/containers/json") {
			_, _ = w.Write([]byte("[{\"Id\":\"proxy1\",\"Names\":[\"/myproj-socket-proxy-1\"],\"Labels\":{\"com.docker.compose.service\":\"socket-pr" +
				"oxy\"},\"State\":\"running\",\"NetworkSettings\":{\"Networks\":{\"myproj_socket-proxy-net\":{\"Aliases\":[\"socket" +
				"-proxy\"]}}}}]"))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	dockerClient, err := mobyClient.New(
		mobyClient.WithHost("tcp://"+strings.TrimPrefix(server.URL, "http://")),
		mobyClient.WithAPIVersion("1.41"),
	)
	require.NoError(t, err)
	defer func() { _ = dockerClient.Close() }()

	t.Run("prefers shared network with the DOCKER_HOST container", func(t *testing.T) {
		got := SelectDockerHostReachableNetworkMode(t.Context(), dockerClient, inspect, "tcp://socket-proxy:2375")
		require.Equal(t, "myproj_socket-proxy-net", got)
	})

	t.Run("falls back to auto heuristic when nothing matches", func(t *testing.T) {
		got := SelectDockerHostReachableNetworkMode(t.Context(), dockerClient, inspect, "tcp://unknown-host:2375")
		require.Equal(t, "cloudflare-tunnel", got)
	})
}
