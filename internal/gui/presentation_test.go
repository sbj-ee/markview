package gui

import (
	"reflect"
	"testing"
)

func TestSplitIntoSlides(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"single", "# Title\n\nBody", []string{"# Title\n\nBody"}},
		{"dashes", "# A\n\n---\n\n# B", []string{"# A", "# B"}},
		{"stars and underscores", "A\n\n***\n\nB\n\n___\n\nC", []string{"A", "B", "C"}},
		{"crlf", "A\r\n---\r\nB", []string{"A", "B"}},
		{"empty slides dropped", "---\nA\n---\n---\nB\n---", []string{"A", "B"}},
		{"front matter stripped", "---\ntitle: Deck\ntags: [x]\n---\n# A\n---\n# B", []string{"# A", "# B"}},
		{"separator inside fence kept", "```yaml\n---\nkey: v\n```\n---\nB",
			[]string{"```yaml\n---\nkey: v\n```", "B"}},
		{"tilde fence", "~~~\n***\n~~~\n\n---\n\nB", []string{"~~~\n***\n~~~", "B"}},
		{"no content", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := splitIntoSlides(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("splitIntoSlides(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestStripFrontMatterLeavesLeadingSeparator(t *testing.T) {
	in := "---\n# Not front matter\n---\nB"
	if got := stripFrontMatter(in); got != in {
		t.Errorf("stripFrontMatter changed non-YAML block: %q", got)
	}
}
