// Package pkgver parses and compares package versions: Alpine ([APK]),
// Debian ([Deb]), RPM ([RPM]), Arch Linux ([Pacman]) and Python ([PEP440]).
//
// Each format is its own type, so versions of different formats cannot be
// compared by accident. The generic helpers pick the format by type argument:
//
//	v, err := pkgver.Parse[pkgver.Deb]("1:2.36-9+deb12u4")
//	older, err := pkgver.Compare[pkgver.RPM]("1.0-1.el9", "1.0-2.el9")
//	ok := pkgver.Valid[pkgver.APK]("1.2.3-r0")
//
// Compare methods plug into the standard library as they are, for example
// slices.SortFunc(versions, pkgver.Deb.Compare).
package pkgver

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type (
	// Version is the set of package version formats: [APK], [Deb], [RPM],
	// [Pacman] and [PEP440].
	Version[V any] interface {
		fmt.Stringer
		// Compare returns -1, 0 or +1 when the version is older than, equal to
		// or newer than other.
		Compare(other V) int
		parse(raw string) (V, error)
	}

	// parseError is built without formatting, so rejecting a version is cheap.
	parseError struct {
		format, raw, reason string
	}
)

// ErrInvalidVersion reports that a string is not a valid version in the
// requested format.
var ErrInvalidVersion = errors.New("invalid package version")

// Parse parses raw as a version of format V.
func Parse[V Version[V]](raw string) (V, error) {
	var format V
	return format.parse(raw)
}

// Valid reports whether raw is a valid version of format V.
func Valid[V Version[V]](raw string) bool {
	_, err := Parse[V](raw)
	return err == nil
}

// Compare parses a and b as versions of format V and returns -1, 0 or +1 when
// a is older than, equal to or newer than b.
func Compare[V Version[V]](a, b string) (int, error) {
	va, err := Parse[V](a)
	if err != nil {
		return 0, err
	}
	vb, err := Parse[V](b)
	if err != nil {
		return 0, err
	}
	return va.Compare(vb), nil
}

func (e *parseError) Error() string {
	return ErrInvalidVersion.Error() + ": " + e.format + " " + strconv.Quote(e.raw) + ": " + e.reason
}

func (*parseError) Unwrap() error { return ErrInvalidVersion }

func invalid(format, raw, reason string) error {
	return &parseError{format: format, raw: raw, reason: reason}
}

// cutEpoch splits an optional "epoch:" prefix off raw.
func cutEpoch(raw string) (epoch int, rest string, ok bool) {
	colon := strings.IndexByte(raw, ':')
	if colon < 0 {
		return 0, raw, true
	}
	for i := range colon {
		digit := int(raw[i] - '0')
		if !isDigit(raw[i]) || epoch > (math.MaxInt32-digit)/10 {
			return 0, "", false
		}
		epoch = epoch*10 + digit
	}
	return epoch, raw[colon+1:], colon > 0
}

// joinEVR formats "[epoch:]version[-release]".
func joinEVR(epoch int, version, release string) string {
	if epoch > 0 {
		version = strconv.Itoa(epoch) + ":" + version
	}
	if release != "" {
		version += "-" + release
	}
	return version
}

// trimZeros drops the leading zeros of a run of digits.
func trimZeros(digits string) string {
	for digits != "" && digits[0] == '0' {
		digits = digits[1:]
	}
	return digits
}

// compareDigits compares two runs of digits as numbers of any size.
func compareDigits(a, b string) int {
	a, b = trimZeros(a), trimZeros(b)
	if len(a) != len(b) {
		return cmp.Compare(len(a), len(b))
	}
	return strings.Compare(a, b)
}

// compareRun splits the leading run of digits or of letters off a and b,
// whichever kind a starts with, and compares the two runs. Digits compare as
// numbers and are newer than letters. Both strings must start with a digit or
// a letter.
func compareRun(a, b string) (c int, restA, restB string) {
	if isDigit(a[0]) {
		na, nb := digitsLen(a), digitsLen(b)
		if nb == 0 {
			return 1, a[na:], b
		}
		return compareDigits(a[:na], b[:nb]), a[na:], b[nb:]
	}
	na, nb := alphaLen(a), alphaLen(b)
	if nb == 0 {
		return -1, a[na:], b
	}
	return strings.Compare(a[:na], b[:nb]), a[na:], b[nb:]
}

// boolSign returns +1 for true and -1 for false.
func boolSign(b bool) int {
	if b {
		return 1
	}
	return -1
}

// digitsLen returns the length of the leading run of digits of s.
func digitsLen(s string) int {
	n := 0
	for n < len(s) && isDigit(s[n]) {
		n++
	}
	return n
}

// alphaLen returns the length of the leading run of letters of s.
func alphaLen(s string) int {
	n := 0
	for n < len(s) && isAlpha(s[n]) {
		n++
	}
	return n
}

func isDigit(c byte) bool { return c-'0' <= 9 }

func isAlpha(c byte) bool { return c|0x20-'a' <= 'z'-'a' }

func isAlnum(c byte) bool { return isDigit(c) || isAlpha(c) }

// onlyChars reports whether s holds only ASCII alphanumerics and bytes of extra.
func onlyChars(s, extra string) bool {
	for i := range len(s) {
		if !isAlnum(s[i]) && strings.IndexByte(extra, s[i]) < 0 {
			return false
		}
	}
	return true
}
