package foundry

import "testing"

func TestParsePropertyHostRejectsPath(t *testing.T) {
	_, err := ParsePropertyHost("example.com/path")
	if err == nil {
		t.Fatal("expected error for path in property")
	}
}
