package pkgver

import (
	"cmp"
	"strings"
)

// Pacman is an Arch Linux package version, "[epoch:]pkgver[-pkgrel]".
//
// The release is optional, as it is in dependency constraints. Like vercmp,
// Compare ignores the releases unless both versions have one.
type Pacman struct {
	Version string
	Release string
	Epoch   int
}

// String returns the version in "[epoch:]pkgver[-pkgrel]" form.
func (v Pacman) String() string { return joinEVR(v.Epoch, v.Version, v.Release) }

// Compare returns -1, 0 or +1 when v is older than, equal to or newer than
// other, using the alpm (vercmp) ordering.
func (v Pacman) Compare(other Pacman) int {
	if v.Epoch != other.Epoch {
		return cmp.Compare(v.Epoch, other.Epoch)
	}
	c := pacmanCompare(v.Version, other.Version)
	if c == 0 && v.Release != "" && other.Release != "" {
		return pacmanCompare(v.Release, other.Release)
	}
	return c
}

func (Pacman) parse(raw string) (Pacman, error) {
	var none Pacman
	epoch, rest, ok := cutEpoch(raw)
	if !ok {
		return none, invalid("pacman", raw, "epoch is not a number")
	}
	version, release := rest, ""
	if i := strings.LastIndexByte(rest, '-'); i >= 0 {
		version, release = rest[:i], rest[i+1:]
		if release == "" {
			return none, invalid("pacman", raw, "release is empty")
		}
	}
	if version == "" || strings.ContainsAny(rest, ":/ \t\n") || strings.Contains(version, "-") {
		return none, invalid("pacman", raw, "version is empty or has an invalid character")
	}
	return Pacman{Version: version, Release: release, Epoch: epoch}, nil
}

// pacmanCompare is alpm's rpmvercmp. It differs from rpm's: "~" and "^" are
// plain separators, a longer separator is newer, and trailing letters are
// older than nothing (1.0a < 1.0).
func pacmanCompare(a, b string) int {
	if a == b {
		return 0
	}
	for a != "" && b != "" {
		sepA, sepB := separatorLen(a), separatorLen(b)
		a, b = a[sepA:], b[sepB:]
		if a == "" || b == "" {
			break
		}
		if sepA != sepB {
			return cmp.Compare(sepA, sepB)
		}
		var c int
		if c, a, b = compareRun(a, b); c != 0 {
			return c
		}
	}
	switch {
	case a == "" && b == "":
		return 0
	case a == "":
		return boolSign(isAlpha(b[0]))
	}
	return boolSign(!isAlpha(a[0]))
}

// separatorLen returns the length of the leading run of non-alphanumerics of s.
func separatorLen(s string) int {
	n := 0
	for n < len(s) && !isAlnum(s[n]) {
		n++
	}
	return n
}
