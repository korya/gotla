package eval

import (
	"slices"

	p "github.com/korya/gotla/internal/program"
	"github.com/korya/gotla/internal/state"
	"github.com/korya/gotla/internal/value"
)

// A walk of one node witnesses reflexivity. A longer witness never
// needs repeated nodes. Ignore edges outside the quantified node set.
func (w *Worker) path(id int, i p.Instr, from state.View) bool {
	a := w.code.Args[i.A:i.B]
	nodes := w.items(id, w.get(a[0], from), value.Set)
	if len(nodes) == 0 {
		return false
	}
	start, end := w.get(a[2], from), w.get(a[3], from)
	src, ok := slices.BinarySearchFunc(nodes, start, w.Pool.Compare)
	if !ok {
		return false
	}
	dst, ok := slices.BinarySearchFunc(nodes, end, w.Pool.Compare)
	if !ok || src == dst {
		return ok
	}
	edges := w.items(id, w.get(a[1], from), value.Set)
	seen := make([]bool, len(nodes))
	seen[src] = true
	queue := []int{src}
	for len(queue) > 0 {
		v := nodes[queue[0]]
		queue = queue[1:]
		for _, edge := range edges {
			w.poll()
			var u value.Word
			if i.Op == p.DirectedPath {
				if !w.Pool.Sequence(edge) {
					continue
				}
				pair := w.Pool.Items(edge)
				if len(pair) != 4 || !w.equal(v, pair[1]) {
					continue
				}
				u = pair[3]
			} else {
				if value.KindOf(edge) != value.Set {
					continue
				}
				pair := w.Pool.Items(edge)
				if len(pair) != 2 {
					continue
				}
				switch {
				case w.equal(v, pair[0]):
					u = pair[1]
				case w.equal(v, pair[1]):
					u = pair[0]
				default:
					continue
				}
			}
			j, ok := slices.BinarySearchFunc(nodes, u, w.Pool.Compare)
			if !ok || seen[j] {
				continue
			}
			if j == dst {
				return true
			}
			seen[j] = true
			queue = append(queue, j)
		}
	}
	return false
}
