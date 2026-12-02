package render

import "testing"

func TestNormalizeExcludes(t *testing.T) {
	got := NormalizeExcludes([]string{" drafts/ ", "./CHANGELOG.md", "drafts", "", "  ", "docs\\*.dbml"})
	want := []string{"drafts", "CHANGELOG.md", "docs/*.dbml"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestExcluded(t *testing.T) {
	patterns := NormalizeExcludes([]string{"drafts", "CHANGELOG.md", "sub/*.dbml", "notes"})
	cases := []struct {
		rel  string
		want bool
	}{
		{"README.md", false},
		{"drafts", true},
		{"drafts/x.md", true},
		{"sub/drafts/y.md", true}, // base name matches at any depth
		{"CHANGELOG.md", true},
		{"sub/CHANGELOG.md", true}, // no slash: base name anywhere
		{"sub/schema.dbml", true},
		{"sub/deeper/schema.dbml", false}, // sub/*.dbml does not cross directories
		{"notes", true},
		{"notes/a.md", true},
		{"images/diagram.png", false},
	}
	for _, tc := range cases {
		if got := Excluded(tc.rel, patterns); got != tc.want {
			t.Errorf("Excluded(%q) = %v, want %v", tc.rel, got, tc.want)
		}
	}
	if Excluded("anything", nil) {
		t.Error("nil patterns must not exclude")
	}
	if Excluded("x", []string{"["}) {
		t.Error("invalid glob should be ignored rather than matched")
	}
}
