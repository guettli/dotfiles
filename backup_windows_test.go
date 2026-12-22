package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBackupPathWindowsDrive(t *testing.T) {
	got := backupPath(`C:\Users\me\.local\state\dotfiles\installed_cache`, `C:\Users\me\.bashrc`)
	if want := `C:\Users\me\.local\state\dotfiles\backup\C\Users\me\.bashrc`; got != want {
		t.Errorf("backupPath = %q, want %q", got, want)
	}
}

// mise links installs/<tool>/latest as a directory junction, which
// EvalSymlinks can't resolve (see resolveProgram).
func TestResolveProgramThroughJunction(t *testing.T) {
	installs := filepath.Join(t.TempDir(), "mise", "installs", "go-github-com-guettli-dotfiles")
	bin := filepath.Join(installs, "1.0.0", "bin")
	if err := os.MkdirAll(bin, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "dotfiles.exe"), nil, 0755); err != nil {
		t.Fatal(err)
	}
	latest := filepath.Join(installs, "latest")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", latest, filepath.Join(installs, "1.0.0")).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J: %v\n%s", err, out)
	}
	path := filepath.Join(latest, "bin", "dotfiles.exe")
	_, err := filepath.EvalSymlinks(path)
	t.Logf("EvalSymlinks through the junction: %v", err)
	exe := resolveProgram(path)
	if _, err := os.Stat(exe); err != nil {
		t.Error(err)
	}
	if !installedByMise(exe) {
		t.Errorf("installedByMise(%q) = false", exe)
	}
}

func TestInstalledByMiseWindowsPath(t *testing.T) {
	for exe, want := range map[string]string{
		`C:\Users\me\AppData\Local\mise\installs\github-guettli-dotfiles\latest\dotfiles.exe`:            dotfilesMiseTool,
		`C:\Users\me\AppData\Local\mise\installs\go-github-com-guettli-dotfiles\latest\bin\dotfiles.exe`: dotfilesMiseToolGo,
	} {
		if got := installedWith(exe); got != want {
			t.Errorf("installedWith(%q) = %q, want %q", exe, got, want)
		}
	}
}

func TestMisesOnPathWindows(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "mise.exe"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	got := misesOnPath()
	if len(got) != 1 || got[0].path != filepath.Join(dir, "mise.exe") {
		t.Errorf("misesOnPath() = %v", got)
	}
}
