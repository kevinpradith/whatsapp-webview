package main

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// ------------------------------------------------------------- account profiles
//
// A second WhatsApp account runs as a second copy of the app with its own
// WebView2 data folder, so the two sessions never share cookies or storage.
// The profile is chosen with --profile=<name>; no flag is the main account,
// whose data stays where earlier releases put it. Each profile has its own
// window title, single instance mutex, tray icon text, window placement and
// sign in entry, so the copies do not find or replace each other.

const (
	profileFlag   = "--profile"
	secondProfile = "2"
)

var profile = parseProfile(os.Args[1:])

// parseProfile accepts --profile=name and --profile name. Only letters, digits,
// dash and underscore are kept, since the name becomes a folder and a mutex.
func parseProfile(args []string) string {
	raw := ""
	for i, arg := range args {
		switch {
		case strings.HasPrefix(strings.ToLower(arg), profileFlag+"="):
			raw = arg[len(profileFlag)+1:]
		case strings.EqualFold(arg, profileFlag) && i+1 < len(args):
			raw = args[i+1]
		}
	}
	var name strings.Builder
	for _, r := range raw {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			name.WriteRune(r)
		}
		if name.Len() >= 32 {
			break
		}
	}
	return name.String()
}

// profileSuffix is shown after the app name: "WhatsApp Desktop (2)".
func profileSuffix() string {
	if profile == "" {
		return ""
	}
	return " (" + profile + ")"
}

// profileTag goes into machine names such as the mutex and the Run value.
func profileTag() string {
	if profile == "" {
		return ""
	}
	return "-" + profile
}

// profileArg is appended to the sign in command line.
func profileArg() string {
	if profile == "" {
		return ""
	}
	return " " + profileFlag + "=" + profile
}

func otherAccountLabel() string {
	if profile == "" {
		return "Buka akun kedua"
	}
	return "Buka akun utama"
}

// openOtherAccount starts the other profile. When it already runs, the new
// copy finds it by window title, brings it forward and exits.
func openOtherAccount() {
	path := executablePath()
	if path == "" {
		return
	}
	args := ""
	if profile == "" {
		args = profileFlag + "=" + secondProfile
	}
	var params *uint16
	if args != "" {
		params = windows.StringToUTF16Ptr(args)
	}
	_ = windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr(path), params, nil, swShowNormal)
}
