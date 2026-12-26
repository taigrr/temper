package hid

import "testing"

func TestMatches(t *testing.T) {
	ids := []ID{{Vendor: 0x0c45, Product: 0x7401}}
	if !matches(ids, 0x0c45, 0x7401) {
		t.Fatal("expected match")
	}
	if matches(ids, 0x0c45, 0x7402) || matches(nil, 0x0c45, 0x7401) {
		t.Fatal("unexpected match")
	}
}
