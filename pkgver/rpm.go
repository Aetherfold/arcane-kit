package pkgver

import (
	"cmp"
	"strings"
)

// RPM is an RPM package version, "[epoch:]version[-release]".
type RPM struct {
	Version string
	Release string
	Epoch   int
}

// String returns the version in "[epoch:]version[-release]" form.
func (v RPM) String() string { return joinEVR(v.Epoch, v.Version, v.Release) }

// Compare returns -1, 0 or +1 when v is older than, equal to or newer than
// other, using the rpmvercmp ordering.
func (v RPM) Compare(other RPM) int {
	if v.Epoch != other.Epoch {
		return cmp.Compare(v.Epoch, other.Epoch)
	}
	if c := rpmCompare(v.Version, other.Version); c != 0 {
		return c
	}
	return rpmCompare(v.Release, other.Release)
}

func (RPM) parse(raw string) (RPM, error) {
	var none RPM
	// rpm --queryformat prints "(none)" for a package without an epoch.
	epoch, rest, ok := cutEpoch(strings.TrimPrefix(strings.TrimSpace(raw), "(none):"))
	if !ok {
		return none, invalid("rpm", raw, "epoch is not a number")
	}
	version, release, _ := strings.Cut(rest, "-")
	if version == "" {
		return none, invalid("rpm", raw, "version is empty")
	}
	return RPM{Epoch: epoch, Version: version, Release: release}, nil
}

// rpmCompare is rpm's rpmvercmp: runs of letters and of digits are compared
// in turn, other bytes only separate them, "~" sorts before the end of the
// string and "^" after it.
func rpmCompare(a, b string) int {
	if a == b {
		return 0
	}
	for a != "" || b != "" {
		a, b = rpmSkipSeparators(a), rpmSkipSeparators(b)

		if at, bt := strings.HasPrefix(a, "~"), strings.HasPrefix(b, "~"); at || bt {
			if at && bt {
				a, b = a[1:], b[1:]
				continue
			}
			return boolSign(bt)
		}
		if ac, bc := strings.HasPrefix(a, "^"), strings.HasPrefix(b, "^"); ac || bc {
			switch {
			case a == "":
				return -1
			case b == "":
				return 1
			case ac && bc:
				a, b = a[1:], b[1:]
				continue
			}
			return boolSign(bc)
		}
		if a == "" || b == "" {
			break
		}

		var c int
		if c, a, b = compareRun(a, b); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(a), len(b))
}

// rpmSkipSeparators drops leading bytes that only separate runs.
func rpmSkipSeparators(s string) string {
	for s != "" && !isAlnum(s[0]) && s[0] != '~' && s[0] != '^' {
		s = s[1:]
	}
	return s
}
