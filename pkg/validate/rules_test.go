package validate

import (
	"strings"
	"testing"
)

func TestIsGitURL(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want bool
	}{
		{"https", "https://github.com/gexec/gexec.git", true},
		{"ssh", "ssh://git@github.com/gexec/gexec.git", true},
		{"scp like", "git@github.com:gexec/gexec.git", true},
		{"git", "git://example.com/gexec.git", true},
		{"local path", "/srv/git/gexec.git", true},
		{"too long", "https://example.com/" + strings.Repeat("a", 8000), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsGitURL(tt.url); got != tt.want {
				t.Fatalf("IsGitURL(%q) = %v, want %v", tt.url, got, tt.want)
			}
		})
	}
}
