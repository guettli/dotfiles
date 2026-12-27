package main

import (
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const (
	shellenvURL = "https://github.com/guettli/shellenv"
	// shellenvVersion is the shellenv release this dotfiles installs. It
	// takes over a dotfiles install (shellenv's dotfiles.go). Installed with
	// its explicit version: mise's `latest` skips releases younger than
	// minimum_release_age.
	shellenvVersion = "0.1.15"
	shellenvTool    = "github:guettli/shellenv"
	dotfilesModule  = "github.com/guettli/dotfiles"
)

// The mise tool names of dotfiles: the release binary and the former Go build.
var dotfilesMiseTools = []string{"github:guettli/dotfiles", "go:github.com/guettli/dotfiles"}

// installedShellenv returns a shellenv on PATH that is at least
// shellenvVersion, nil if there is none.
func installedShellenv(home string) []string {
	path, err := exec.LookPath("shellenv")
	if err != nil {
		return nil
	}
	cmd := exec.Command(path, "version")
	cmd.Dir = home
	out, err := cmd.Output()
	if err != nil || !atLeast(strings.TrimSpace(string(out)), shellenvVersion) {
		return nil
	}
	return []string{path}
}

// fromMise reports whether path is mise's shim or install of a program.
// (A shim is a link to mise itself: check the path before resolving it.)
func fromMise(path string) bool {
	paths := []string{path}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		paths = append(paths, real)
	}
	for _, p := range paths {
		p = filepath.ToSlash(p)
		if strings.Contains(p, "/mise/shims/") || strings.Contains(p, "/mise/installs/") {
			return true
		}
	}
	return false
}

// pinnedShellenv runs shellenvVersion with mise; mise installs it if
// needed, without changing its config.
func pinnedShellenv() []string {
	return []string{"mise", "exec", shellenvTool + "@" + shellenvVersion, "--", "shellenv"}
}

// installShellenv installs shellenv with mise (unless a recent one is
// installed already) and returns the command to run it.
func installShellenv(home string) ([]string, error) {
	if shellenv := installedShellenv(home); shellenv != nil {
		return shellenv, nil
	}
	// An older shellenv from install.sh (~/.local/bin): it updates itself.
	// A second one from mise would leave the old one first on PATH.
	if path, err := exec.LookPath("shellenv"); err == nil && !fromMise(path) {
		fmt.Printf("⬇️  Updating shellenv: %s update --no-apply\n", path)
		if code := runIn(home, path, "update", "--no-apply"); code == 0 {
			if shellenv := installedShellenv(home); shellenv != nil {
				return shellenv, nil
			}
		}
		fmt.Printf("⚠️  could not update %s, installing shellenv with mise\n", path)
	}
	spec := shellenvTool + "@" + shellenvVersion
	fmt.Printf("⬇️  Installing shellenv %s: mise install %s && mise use -g %s\n", shellenvVersion, spec, shellenvTool)
	if code := runIn(home, "mise", "install", spec); code != 0 {
		return nil, fmt.Errorf("mise install %s failed", spec)
	}
	// "latest", like shellenv's README, so `shellenv update` can update
	// it: mise resolves it to the newest installed version, also before
	// minimum_release_age has passed.
	if code := runIn(home, "mise", "use", "-g", shellenvTool); code != 0 {
		return nil, fmt.Errorf("mise use -g %s failed", shellenvTool)
	}
	return pinnedShellenv(), nil
}

// atLeast reports whether version v (like v0.1.15) is min or newer.
func atLeast(v, min string) bool {
	a, ok1 := parseSemver(v)
	b, ok2 := parseSemver(min)
	if !ok1 || !ok2 {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return true
}

// parseSemver parses "v1.2.3" (pre-release suffixes are ignored).
func parseSemver(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

type miseLsEntry struct {
	Installed bool `json:"installed"`
	Source    struct {
		Path string `json:"path"`
	} `json:"source"`
}

// removeDotfiles removes the dotfiles program, if `shellenv apply` left it
// (usually it removes it itself). Problems are only warnings: shellenv
// apply tries again next time. A running program can't be removed on
// Windows: shellenv apply removes it on its next run.
func removeDotfiles(home string) {
	exe, _ := os.Executable()
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	for _, tool := range dotfilesMiseTools {
		removeMiseTool(home, tool, runningFrom(exe, tool))
	}
	name := "dotfiles"
	if runtime.GOOS == "windows" {
		name = "dotfiles.exe"
	}
	path := filepath.Join(home, ".local", "bin", name)
	if info, err := buildinfo.ReadFile(path); err != nil || info.Path != dotfilesModule {
		return // not there, or not dotfiles
	}
	if runtime.GOOS == "windows" && sameFile(path, exe) {
		return
	}
	if err := os.Remove(path); err != nil {
		fmt.Printf("⚠️  could not remove %s: %v\n", path, err)
		return
	}
	fmt.Printf("🗑  removed %s\n", path)
}

// runningFrom reports whether exe runs from mise's install of tool, and
// can't be removed (Windows).
func runningFrom(exe, tool string) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	// <mise data dir>/installs/<tool with "-" for ":", "/" and ".">/
	dir := strings.NewReplacer(":", "-", "/", "-", ".", "-").Replace(tool)
	return strings.Contains(strings.ToLower(filepath.ToSlash(exe)), "/installs/"+dir+"/")
}

func sameFile(a, b string) bool {
	ia, err1 := os.Stat(a)
	ib, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(ia, ib)
}

func removeMiseTool(home, tool string, running bool) {
	entries, ok := miseLs(home, tool)
	if !ok {
		return
	}
	configured, installed := false, false
	for _, e := range entries {
		configured = configured || e.Source.Path != ""
		installed = installed || e.Installed
	}
	if configured {
		args := []string{"unuse", "-g", tool}
		if running {
			args = []string{"unuse", "-g", "--no-prune", tool}
		}
		mise(home, args...)
	}
	if installed && !running {
		mise(home, "uninstall", "--all", tool)
	}
}

func miseLs(home, tool string) ([]miseLsEntry, bool) {
	cmd := exec.Command("mise", "ls", tool, "-J")
	cmd.Dir = home
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	var entries []miseLsEntry
	if json.Unmarshal(out, &entries) != nil {
		return nil, false
	}
	return entries, true
}

func mise(home string, args ...string) {
	cmd := exec.Command("mise", args...)
	cmd.Dir = home
	if out, err := cmd.CombinedOutput(); err != nil {
		fmt.Printf("⚠️  mise %s: %v: %s\n", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
		return
	}
	fmt.Printf("🗑  mise %s\n", strings.Join(args, " "))
}
