// Package bench compares seqdiff with GNU diff and importable Go diffs on
// line sequences. It is a separate module so the library keeps no
// dependency on the competitors. Run on a linux/amd64 host:
//
//	GOOS=linux GOARCH=amd64 go test -exec "offload exec --host H" -bench . -benchmem -count 5
package bench

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/go-deltasync/seqdiff"
	"github.com/hexops/gotextdiff/myers"
	"github.com/sergi/go-diff/diffmatchpatch"
)

type rng uint64

func (r *rng) next() uint64 {
	*r ^= *r << 13
	*r ^= *r >> 7
	*r ^= *r << 17
	return uint64(*r)
}

// mutate deletes, replaces or inserts lines, each with probability 1/rate.
func mutate(src []string, rate uint64, seed rng) []string {
	r := seed
	out := make([]string, 0, len(src)+len(src)/int(rate)+1)
	for _, l := range src {
		if r.next()%rate != 0 {
			out = append(out, l)
			continue
		}
		switch r.next() % 3 {
		case 0: // delete
		case 1:
			out = append(out, l+" // changed")
		default:
			out = append(out, l, "inserted "+l)
		}
	}
	return out
}

func random(n, alphabet int, seed rng) []string {
	r := seed
	out := make([]string, n)
	for i := range out {
		out[i] = "line " + string(rune('a'+int(r.next()%uint64(alphabet))))
	}
	return out
}

func unique(n int, tag string) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = tag + strings.Repeat("x", i%7) + string(rune('A'+i%26)) + itoa(i)
	}
	return out
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b [20]byte
	p := len(b)
	for ; i > 0; i /= 10 {
		p--
		b[p] = byte('0' + i%10)
	}
	return string(b[p:])
}

func readLines(tb testing.TB, rel string) []string {
	tb.Helper()
	p := filepath.Join(runtime.GOROOT(), rel)
	data, err := os.ReadFile(p)
	if err != nil { // the binary was built elsewhere: ask the host's go
		if out, e := exec.Command("go", "env", "GOROOT").Output(); e == nil {
			p = filepath.Join(strings.TrimSpace(string(out)), rel)
			data, err = os.ReadFile(p)
		}
	}
	if err != nil {
		tb.Skipf("no %s: %v", p, err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

type pair struct {
	name string
	a, b []string
}

func cases(tb testing.TB) []pair {
	srv := readLines(tb, "src/net/http/server.go")
	big := readLines(tb, "src/cmd/compile/internal/ssa/rewriteAMD64.go")
	return []pair{
		{"real-server.go-2pct", srv, mutate(srv, 50, 1)},
		{"real-server.go-20pct", srv, mutate(srv, 5, 2)},
		{"real-rewriteAMD64-1pct", big, mutate(big, 100, 3)},
		{"random-4sym-5k", random(5000, 4, 4), random(5000, 4, 5)},
		{"unrelated-3k", unique(3000, "a"), unique(3000, "b")},
	}
}

func eq(x, y string) bool { return x == y }
func key(s string) string { return s }

func write(tb testing.TB, dir, name string, l []string) string {
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(strings.Join(l, "\n")+"\n"), 0o644); err != nil {
		tb.Fatal(err)
	}
	return p
}

func gnuDiff(tb testing.TB) string {
	for _, n := range []string{"gdiff", "diff"} {
		p, err := exec.LookPath(n)
		if err != nil {
			continue
		}
		out, _ := exec.Command(p, "--version").Output()
		if strings.Contains(string(out), "GNU diffutils") {
			return p
		}
	}
	tb.Skip("GNU diff not installed")
	return ""
}

func BenchmarkSeqdiffMyers(b *testing.B) {
	for _, c := range cases(b) {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := seqdiff.Myers(c.a, c.b, eq, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkSeqdiffMyersKeyed(b *testing.B) {
	for _, c := range cases(b) {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := seqdiff.MyersKeyed(c.a, c.b, key, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkSeqdiffPatience(b *testing.B) {
	for _, c := range cases(b) {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if _, err := seqdiff.Patience(c.a, c.b, key, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkGNUdiff times a whole process (fork, read, diff, exit), which is
// what a caller of diff pays; the start-up is about 1 ms.
func BenchmarkGNUdiff(b *testing.B) {
	d := gnuDiff(b)
	for _, mode := range []string{"default", "minimal"} {
		for _, c := range cases(b) {
			b.Run(mode+"/"+c.name, func(b *testing.B) {
				dir := b.TempDir()
				fa, fb := write(b, dir, "a", c.a), write(b, dir, "b", c.b)
				args := []string{fa, fb}
				if mode == "minimal" {
					args = []string{"--minimal", fa, fb}
				}
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					err := exec.Command(d, args...).Run()
					if ee, ok := err.(*exec.ExitError); err != nil && (!ok || ee.ExitCode() != 1) {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// BenchmarkDiffmatchpatch is github.com/sergi/go-diff in line mode.
func BenchmarkDiffmatchpatch(b *testing.B) {
	for _, c := range cases(b) {
		b.Run(c.name, func(b *testing.B) {
			x, y := strings.Join(c.a, "\n")+"\n", strings.Join(c.b, "\n")+"\n"
			dmp := diffmatchpatch.New()
			dmp.DiffTimeout = 0
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				ca, cb, lines := dmp.DiffLinesToChars(x, y)
				_ = lines
				dmp.DiffMain(ca, cb, false)
			}
		})
	}
}

// BenchmarkGotextdiffMyers is github.com/hexops/gotextdiff/myers.
func BenchmarkGotextdiffMyers(b *testing.B) {
	for _, c := range cases(b) {
		b.Run(c.name, func(b *testing.B) {
			x, y := strings.Join(c.a, "\n")+"\n", strings.Join(c.b, "\n")+"\n"
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				myers.ComputeEdits("a", x, y)
			}
		})
	}
}
