package pkgver

import (
	"cmp"
	"strings"
)

type (
	// APK is an Alpine package version, such as "1.2.3_rc1-r0".
	//
	// A plain conversion, APK(raw), skips validation. Malformed versions still
	// compare in a stable order.
	APK string

	// apkKind is the kind of one part of an APK version. A version reads as a
	// list of parts: 1.02b_rc3-r4 is the number 1, the dotted number 02 (a
	// zero run, then the number 2), the letter b, the suffix rc, the suffix
	// number 3 and the revision 4.
	//
	// The kinds are declared from newest to oldest: where two versions that
	// are equal so far continue with parts of different kinds, the one whose
	// kind comes first here is the newer. So 1.0.1 > 1.0a > 1.0_p1 > 1.0-r1 > 1.0.
	apkKind int

	// apkReader reads an APK version part by part.
	apkReader struct {
		rest      string
		kind      apkKind // kind of the part read last, or apkMalformed once reading failed
		afterZero bool    // the part read last was a run of leading zeros
	}
)

const (
	apkStart apkKind = iota
	apkMalformed
	apkDotNumber
	apkNumber
	apkLetter
	apkSuffix
	apkSuffixNumber
	apkRevision
	apkEnd
)

// String returns the version as it was written.
func (v APK) String() string { return string(v) }

// Compare returns -1, 0 or +1 when v is older than, equal to or newer than
// other, using the apk-tools ordering.
func (v APK) Compare(other APK) int {
	if v == other {
		return 0
	}
	a, b := apkReader{rest: string(v)}, apkReader{rest: string(other)}
	for {
		kindA, valueA := a.next()
		kindB, valueB := b.next()
		switch {
		case kindA == kindB && (kindA == apkEnd || kindA == apkMalformed):
			return 0
		case kindA == kindB && valueA != valueB:
			return cmp.Compare(valueA, valueB)
		case kindA == kindB:
			continue
		// The versions continue differently. A pre-release suffix makes its
		// version the older one, whatever the other continues with.
		case kindA == apkSuffix && valueA < 0:
			return -1
		case kindB == apkSuffix && valueB < 0:
			return 1
		}
		return cmp.Compare(kindB, kindA)
	}
}

func (APK) parse(raw string) (APK, error) {
	r := apkReader{rest: raw}
	for r.kind != apkEnd && r.kind != apkMalformed {
		r.next()
	}
	if raw == "" || r.kind != apkEnd {
		return "", invalid("apk", raw, "malformed version")
	}
	return APK(raw), nil
}

// next reads the next part and returns its kind and its value for ordering.
func (r *apkReader) next() (apkKind, int) {
	r.kind = r.nextKind()
	switch r.kind {
	case apkDotNumber:
		// Leading zeros make a dotted number read like a fraction: the more
		// zeros, the smaller (1.02 < 1.2). The digits after them follow as a
		// number of their own.
		if zeros := len(r.rest) - len(trimZeros(r.rest)); zeros > 0 {
			r.rest, r.afterZero = r.rest[zeros:], true
			return r.kind, -zeros
		}
		return r.kind, r.number()
	case apkNumber, apkSuffixNumber, apkRevision:
		return r.kind, r.number()
	case apkLetter:
		letter := r.rest[0]
		r.rest = r.rest[1:]
		return r.kind, int(letter)
	case apkSuffix:
		value, length := apkSuffixValue(r.rest)
		if length == 0 {
			// An unknown suffix orders like the latest pre-release, and
			// nothing can follow it.
			r.kind = apkMalformed
			return apkSuffix, -1
		}
		r.rest = r.rest[length:]
		return r.kind, value
	case apkStart, apkMalformed, apkEnd:
	}
	return r.kind, 0
}

// nextKind works out the kind of the part at the start of rest from the part
// before it, and consumes the separator that introduces it.
func (r *apkReader) nextKind() apkKind {
	prev, afterZero := r.kind, r.afterZero
	r.afterZero = false
	switch {
	case prev == apkStart:
		return apkNumber
	case prev == apkMalformed || prev == apkEnd:
		return prev
	case r.rest == "":
		return apkEnd
	case afterZero:
		return apkNumber
	}

	c := r.rest[0]
	kind, separator := apkMalformed, 1
	switch {
	case (prev == apkNumber || prev == apkDotNumber) && c >= 'a' && c <= 'z':
		kind, separator = apkLetter, 0
	case prev == apkLetter && isDigit(c):
		kind, separator = apkNumber, 0
	case prev == apkSuffix && isDigit(c):
		kind, separator = apkSuffixNumber, 0
	case c == '.':
		kind = apkDotNumber
	case c == '_':
		kind = apkSuffix
	case strings.HasPrefix(r.rest, "-r"):
		kind, separator = apkRevision, 2
	}
	r.rest = r.rest[separator:]

	// Kinds only move forward, except that dotted numbers chain, digits may
	// follow a letter and suffixes chain.
	chains := kind == apkDotNumber && prev == apkNumber ||
		kind == apkNumber && prev == apkLetter ||
		kind == apkSuffix && prev == apkSuffixNumber
	if kind < prev && !chains {
		return apkMalformed
	}
	return kind
}

// number reads a run of digits, which may be empty, as a number.
func (r *apkReader) number() int {
	n := digitsLen(r.rest)
	value := 0
	for i := range n {
		value = value*10 + int(r.rest[i]-'0')
	}
	r.rest = r.rest[n:]
	return value
}

// apkSuffixValue matches a known suffix at the start of s. Pre-release
// suffixes (alpha, beta, pre, rc) are negative, so they sort before the bare
// version; the others (cvs, svn, git, hg, p) come after it.
func apkSuffixValue(s string) (value, length int) {
	suffix := ""
	switch {
	case s == "":
	case s[0] == 'a':
		suffix, value = "alpha", -4
	case s[0] == 'b':
		suffix, value = "beta", -3
	case s[0] == 'r':
		suffix, value = "rc", -1
	case s[0] == 'c':
		suffix, value = "cvs", 0
	case s[0] == 's':
		suffix, value = "svn", 1
	case s[0] == 'g':
		suffix, value = "git", 2
	case s[0] == 'h':
		suffix, value = "hg", 3
	case strings.HasPrefix(s, "pre"):
		return -2, 3
	case s[0] == 'p':
		return 4, 1
	}
	if suffix == "" || !strings.HasPrefix(s, suffix) {
		return 0, 0
	}
	return value, len(suffix)
}
