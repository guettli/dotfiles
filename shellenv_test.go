package main

import (
	"reflect"
	"runtime"
	"testing"
)

func TestAtLeast(t *testing.T) {
	for _, tc := range []struct {
		v    string
		want bool
	}{
		{"v0.1.15", true},
		{"0.1.15", true},
		{"v0.1.16", true},
		{"v0.2.0", true},
		{"v0.1.16-0.20261227120000-abcdefabcdef", true},
		{"v0.1.14", false},
		{"dev", false},
		{"", false},
	} {
		if got := atLeast(tc.v, "0.1.15"); got != tc.want {
			t.Errorf("atLeast(%q) = %v, want %v", tc.v, got, tc.want)
		}
	}
}

func TestParseFlags(t *testing.T) {
	// The fleet runs `apply --force`; old scripts pass init's flags.
	args, fs, ok := parseFlags("apply", []string{"--force"}, "force")
	if !ok || !reflect.DeepEqual(args, []string{"--force"}) {
		t.Fatalf("apply --force: %v %v", args, ok)
	}
	args, fs, ok = parseFlags("init", []string{"--name", "A B", "--email", "a@b.c", "--shell", "zsh"}, "force")
	if !ok || len(args) != 0 || fs.Lookup("name").Value.String() != "A B" {
		t.Fatalf("init: %v %v", args, ok)
	}
	if _, _, ok := parseFlags("apply", []string{"--nope"}); ok {
		t.Fatal("unknown flag accepted")
	}
}

func TestRunningFrom(t *testing.T) {
	exe := `C:/Users/me/AppData/Local/mise/installs/github-guettli-dotfiles/0.1.32/dotfiles.exe`
	want := runtime.GOOS == "windows"
	if got := runningFrom(exe, "github:guettli/dotfiles"); got != want {
		t.Errorf("runningFrom = %v, want %v", got, want)
	}
	if runningFrom(exe, "go:github.com/guettli/dotfiles") {
		t.Error("runningFrom the go: tool")
	}
}

func TestUninstallTellsShellenv(t *testing.T) {
	if run([]string{"uninstall"}) != 1 {
		t.Error("uninstall should fail")
	}
}

func TestFromMise(t *testing.T) {
	for path, want := range map[string]bool{
		"/home/me/.local/share/mise/shims/shellenv":                                   true,
		"/home/me/.local/share/mise/installs/github-guettli-shellenv/0.1.15/shellenv": true,
		"/home/me/.mise/shims/shellenv":                                               true,
		"/home/me/.local/bin/shellenv":                                                false,
	} {
		if got := fromMise(path); got != want {
			t.Errorf("fromMise(%s) = %v, want %v", path, got, want)
		}
	}
}
