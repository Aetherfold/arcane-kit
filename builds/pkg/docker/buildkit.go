package docker

import (
	"context"
	"net"

	mobyBuildkitClient "github.com/moby/buildkit/client"
	"github.com/moby/buildkit/session"
	mobyClient "github.com/moby/moby/client"
)

/*
This code is adapted from:
https://github.com/moby/moby/blob/v28.5.2/client/buildkit/buildkit.go

Original source: moby/moby
License: Apache-2.0 (https://github.com/moby/moby/blob/v28.5.2/LICENSE)

Changes for Arcane: package name and client import path adjusted.
*/

// ClientOpts returns a list of buildkit client options which allows the
// caller to create a buildkit client which will connect to the buildkit
// API provided by the daemon. These options can be passed to [bkclient.New].
//
// Example:
//
//	bkclient.New(ctx, "", ClientOpts(c)...)
func ClientOpts(c mobyClient.HijackDialer) []mobyBuildkitClient.ClientOpt {
	return []mobyBuildkitClient.ClientOpt{
		mobyBuildkitClient.WithSessionDialer(SessionDialer(c)),
		mobyBuildkitClient.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return c.DialHijack(ctx, "/grpc", "h2c", nil)
		}),
	}
}

// SessionDialer returns a BuildKit session dialer backed by the Docker API.
func SessionDialer(c mobyClient.HijackDialer) session.Dialer {
	return func(ctx context.Context, proto string, meta map[string][]string) (net.Conn, error) {
		return c.DialHijack(ctx, "/session", proto, meta)
	}
}
