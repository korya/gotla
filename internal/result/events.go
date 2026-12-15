package result

import (
	"bytes"
	"errors"
)

const MaxOutput = 8 << 20

var ErrOutput = errors.New("output-limit")

// Events owns complete single-line TLA+ spellings. A block holds whole
// events so even an aborted run needs no reassembly before delivery.
type Events struct {
	blocks [][]byte
	size   int
}

func (e *Events) Append(text string, quoted int) error {
	// The first element costs two brackets, subsequent ones one comma.
	extra := 1
	if e.size == 0 {
		extra++
	}
	if quoted < 2 || quoted > MaxOutput-e.size-extra {
		return ErrOutput
	}
	n := len(text) + 1
	if len(e.blocks) == 0 || cap(e.blocks[len(e.blocks)-1])-len(e.blocks[len(e.blocks)-1]) < n {
		e.blocks = append(e.blocks, make([]byte, 0, max(n, 32<<10)))
	}
	j := len(e.blocks) - 1
	e.blocks[j] = append(append(e.blocks[j], text...), '\n')
	e.size += extra + quoted
	return nil
}

func (e *Events) Each(visit func([]byte) error) error {
	for _, b := range e.blocks {
		for len(b) > 0 {
			val, tail, _ := bytes.Cut(b, []byte{'\n'})
			if err := visit(val); err != nil {
				return err
			}
			b = tail
		}
	}
	return nil
}
func (e *Events) Empty() bool { return e == nil || e.size == 0 }
