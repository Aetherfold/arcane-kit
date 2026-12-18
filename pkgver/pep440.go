package pkgver

import (
	"cmp"
	"strings"
)

// PEP440 is a Python package version, such as "1!2.0rc1.post2.dev3+local.1".
// See https://packaging.python.org/en/latest/specifications/version-specifiers/.
//
// The fields are slices of the parsed string, so parsing does not allocate.
// Numbers stay digit strings and have no size limit.
type PEP440 struct {
	epoch   string
	release string // dot-separated numbers, as written
	pre     string // "a", "b" or "rc"
	preN    string
	post    string // number, "" when there is no post segment
	dev     string // number, "" when there is no dev segment
	local   string // as written: any case, segments separated by ".", "-" or "_"
}

// String returns the version in its normalized form.
func (v PEP440) String() string {
	var b strings.Builder
	if epoch := trimZeros(v.epoch); epoch != "" {
		b.WriteString(epoch + "!")
	}
	if v.release != "" {
		for i, n := range strings.Split(v.release, ".") {
			b.WriteString("."[:min(i, 1)] + pep440Number(n))
		}
	}
	b.WriteString(v.pre + v.preN)
	if v.post != "" {
		b.WriteString(".post" + v.post)
	}
	if v.dev != "" {
		b.WriteString(".dev" + v.dev)
	}
	separator := "+"
	for rest, more := v.local, v.local != ""; more; separator = "." {
		var segment string
		if segment, rest, more = pep440CutLocal(rest); digitsLen(segment) == len(segment) {
			segment = pep440Number(segment)
		}
		b.WriteString(separator + strings.ToLower(segment))
	}
	return b.String()
}

// Compare returns -1, 0 or +1 when v is older than, equal to or newer than
// other, using the PEP 440 ordering.
func (v PEP440) Compare(other PEP440) int {
	if c := compareDigits(v.epoch, other.epoch); c != 0 {
		return c
	}
	if c := pep440CompareRelease(v.release, other.release); c != 0 {
		return c
	}
	if rank, otherRank := v.preRank(), other.preRank(); rank != otherRank {
		return cmp.Compare(rank, otherRank)
	}
	if c := compareDigits(v.preN, other.preN); c != 0 {
		return c
	}
	if c := compareOptional(v.post, other.post, -1); c != 0 {
		return c
	}
	if c := compareOptional(v.dev, other.dev, 1); c != 0 {
		return c
	}
	return pep440CompareLocal(v.local, other.local)
}

// parse follows the grammar of the specification, ASCII only:
//
//	[v][N!]N(.N)*[{a|b|rc}[N]][.post[N]|-N][.dev[N]][+local]
//
// Letters are case-insensitive. The pre, post and dev segments take an
// optional ".", "-" or "_" before their name and before their number, and
// have spelling variants.
func (PEP440) parse(raw string) (PEP440, error) {
	s := strings.Trim(raw, " \t\n\f\r")
	if s != "" && s[0]|0x20 == 'v' {
		s = s[1:]
	}

	var epoch string
	if n := digitsLen(s); n > 0 && n < len(s) && s[n] == '!' {
		epoch, s = s[:n], s[n+1:]
	}

	n := digitsLen(s)
	for n > 0 && n+1 < len(s) && s[n] == '.' && isDigit(s[n+1]) {
		n += 1 + digitsLen(s[n+1:])
	}
	release, s := s[:n], s[n:]

	// Longer names first, so "alpha" is not read as "a" followed by "lpha".
	pre, preN, s := pep440Segment(s, "alpha", "a", "beta", "b", "preview", "pre", "rc", "c")
	switch {
	case pre == "":
	case pre[0] == 'a', pre[0] == 'b':
		pre = pre[:1]
	default:
		pre = "rc"
	}

	var post string
	if digits := digitsLen(s[min(1, len(s)):]); digits > 0 && s[0] == '-' {
		// "1.0-2" is the post-release 1.0.post2.
		post, s = pep440Number(s[1:1+digits]), s[1+digits:]
	} else {
		_, post, s = pep440Segment(s, "post", "rev", "r")
	}
	_, dev, s := pep440Segment(s, "dev")

	var local string
	hasLocal := s != "" && s[0] == '+'
	if hasLocal {
		local, s = s[1:], ""
	}
	if release == "" || s != "" || hasLocal && !pep440ValidLocal(local) {
		var none PEP440
		return none, invalid("pep440", raw, "malformed version")
	}
	return PEP440{
		epoch:   epoch,
		release: release,
		pre:     pre,
		preN:    preN,
		post:    post,
		dev:     dev,
		local:   local,
	}, nil
}

// preRank orders the pre-release segment: a < b < rc < none. A bare dev
// release (1.0.dev1) sorts before every pre-release of the same version.
func (v PEP440) preRank() int {
	switch {
	case v.pre != "":
		return strings.Index("abr", v.pre[:1])
	case v.post == "" && v.dev != "":
		return -1
	}
	return 3
}

// pep440Segment parses "[sep]name[sep][number]" off the start of s, trying
// the lower-case names in order. The number of a segment defaults to 0. When
// no name matches, name and number are empty and rest is s.
func pep440Segment(s string, names ...string) (name, number, rest string) {
	body := s
	if body != "" && isPEP440Separator(body[0]) {
		body = body[1:]
	}
	for _, name = range names {
		if !hasPrefixFold(body, name) {
			continue
		}
		body = body[len(name):]
		if body != "" && isPEP440Separator(body[0]) {
			body = body[1:]
		}
		n := digitsLen(body)
		return name, pep440Number(body[:n]), body[n:]
	}
	return "", "", s
}

// pep440Number normalizes a run of digits, where none means 0.
func pep440Number(digits string) string {
	if digits = trimZeros(digits); digits != "" {
		return digits
	}
	return "0"
}

// pep440CompareRelease compares dot-separated numbers, missing ones being 0.
func pep440CompareRelease(a, b string) int {
	if a == b {
		return 0
	}
	for a != "" || b != "" {
		na, nb := digitsLen(a), digitsLen(b)
		if c := compareDigits(a[:na], b[:nb]); c != 0 {
			return c
		}
		a, b = a[min(na+1, len(a)):], b[min(nb+1, len(b)):]
	}
	return 0
}

// compareOptional compares two numbers where "" means the segment is absent.
// An absent segment sorts by the sign of absent against a present one.
func compareOptional(a, b string, absent int) int {
	switch {
	case a == "" && b == "":
		return 0
	case a == "":
		return absent
	case b == "":
		return -absent
	}
	return compareDigits(a, b)
}

// pep440CompareLocal orders local versions: none first, then segment by
// segment with text before numbers, and shorter before longer.
func pep440CompareLocal(a, b string) int {
	if a == "" || b == "" {
		return cmp.Compare(len(a), len(b))
	}
	for {
		var x, y string
		var moreA, moreB bool
		x, a, moreA = pep440CutLocal(a)
		y, b, moreB = pep440CutLocal(b)
		if c := pep440CompareLocalSegment(x, y); c != 0 {
			return c
		}
		switch {
		case moreA != moreB:
			return boolSign(moreA)
		case !moreA:
			return 0
		}
	}
}

func pep440CompareLocalSegment(x, y string) int {
	numX, numY := digitsLen(x) == len(x), digitsLen(y) == len(y)
	switch {
	case numX && numY:
		return compareDigits(x, y)
	case numX != numY:
		return boolSign(numX)
	}
	for i := range min(len(x), len(y)) {
		// Segments are alphanumeric, so setting bit 0x20 only lowers letters.
		if cx, cy := x[i]|0x20, y[i]|0x20; cx != cy {
			return cmp.Compare(cx, cy)
		}
	}
	return cmp.Compare(len(x), len(y))
}

// pep440CutLocal splits the first segment off a local version.
func pep440CutLocal(local string) (segment, rest string, more bool) {
	for i := range len(local) {
		if isPEP440Separator(local[i]) {
			return local[:i], local[i+1:], true
		}
	}
	return local, "", false
}

// pep440ValidLocal reports whether local is alphanumeric segments with single
// separators between them.
func pep440ValidLocal(local string) bool {
	inSegment := false
	for i := range len(local) {
		switch {
		case isAlnum(local[i]):
			inSegment = true
		case inSegment && isPEP440Separator(local[i]):
			inSegment = false
		default:
			return false
		}
	}
	return inSegment
}

func isPEP440Separator(c byte) bool { return c == '.' || c == '-' || c == '_' }

// hasPrefixFold reports whether s starts with the lower-case ASCII word.
func hasPrefixFold(s, word string) bool {
	if len(s) < len(word) {
		return false
	}
	for i := range len(word) {
		if s[i]|0x20 != word[i] {
			return false
		}
	}
	return true
}
