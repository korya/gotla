package state

import "testing"

func TestTarget(t *testing.T) {
	var empty Target
	if empty.Present() || empty.Read() != nil {
		t.Fatal("zero target")
	}
	var read bool
	target := BorrowTarget(View{}, &read)
	copyOfTarget := target
	if !target.Present() || read {
		t.Fatal("presence must not read the row")
	}
	if copyOfTarget.Read() == nil || !read {
		t.Fatal("lost shared flag on copy")
	}
	if BorrowTarget(View{7}, nil).Read()[0] != 7 {
		t.Fatal("untracked row")
	}
}
