package temporal

// A full block occupies 32 KiB for vertices and 16 KiB for transitions
// on 64-bit platforms. Only the first block grows by copying records.
const blockSize = 2048

type blocks[T any] struct {
	data [][]T
	n    int
}

func (b *blocks[T]) append(v T) {
	if b.n == 0 {
		b.data = append(b.data, make([]T, 4))
	} else if b.n%blockSize == 0 {
		b.data = append(b.data, make([]T, blockSize))
	} else if b.n < blockSize && b.n == len(b.data[0]) {
		first := make([]T, 2*b.n)
		copy(first, b.data[0])
		b.data[0] = first
	}
	*b.at(b.n) = v
	b.n++
}

// A pointer into the first block is valid only until the next append.
func (b *blocks[T]) at(i int) *T {
	return &b.data[i/blockSize][i%blockSize]
}
