package bitbucket_test

import (
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/bitbucket"
)

func TestBitbucket_AC5_TicketKeyExtractionTable(t *testing.T) {
	cases := []struct {
		name, key, branch, title, desc, want string
	}{
		{"branch with prefix and slug", "HOS", "feature/HOS-7-login", "", "", "HOS-7"},
		{"bare branch", "HOS", "HOS-7", "", "", "HOS-7"},
		{"lower-case branch is upper-cased", "HOS", "bugfix/hos-12_fix", "", "", "HOS-12"},
		{"title with colon", "HOS", "main", "HOS-7: add login", "", "HOS-7"},
		{"title in brackets", "HOS", "main", "[HOS-7] add login", "", "HOS-7"},
		{"longer number is kept whole", "HOS", "main", "Fix login (HOS-70)", "", "HOS-70"},
		{"description is the last resort", "HOS", "main", "Fix login", "Closes HOS-7.", "HOS-7"},
		{"another project's key is ignored", "HOS", "feature/ABC-7-login", "HOS-9 tidy", "", "HOS-9"},
		{"key inside a longer word is ignored", "HOS", "feature/XHOS-7", "", "", ""},
		{"no dash is not a key", "HOS", "main", "HOS7 login", "", ""},
		{"no key at all", "HOS", "release/2026.10", "Release", "notes", ""},
		{"letter after the digits is not a key", "HOS", "feature/HOS-7a", "", "", ""},
		{"branch wins over title and description", "HOS", "feature/HOS-3", "HOS-4", "HOS-5", "HOS-3"},
		{"no project key disables extraction", "", "feature/HOS-7", "HOS-7", "HOS-7", ""},
		{"project key with a digit", "QA2", "qa2-15-x", "", "", "QA2-15"},
	}
	for _, c := range cases {
		if got := bitbucket.ExtractTicketKey(c.key, c.branch, c.title, c.desc); got != c.want {
			t.Errorf("%s: ExtractTicketKey(%q, %q, %q, %q) = %q, want %q", c.name, c.key, c.branch, c.title, c.desc, got, c.want)
		}
	}
}
