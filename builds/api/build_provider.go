package api

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/containerd/platforms"
	depotBuild "github.com/depot/depot-go/build"
	depotMachine "github.com/depot/depot-go/machine"
	"github.com/depot/depot-go/proto/depot/cli/v1"
	mobyBuildkitClient "github.com/moby/buildkit/client"

	"kit.getarcane.app"
)

type (
	buildSession struct {
		Client *mobyBuildkitClient.Client
		Close  func(buildErr error) error
	}
)

const depotFinishTimeout = 15 * time.Second

func (b *Service) newDepotSession(ctx context.Context, req BuildRequest) (*buildSession, error) {
	settings := b.settings.BuildSettings()
	projectID := strings.TrimSpace(settings.DepotProjectID)
	token := strings.TrimSpace(settings.DepotToken)
	if projectID == "" || token == "" {
		return nil, &DepotProjectCredentialsRequiredError{}
	}

	build, err := depotBuild.NewBuild(ctx, &cliv1.CreateBuildRequest{ProjectId: projectID}, token)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize Depot build: %w", err)
	}

	machine, err := depotMachine.Acquire(ctx, build.ID, build.Token, selectDepotArch(req.Platforms))
	if err != nil {
		finishDepotBuild(ctx, build, err)
		return nil, fmt.Errorf("failed to acquire Depot BuildKit machine: %w", err)
	}

	connectCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	bk, err := machine.Connect(connectCtx)
	if err != nil {
		_ = machine.Release()
		finishDepotBuild(ctx, build, err)
		return nil, fmt.Errorf("failed to connect to Depot BuildKit: %w", err)
	}

	return &buildSession{
		Client: bk,
		Close: func(buildErr error) error {
			finishDepotBuild(ctx, build, buildErr)
			return machine.Release()
		},
	}, nil
}

func finishDepotBuild(ctx context.Context, build depotBuild.Build, buildErr error) {
	if ctx.Err() == nil {
		build.Finish(buildErr)
		return
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), depotFinishTimeout)
	defer cancel()
	detached, err := depotBuild.FromExistingBuild(finishCtx, build.ID, build.Token)
	if err != nil {
		return
	}
	detached.Finish(buildErr)
}

func selectDepotArch(requested []string) string {
	for _, value := range requested {
		platform, err := platforms.Parse(strings.TrimSpace(value))
		if err != nil {
			continue
		}
		switch platform.Architecture {
		case "arm64", "amd64":
			return platform.Architecture
		}
	}

	return kit.Ternary(runtime.GOARCH == "arm64", "arm64", "amd64")
}
