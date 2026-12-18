package pkgver

import "testing"

func BenchmarkAPK(b *testing.B) {
	benchFormat[APK](b, "1.2.3_rc1-r4", "1.2.3_rc1-r10")
}

func BenchmarkDeb(b *testing.B) {
	benchFormat[Deb](b, "2:7.4.052-1ubuntu3.1", "2:7.4.052-1ubuntu3.2")
}

func BenchmarkRPM(b *testing.B) {
	benchFormat[RPM](b, "1:3.0.7-27.el9_4.x86_64", "1:3.0.7-28.el9_4.x86_64")
}

func BenchmarkPacman(b *testing.B) {
	benchFormat[Pacman](b, "1:2.42.r5.gabc-3", "1:2.42.r5.gabc-10")
}

func BenchmarkPEP440(b *testing.B) {
	benchFormat[PEP440](b, "1!2.10.3rc1.post2.dev3+local.1", "1!2.10.3rc1.post2.dev3+local.2")
}

func benchFormat[V Version[V]](b *testing.B, x, y string) {
	b.Run("Parse", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := Parse[V](x); err != nil {
				b.Fatal(err)
			}
		}
	})
	vx, _ := Parse[V](x)
	vy, _ := Parse[V](y)
	b.Run("Compare", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if vx.Compare(vy) != -1 {
				b.Fatal("unexpected order")
			}
		}
	})
}
