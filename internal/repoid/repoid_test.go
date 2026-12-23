package repoid

import (
	"errors"
	"testing"
)

func TestParseValid(t *testing.T) {
	tests := map[string]string{
		"golang/go":                               "golang/go",
		"  spf13/cobra  ":                         "spf13/cobra",
		"github.com/spf13/cobra":                  "spf13/cobra",
		"https://github.com/spf13/cobra":          "spf13/cobra",
		"http://www.github.com/spf13/cobra/":      "spf13/cobra",
		"https://github.com/spf13/cobra.git":      "spf13/cobra",
		"https://github.com/golang/go/issues/123": "golang/go",
		"https://github.com/golang/go?tab=readme": "golang/go",
		"HTTPS://GitHub.com/Owner-1/repo.name_x":  "Owner-1/repo.name_x",
		"a/b":                                     "a/b",
		"user/.github":                            "user/.github",
	}
	for in, want := range tests {
		id, err := Parse(in)
		if err != nil {
			t.Errorf("Parse(%q) unexpected error: %v", in, err)
			continue
		}
		if id.String() != want {
			t.Errorf("Parse(%q) = %q, want %q", in, id, want)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	tests := []string{
		"",
		"   ",
		"golang",
		"golang/",
		"/go",
		"a/b/c",
		"-bad/repo",
		"owner_with_underscore/repo",
		"owner/repo with space",
		"owner/..",
		"https://gitlab.com/owner/repo",
		"toolongownernameeeeeeeeeeeeeeeeeeeeeeeeeeee/repo",
	}
	for _, in := range tests {
		_, err := Parse(in)
		if err == nil {
			t.Errorf("Parse(%q) expected error", in)
			continue
		}
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("Parse(%q) error %v does not match ErrInvalid", in, err)
		}
	}
}
