package main

import (
	"regexp"
	"testing"
)

func TestParseProfile(t *testing.T) {
	for _, test := range []struct {
		want string
		args []string
	}{
		{"", nil},
		{"", []string{"--tray"}},
		{"", []string{"--profile"}},
		{"2", []string{"--profile=2"}},
		{"Work", []string{"--tray", "--PROFILE", "Work"}},
		{"Windows", []string{`--profile=..\..\Windows`}},
		{"abcdefghijklmnopqrstuvwxyz012345", []string{"--profile=abcdefghijklmnopqrstuvwxyz0123456789"}},
	} {
		if got := parseProfile(test.args); got != test.want {
			t.Errorf("%q becomes %q, not %q", test.args, got, test.want)
		}
	}
}

// The name becomes a folder, a mutex and part of a command line, so whatever is
// passed comes out as one short, plain word or not at all.
func FuzzParseProfile(f *testing.F) {
	f.Add("--profile=2", "")
	f.Add("--profile", `..\..\Windows`)
	plain := regexp.MustCompile(`^[A-Za-z0-9_-]{0,32}$`)

	f.Fuzz(func(t *testing.T, first, second string) {
		if name := parseProfile([]string{first, second}); !plain.MatchString(name) {
			t.Errorf("%q %q becomes %q", first, second, name)
		}
	})
}
