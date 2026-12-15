// Package value represents immutable scalar TLA+ values. The low bits
// distinguish integers, Booleans and program-local interned strings.
package value

import "strconv"

type Word uint64

const (
	False  Word = 1
	True   Word = 5
	MaxInt      = 1<<61 - 1
	MinInt      = -1 << 61
)

func Integer(n int64) (Word, bool) { return Word(n) << 2, n >= MinInt && n <= MaxInt }
func (v Word) Int() (int64, bool)  { return int64(v) >> 2, v&3 == 0 }
func (v Word) Boolean() bool       { return v == True || v == False }
func Bool(v bool) Word {
	if v {
		return True
	}
	return False
}

func String(id uint32) Word { return Word(id)<<2 | 2 }
func (v Word) Text(literals []string) string {
	switch v {
	case True:
		return "TRUE"
	case False:
		return "FALSE"
	}
	if n, ok := v.Int(); ok {
		return strconv.FormatInt(n, 10)
	}
	return strconv.Quote(literals[v>>2])
}

func (v Word) SameType(w Word) bool { return v&3 == w&3 }

// Hash is an index hint only. Equality always compares every tagged word.
func Hash(row []Word) uint64 {
	h := uint64(len(row))
	for _, v := range row {
		h = (h ^ uint64(v)) * 0x9e3779b97f4a7c15
		h ^= h >> 31
	}
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	return h ^ (h >> 31)
}
