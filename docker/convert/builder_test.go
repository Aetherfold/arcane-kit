package convert_test

import (
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	composeTypes "github.com/compose-spec/compose-go/v2/types"

	"kit.getarcane.app/docker/convert"
)

func buildWithFlag(t *testing.T, name, value string) (*convert.Document, error) {
	t.Helper()
	return convert.Build([]convert.RunCommand{{
		Image: "alpine",
		Flags: []convert.Flag{{Name: name, Value: value}},
	}}, convert.Options{})
}

func TestBuildRegistersOnlyNamedVolumes(t *testing.T) {
	tests := []struct {
		value string
		want  []string
	}{
		{value: "data:/data", want: []string{"data"}},
		{value: "data:/data:ro", want: []string{"data"}},
		{value: "/data"},
		{value: "data"},
		{value: "./x:/y"},
		{value: "~/x:/y"},
		{value: `C:\x:/y`},
		{value: "${VOL}:/x"},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			doc, err := buildWithFlag(t, "volumes", tt.value)
			if err != nil {
				t.Fatalf("Build returned error: %v", err)
			}
			if got := slices.Sorted(maps.Keys(doc.Volumes)); !slices.Equal(got, tt.want) {
				t.Fatalf("registered volumes = %q, want %q", got, tt.want)
			}
		})
	}

	for _, invalid := range []string{"data:/a:ro:extra", "data::/a"} {
		if _, err := buildWithFlag(t, "volumes", invalid); !errors.Is(err, convert.ErrConversion) {
			t.Fatalf("Build(%q) error = %v, want ErrConversion", invalid, err)
		}
	}
}

func TestBuildParsesUlimits(t *testing.T) {
	tests := []struct {
		value      string
		soft, hard int64
		wantErr    bool
	}{
		{value: "nofile=1024:2048", soft: 1024, hard: 2048},
		{value: "nofile=4096", soft: 4096, hard: 4096},
		{value: "nofile=2048:1024", wantErr: true},
		{value: "bogus=1", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.value, func(t *testing.T) {
			doc, err := buildWithFlag(t, "ulimits", tt.value)
			if tt.wantErr {
				if !errors.Is(err, convert.ErrConversion) {
					t.Fatalf("Build error = %v, want ErrConversion", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Build returned error: %v", err)
			}
			ulimits, _ := doc.Services["alpine"]["ulimits"].(map[string]any)
			nofile, _ := ulimits["nofile"].(map[string]any)
			if nofile["soft"] != tt.soft || nofile["hard"] != tt.hard {
				t.Fatalf("nofile = %v, want soft %d hard %d", nofile, tt.soft, tt.hard)
			}
		})
	}
}

func TestConvertKeepsCommandArgumentsVerbatim(t *testing.T) {
	result, err := convert.Convert(`docker run --name app alpine awk -F'|' '{print "id=" $1}'`, convert.Options{})
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}

	want := []string{"awk", "-F|", `{print "id=" $1}`}
	if got := []string(result.Project.Services["app"].Command); !slices.Equal(got, want) {
		t.Fatalf("compose command = %q, want %q", got, want)
	}
}

func TestConvertMapsHostnameAndNetworkEndpoint(t *testing.T) {
	result, err := convert.Convert("docker run -h web --network backend --ip 10.0.0.5 --network-alias api --network-alias svc --rm nginx", convert.Options{})
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}

	service := result.Project.Services["nginx"]
	if service.Hostname != "web" {
		t.Fatalf("hostname = %q, want web", service.Hostname)
	}
	backend := service.Networks["backend"]
	if backend == nil || backend.Ipv4Address != "10.0.0.5" || !slices.Equal(backend.Aliases, []string{"api", "svc"}) {
		t.Fatalf("backend network = %+v", backend)
	}
	if !slices.ContainsFunc(result.Warnings, func(w convert.Warning) bool { return strings.Contains(w.Message, "rm") }) {
		t.Fatalf("warnings = %+v, want one for --rm", result.Warnings)
	}
}

func TestBuildWarnsOnEndpointWithoutNetwork(t *testing.T) {
	doc, err := buildWithFlag(t, "ipv4_address", "10.0.0.5")
	if err != nil {
		t.Fatalf("Build returned error: %v", err)
	}
	if len(doc.Warnings) != 1 {
		t.Fatalf("warnings = %+v, want one", doc.Warnings)
	}
}

func TestConvertStopTimeoutBecomesDuration(t *testing.T) {
	result, err := convert.Convert("docker run --stop-timeout 10 nginx", convert.Options{})
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}
	if got := result.Project.Services["nginx"].StopGracePeriod; got == nil || time.Duration(*got) != 10*time.Second {
		t.Fatalf("stop_grace_period = %v, want 10s", got)
	}
}

func TestConvertMountsUseLongSyntax(t *testing.T) {
	result, err := convert.Convert("docker run --mount type=bind,source=/a,target=/b,readonly "+
		"--mount source=data,target=/data,volume-nocopy --mount type=tmpfs,target=/tmp,tmpfs-size=64m,tmpfs-mode=1770 "+
		"-v cache:/cache nginx", convert.Options{})
	if err != nil {
		t.Fatalf("Convert returned error: %v", err)
	}

	got := result.Project.Services["nginx"].Volumes
	if len(got) != 4 {
		t.Fatalf("volumes = %+v, want 4", got)
	}
	if bind := got[0]; bind.Type != "bind" || bind.Source != "/a" || bind.Target != "/b" || !bind.ReadOnly {
		t.Fatalf("bind mount = %+v", bind)
	}
	if named := got[1]; named.Type != "volume" || named.Source != "data" || named.Volume == nil || !named.Volume.NoCopy {
		t.Fatalf("volume mount = %+v", named)
	}
	if tmpfs := got[2]; tmpfs.Type != "tmpfs" || tmpfs.Tmpfs == nil || tmpfs.Tmpfs.Size != 64<<20 || tmpfs.Tmpfs.Mode != 0o1770 {
		t.Fatalf("tmpfs mount = %+v", tmpfs)
	}
	if got := slices.Sorted(maps.Keys(result.Project.Volumes)); !slices.Equal(got, []string{"cache", "data"}) {
		t.Fatalf("project volumes = %q, want cache and data", got)
	}
}

func TestConvertGpusBecomeDeviceRequests(t *testing.T) {
	tests := []struct {
		want composeTypes.DeviceRequest
		flag string
	}{
		{flag: "device=0", want: composeTypes.DeviceRequest{Capabilities: []string{"gpu"}, IDs: []string{"0"}}},
		{flag: "2", want: composeTypes.DeviceRequest{Capabilities: []string{"gpu"}, Count: 2}},
		{flag: `'"device=0,1",capabilities=compute'`, want: composeTypes.DeviceRequest{Capabilities: []string{"compute"}, IDs: []string{"0", "1"}}},
		{flag: "count=all,driver=nvidia", want: composeTypes.DeviceRequest{Capabilities: []string{"gpu"}, Driver: "nvidia", Count: -1}},
	}

	for _, tt := range tests {
		t.Run(tt.flag, func(t *testing.T) {
			result, err := convert.Convert("docker run --gpus "+tt.flag+" nginx", convert.Options{})
			if err != nil {
				t.Fatalf("Convert returned error: %v", err)
			}
			if got := result.Project.Services["nginx"].Gpus; len(got) != 1 || !reflect.DeepEqual(got[0], tt.want) {
				t.Fatalf("gpus = %+v, want %+v", got, tt.want)
			}
		})
	}

	if _, err := convert.Convert("docker run --gpus count=1,device=0 nginx", convert.Options{}); !errors.Is(err, convert.ErrConversion) {
		t.Fatalf("count with device error = %v, want ErrConversion", err)
	}
}

func TestLiteralCommandDollars(t *testing.T) {
	result, err := convert.Convert("docker run alpine echo '$AUDIT_MISSING' '${HOME}' '$$'", convert.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := result.Project.Services["alpine"].Command; !slices.Equal(got, []string{"echo", "$AUDIT_MISSING", "${HOME}", "$$"}) {
		t.Fatalf("command = %q", got)
	}
}

func TestEmptyEntrypointClearsImageDefault(t *testing.T) {
	result, err := convert.Convert("docker run --entrypoint='' alpine echo x; docker run busybox", convert.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := result.Project.Services["alpine"].Entrypoint; got == nil || len(got) != 0 {
		t.Fatalf("expected explicit reset:\n%s", result.YAML)
	}
	if result.Project.Services["busybox"].Entrypoint != nil {
		t.Fatal("absent entrypoint must inherit")
	}
}

func TestQuotedMountSource(t *testing.T) {
	result, err := convert.Convert(`docker run --mount 'type=bind,"src=/data/a,b",dst=/x' alpine`, convert.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := result.Project.Services["alpine"].Volumes; len(got) != 1 || got[0].Source != "/data/a,b" || got[0].Target != "/x" {
		t.Fatalf("volumes = %+v", got)
	}
}

func TestInfiniteStopTimeout(t *testing.T) {
	result, err := convert.Convert("docker run --stop-timeout -1 nginx", convert.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := result.Project.Services["nginx"].StopGracePeriod; got == nil || got.String() != "-1s" {
		t.Fatalf("grace period = %v", got)
	}
}

func TestServiceSuffixCollisions(t *testing.T) {
	doc, err := convert.Build([]convert.RunCommand{{Image: "a"}, {Image: "a-2"}, {Image: "a"}, {Image: "a"}}, convert.Options{ExistingComposeYAML: []byte("services:\n  a-3:\n    image: existing\n")})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(doc.ServiceOrder, []string{"a-3", "a", "a-2", "a-4", "a-5"}) {
		t.Fatalf("service order = %v", doc.ServiceOrder)
	}
}

func BenchmarkDuplicateServiceNames(b *testing.B) {
	commands := make([]convert.RunCommand, 800)
	for i := range commands {
		commands[i] = convert.RunCommand{Image: "alpine"}
	}
	for b.Loop() {
		doc, err := convert.Build(commands, convert.Options{})
		if err != nil || len(doc.Services) != len(commands) {
			b.Fatalf("build failed: %v", err)
		}
	}
}
