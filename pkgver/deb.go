package pkgver

import (
	"cmp"
	"strings"
)

// Deb is a Debian package version, "[epoch:]upstream[-revision]".
// See deb-version(7).
type Deb struct {
	Upstream string
	Revision string
	Epoch    int
}

// String returns the version in "[epoch:]upstream[-revision]" form.
func (v Deb) String() string { return joinEVR(v.Epoch, v.Upstream, v.Revision) }

// Compare returns -1, 0 or +1 when v is older than, equal to or newer than
// other, using the dpkg ordering.
func (v Deb) Compare(other Deb) int {
	if v.Epoch != other.Epoch {
		return cmp.Compare(v.Epoch, other.Epoch)
	}
	if c := debCompare(v.Upstream, other.Upstream); c != 0 {
		return c
	}
	return debCompare(v.Revision, other.Revision)
}

func (Deb) parse(raw string) (Deb, error) {
	var none Deb
	epoch, rest, ok := cutEpoch(strings.TrimSpace(raw))
	if !ok {
		return none, invalid("deb", raw, "epoch is not a number")
	}
	upstream, revision := rest, ""
	if i := strings.LastIndexByte(rest, '-'); i >= 0 {
		upstream, revision = rest[:i], rest[i+1:]
	}
	// "_" is not allowed by dpkg but shows up in the wild, e.g. 6.0-4.el6.x86_64.
	switch {
	case upstream == "" || !isDigit(upstream[0]):
		return none, invalid("deb", raw, "upstream version must start with a digit")
	case !onlyChars(upstream, ".+-~:_"):
		return none, invalid("deb", raw, "upstream version has an invalid character")
	case !onlyChars(revision, ".+~_"):
		return none, invalid("deb", raw, "revision has an invalid character")
	}
	return Deb{Epoch: epoch, Upstream: upstream, Revision: revision}, nil
}

// debCompare is dpkg's verrevcmp: alternating non-digit and digit runs.
func debCompare(a, b string) int {
	if a == b {
		return 0
	}
	for a != "" || b != "" {
		for (a != "" && !isDigit(a[0])) || (b != "" && !isDigit(b[0])) {
			if oa, ob := debOrder(a), debOrder(b); oa != ob {
				return cmp.Compare(oa, ob)
			}
			// Equal orders mean both sides hold a non-digit, so neither is empty.
			a, b = a[1:], b[1:]
		}
		na, nb := digitsLen(a), digitsLen(b)
		if c := compareDigits(a[:na], b[:nb]); c != 0 {
			return c
		}
		a, b = a[na:], b[nb:]
	}
	return 0
}

// debOrder ranks the first byte of s: "~" sorts before the end of the string,
// then letters, then everything else.
func debOrder(s string) int {
	switch {
	case s == "" || isDigit(s[0]):
		return 0
	case s[0] == '~':
		return -1
	case isAlpha(s[0]):
		return int(s[0])
	default:
		return int(s[0]) + 256
	}
}
