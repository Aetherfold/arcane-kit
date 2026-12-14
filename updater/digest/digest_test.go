package digest

import (
	"testing"

	"github.com/opencontainers/go-digest"
)

func TestFromReferenceSuffix(t *testing.T) {
	want := digest.FromString("arcane-reference").String()

	got, ok := FromReferenceSuffix("docker.io/library/nginx@" + want)
	if !ok {
		t.Fatal("FromReferenceSuffix() ok = false, want true")
	}
	if got != want {
		t.Fatalf("digest = %q, want %q", got, want)
	}

	if _, ok = FromReferenceSuffix("docker.io/library/nginx@sha256:bad"); ok {
		t.Fatal("FromReferenceSuffix() ok = true for invalid digest")
	}
}
