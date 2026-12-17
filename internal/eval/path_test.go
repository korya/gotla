package eval

import (
	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/value"
	"testing"
)

func pathFixture(n int, directed bool, edges func(int, int) bool) *Worker {
	code := &p.Program{Composite: true, Args: []int{0, 1, 2, 3}, Code: make([]p.Instr, 5)}
	w := New(code)
	code.Code[4] = p.Instr{Op: p.UndirectedPath, B: 4}
	if directed {
		code.Code[4].Op = p.DirectedPath
	}
	var nodes, links []value.Word
	for i := range n {
		nodes = append(nodes, value.Int(i))
		for j := range n {
			if !edges(i, j) {
				continue
			}
			pair := []value.Word{value.Int(i), value.Int(j)}
			if directed {
				links = append(links, w.Pool.Tuple(pair))
			} else {
				links = append(links, w.Pool.Set(pair))
			}
		}
	}
	code.Code[0].Value = w.Pool.Set(nodes)
	code.Code[1].Value = w.Pool.Set(links)
	return w
}

// Compare all labeled graphs on three vertices with transitive closure.
func TestPath(t *testing.T) {
	for _, directed := range []bool{true, false} {
		for mask := range 512 {
			var reach [3][3]bool
			w := pathFixture(3, directed, func(i, j int) bool {
				edge := mask&(1<<(3*i+j)) != 0
				if i == j || edge {
					reach[i][j] = true
					if !directed {
						reach[j][i] = true
					}
				}
				return edge
			})
			for k := range 3 {
				for i := range 3 {
					for j := range 3 {
						reach[i][j] = reach[i][j] || reach[i][k] && reach[k][j]
					}
				}
			}
			for i := range 3 {
				for j := range 3 {
					w.code.Code[2].Value = value.Int(i)
					w.code.Code[3].Value = value.Int(j)
					if got := w.get(4, nil); got != value.Bool(reach[i][j]) {
						t.Fatalf("directed=%v mask=%d %d -> %d got %d", directed, mask, i, j, got)
					}
				}
			}
		}
	}
}
func BenchmarkPath(b *testing.B) {
	w := pathFixture(32, true, func(i, j int) bool { return i+1 == j })
	w.code.Code[3].Value = value.Int(31)
	for b.Loop() {
		if w.get(4, nil) != value.True {
			b.Fatal("missing path")
		}
	}
}
