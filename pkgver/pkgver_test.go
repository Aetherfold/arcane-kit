package pkgver

import (
	"errors"
	"slices"
	"testing"
)

type (
	orderCase struct {
		a, b string
		want int
	}
	validCase struct {
		raw   string
		valid bool
	}
)

func TestAPK(t *testing.T) {
	testFormat[APK](t,
		[]orderCase{
			{a: "1.2.3", b: "1.2.3", want: 0},
			{a: "1.0.4-r3", b: "1.0.4-r4", want: -1},
			{a: "1.2.3-r10", b: "1.2.3-r9", want: 1},
			{a: "1.1_alpha1", b: "1.1", want: -1},
			{a: "1.3_alpha", b: "1.3_alpha2", want: -1},
			{a: "1.1_rc1", b: "1.1_pre2", want: 1},
			{a: "1.1_p1", b: "1.1", want: 1},
			{a: "1.1_git2", b: "1.1_p1", want: -1},
			{a: "1.0b", b: "1.0a", want: 1},
			{a: "1.0", b: "1.0a", want: -1},
			{a: "1.01", b: "1.1", want: -1},
			{a: "1.10", b: "1.9", want: 1},
			{a: "2.34", b: "0.1.0_alpha", want: 1},
			{a: "1.2", b: "1.2.0", want: -1},
		},
		[]validCase{
			{raw: "1.2.3", valid: true},
			{raw: "1.2.3_alpha1", valid: true},
			{raw: "0.1.0_alpha_pre2", valid: true},
			{raw: "1.0b-r12", valid: true},
			{raw: "", valid: false},
			{raw: "1.0bc", valid: false},
			{raw: "1.0!", valid: false},
			{raw: "1.0_foo", valid: false},
			{raw: "1.0_", valid: false},
			{raw: "1.0-1", valid: false},
			{raw: "1.0-r1_rc1", valid: false},
		},
	)
}

func TestDeb(t *testing.T) {
	testFormat[Deb](t,
		[]orderCase{
			{a: "1.2.3", b: "1.2.3", want: 0},
			{a: "1.2.3", b: "0:1.2.3", want: 0},
			{a: "1:1.0", b: "2.0", want: 1},
			{a: "7.6p2-4", b: "7.6-0", want: 1},
			{a: "1.0.3-3", b: "1.0-1", want: 1},
			{a: "1.3", b: "1.2.2-2", want: 1},
			{a: "6.4.052", b: "6.4.52", want: 0},
			{a: "6.4.52", b: "6.5.1", want: -1},
			{a: "1.0~rc1", b: "1.0", want: -1},
			{a: "1.0~rc1", b: "1.0~~", want: 1},
			{a: "1.0-1+deb12u1", b: "1.0-1", want: 1},
			{a: "1.0a", b: "1.0+", want: -1},
			{a: "1.0-9", b: "1.0-10", want: -1},
			{a: "99999999999999999999999", b: "100000000000000000000000", want: -1},
			{a: "2:7.4.052-1ubuntu3", b: "2:7.4.052-1ubuntu3.1", want: -1},
		},
		[]validCase{
			{raw: "1.2.3", valid: true},
			{raw: " 2:7.4.052-1ubuntu3.1 ", valid: true},
			{raw: "6.0-4.el6.x86_64", valid: true},
			{raw: "1.0-2-3", valid: true},
			{raw: "", valid: false},
			{raw: "A:1.2.3", valid: false},
			{raw: "-1:1.2.3", valid: false},
			{raw: "2:-1ubuntu3.1", valid: false},
			{raw: "2:A7.4.052-1ubuntu3.1", valid: false},
			{raw: "2:7.4.!052-1ubuntu3.1", valid: false},
			{raw: "7.4.052-!1ubuntu3.1", valid: false},
		},
	)

	got, err := Parse[Deb]("2:1.0-2-3")
	if want := (Deb{Epoch: 2, Upstream: "1.0-2", Revision: "3"}); err != nil || got != want {
		t.Errorf("Parse[Deb] = %+v, %v, want %+v", got, err, want)
	}
}

func TestRPM(t *testing.T) {
	testFormat[RPM](t,
		[]orderCase{
			{a: "1.0", b: "1.0", want: 0},
			{a: "1.0", b: "2.0", want: -1},
			{a: "2.0.1", b: "2.0", want: 1},
			{a: "5.5p10", b: "5.5p1", want: 1},
			{a: "10xyz", b: "10.1xyz", want: -1},
			{a: "xyz.4", b: "8", want: -1},
			{a: "1.0010", b: "1.9", want: 1},
			{a: "1.05", b: "1.5", want: 0},
			{a: "2_0", b: "2.0", want: 0},
			{a: "1.0~rc1", b: "1.0", want: -1},
			{a: "1.0~rc1", b: "1.0~rc2", want: -1},
			{a: "1.0^git1", b: "1.0", want: 1},
			{a: "1.0^git1", b: "1.0.1", want: -1},
			{a: "1.0~rc1^git1", b: "1.0~rc1", want: 1},
			{a: "1:1.0-1", b: "2.0-1", want: 1},
			{a: "(none):1.0-1", b: "0:1.0-1", want: 0},
			{a: "1.0-1.el9", b: "1.0-2.el9", want: -1},
			{a: "1.0-99999999999999999999999", b: "1.0-100000000000000000000000", want: -1},
		},
		[]validCase{
			{raw: "1.0-1.el9_4.x86_64", valid: true},
			{raw: "0:", valid: false},
			{raw: "", valid: false},
			{raw: "A:1.0", valid: false},
		},
	)

	got, err := Parse[RPM]("3:1.0-2-3")
	if want := (RPM{Epoch: 3, Version: "1.0", Release: "2-3"}); err != nil || got != want {
		t.Errorf("Parse[RPM] = %+v, %v, want %+v", got, err, want)
	}
}

func TestPacman(t *testing.T) {
	testFormat[Pacman](t,
		[]orderCase{
			{a: "1.0-1", b: "1.0-1", want: 0},
			{a: "1.0-1", b: "1.0-2", want: -1},
			{a: "1.0-1", b: "1.0", want: 0},
			{a: "1.0-10", b: "1.0-9", want: 1},
			{a: "1:1.0-1", b: "2.0-1", want: 1},
			{a: "1.0a-1", b: "1.0-1", want: -1},
			{a: "1.0.1-1", b: "1.0-1", want: 1},
			{a: "1.0alpha-1", b: "1.0beta-1", want: -1},
			{a: "1.0.a-1", b: "1.0.1-1", want: -1},
			{a: "1.010-1", b: "1.9-1", want: 1},
			{a: "1.01-1", b: "1.1-1", want: 0},
			{a: "1..0-1", b: "1.0-1", want: 1},
			{a: "1.0.-1", b: "1.0-1", want: 1},
			{a: "1.0-1.1", b: "1.0-1", want: 1},
			{a: "99999999999999999999999-1", b: "100000000000000000000000-1", want: -1},
		},
		[]validCase{
			{raw: "1.0-1", valid: true},
			{raw: "2:1.0.r5.gabc_1+2-3.1", valid: true},
			{raw: "1.0", valid: true},
			{raw: "", valid: false},
			{raw: "-1", valid: false},
			{raw: "1.0-", valid: false},
			{raw: "1-2-3", valid: false},
			{raw: "a:1.0-1", valid: false},
			{raw: "1.0 beta-1", valid: false},
			{raw: "1/0-1", valid: false},
		},
	)
}

func TestPEP440(t *testing.T) {
	testFormat[PEP440](t,
		[]orderCase{
			{a: "1.0", b: "1.0.0", want: 0},
			{a: "v1.0", b: " 1.0 ", want: 0},
			{a: "1.0", b: "0!1.0", want: 0},
			{a: "1!1.0", b: "2.0", want: 1},
			{a: "1.10", b: "1.9", want: 1},
			{a: "1.0.1", b: "1.0", want: 1},
			{a: "1.0.dev1", b: "1.0a1", want: -1},
			{a: "1.0a1.dev1", b: "1.0a1", want: -1},
			{a: "1.0a2", b: "1.0b1", want: -1},
			{a: "1.0b1", b: "1.0rc1", want: -1},
			{a: "1.0rc1", b: "1.0", want: -1},
			{a: "1.0-ALPHA.1", b: "1.0a1", want: 0},
			{a: "1.0c1", b: "1.0preview1", want: 0},
			{a: "1.0a", b: "1.0a0", want: 0},
			{a: "1.0", b: "1.0.post1", want: -1},
			{a: "1.0-1", b: "1.0.post1", want: 0},
			{a: "1.0.r2", b: "1.0.post10", want: -1},
			{a: "1.0.post1.dev1", b: "1.0.post1", want: -1},
			{a: "1.0.post1.dev1", b: "1.0", want: 1},
			{a: "1.0", b: "1.0+local", want: -1},
			{a: "1.0+abc", b: "1.0+5", want: -1},
			{a: "1.0+9", b: "1.0+10", want: -1},
			{a: "1.0+abc", b: "1.0+abc.1", want: -1},
			{a: "1.0+Ubuntu-01", b: "1.0+ubuntu.1", want: 0},
			{a: "1.0+local", b: "1.0.post1", want: -1},
			{a: "99999999999999999999999", b: "100000000000000000000000", want: -1},
		},
		[]validCase{
			{raw: "1.0", valid: true},
			{raw: "2024.12.17", valid: true},
			{raw: "1!2.0rc1.post2.dev3+local.1", valid: true},
			{raw: "1.0.DEV", valid: true},
			{raw: "", valid: false},
			{raw: "abc", valid: false},
			{raw: "1.0+", valid: false},
			{raw: "1.0+ ", valid: false},
			{raw: "1.0+a.", valid: false},
			{raw: "1.0a.", valid: true},
			{raw: "1.0alpha-.post_-dev.+A", valid: true},
			{raw: "1.0alph", valid: false},
			{raw: "1.0.", valid: false},
			{raw: "!1.0", valid: false},
			{raw: "1.0+a..b", valid: false},
			{raw: "1.0.x", valid: false},
			{raw: "1.0a1b2", valid: false},
			{raw: "==1.0", valid: false},
		},
	)

	got, err := Parse[PEP440](" V01!1.00-Preview_2-3.DEV+Ab_01 ")
	if want := "1!1.0rc2.post3.dev0+ab.1"; err != nil || got.String() != want {
		t.Errorf("Parse[PEP440] = %q, %v, want %q", got, err, want)
	}
}

func TestSort(t *testing.T) {
	got := []Deb{{Upstream: "1.10"}, {Epoch: 1, Upstream: "0.1"}, {Upstream: "1.9"}}
	slices.SortFunc(got, Deb.Compare)
	want := []Deb{{Upstream: "1.9"}, {Upstream: "1.10"}, {Epoch: 1, Upstream: "0.1"}}
	if !slices.Equal(got, want) {
		t.Errorf("sorted = %v, want %v", got, want)
	}
}

// testFormat checks every ordering in both directions, and that parsing
// accepts, rejects and round-trips as expected.
func testFormat[V Version[V]](t *testing.T, orders []orderCase, valids []validCase) {
	t.Helper()

	for _, tc := range orders {
		if got, err := Compare[V](tc.a, tc.b); err != nil || got != tc.want {
			t.Errorf("Compare(%q, %q) = %d, %v, want %d", tc.a, tc.b, got, err, tc.want)
		}
		if got, err := Compare[V](tc.b, tc.a); err != nil || got != -tc.want {
			t.Errorf("Compare(%q, %q) = %d, %v, want %d", tc.b, tc.a, got, err, -tc.want)
		}
	}

	for _, tc := range valids {
		v, err := Parse[V](tc.raw)
		if (err == nil) != tc.valid || Valid[V](tc.raw) != tc.valid {
			t.Errorf("Parse(%q) error = %v, want valid = %t", tc.raw, err, tc.valid)
			continue
		}
		if err != nil {
			if !errors.Is(err, ErrInvalidVersion) {
				t.Errorf("Parse(%q) error = %v, want ErrInvalidVersion", tc.raw, err)
			}
			continue
		}
		if again, parseErr := Parse[V](v.String()); parseErr != nil || again.Compare(v) != 0 {
			t.Errorf("Parse(%q).String() = %q does not round-trip: %v", tc.raw, v, parseErr)
		}
	}
}
