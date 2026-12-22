package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const repoURL = "https://github.com/guettli/dotfiles"

// latestVersion returns the tag of the latest GitHub release. It reads the
// redirect of /releases/latest, which needs no API token and has no API rate
// limit.
func latestVersion() (string, error) {
	client := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Get(repoURL + "/releases/latest")
	if err != nil {
		return "", err
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	i := strings.LastIndex(loc, "/tag/")
	if i < 0 {
		return "", fmt.Errorf("no release found (%s)", resp.Status)
	}
	return loc[i+len("/tag/"):], nil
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

// pseudoVersion matches a Go pseudo-version like
// v0.1.17-0.20261218172249-cdeafc1a2b3c (a commit, not a tag), optionally
// with build metadata like +dirty.
var pseudoVersion = regexp.MustCompile(`[-.]\d{14}-[0-9a-f]{12}(\+[0-9A-Za-z.-]+)?$`)

// isNewer reports whether latest is a newer release than current. A current
// version which is not a release (dev build, go run, a commit installed with
// `@<sha>`, a build with local changes: +dirty) is never outdated: it was
// chosen on purpose.
func isNewer(latest, current string) bool {
	if pseudoVersion.MatchString(current) || strings.Contains(current, "+") {
		return false
	}
	return semverNewer(latest, current)
}

// semverNewer compares the version numbers only (suffixes are ignored).
func semverNewer(latest, current string) bool {
	l, ok1 := parseSemver(latest)
	c, ok2 := parseSemver(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

func runUpdate(args []string) int {
	fs := newFlagSet("update")
	noApply := fs.Bool("no-apply", false, "only update the program, do not run apply")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	exe, err := runningProgram()
	if err != nil {
		fmt.Printf("❌ cannot find the running program: %v\n", err)
		return 1
	}
	if strings.Contains(exe, "go-build") {
		fmt.Println("You run dotfiles with `go run`. That always uses the newest version:")
		fmt.Println("    go run github.com/guettli/dotfiles@latest apply")
		return 0
	}
	if tool := installedWith(exe); tool != "" {
		return updateWithMise(tool, *noApply)
	}
	if runtime.GOOS == "windows" {
		// Windows can't replace a running program.
		fmt.Printf("dotfiles (%s) was not installed with mise. Install it with mise, it updates it:\n", exe)
		fmt.Printf("    mise use -g %s\n", dotfilesMiseTool)
		fmt.Println("Or, if you installed it with `go install`, run that again:")
		fmt.Println("    go install github.com/guettli/dotfiles@latest")
		return 1
	}

	latest, err := latestVersion()
	if err != nil {
		fmt.Printf("❌ could not find the latest release: %v\n", err)
		return 1
	}
	current := getVersion()
	// A commit build is only replaced by a newer release, never downgraded.
	if !semverNewer(latest, current) && current != "dev" {
		fmt.Printf("✅ dotfiles %s is the newest version.\n", current)
	} else {
		fmt.Printf("⬇️  Updating dotfiles %s -> %s\n", current, latest)
		if err := downloadRelease(latest, exe); err != nil {
			fmt.Printf("❌ %v\n", err)
			return 1
		}
		fmt.Printf("✅ Updated %s\n", exe)
	}
	if *noApply {
		return 0
	}
	// Apply with the new program, so the new templates are used.
	return runCmd(exe, "apply")
}

// runningProgram is the path of this program, see resolveProgram.
func runningProgram() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return resolveProgram(exe), nil
}

// resolveProgram resolves the symlinks in exe when possible.
//
// On Windows, mise links installs/<tool>/latest as a directory junction.
// Since Go 1.23 a junction is neither ModeDir nor ModeSymlink, so
// EvalSymlinks stops at it with syscall.ENOTDIR (ERROR_PATH_NOT_FOUND, "The
// system cannot find the path specified"). The unresolved path is good enough
// then: it still shows whether mise installed the program.
func resolveProgram(exe string) string {
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		return real
	}
	return exe
}

// The mise tool names of dotfiles. The recommended install downloads the
// release binary (`mise use -g github:guettli/dotfiles`); the former one
// built it with Go.
const (
	dotfilesMiseTool   = "github:guettli/dotfiles"
	dotfilesMiseToolGo = "go:github.com/guettli/dotfiles"
)

// installedWith returns the mise tool that installed exe, "" if mise didn't. mise
// keeps it in <mise data dir>/installs/<tool name with "-" for ":", "/" and ".">/.
func installedWith(exe string) string {
	p := filepath.ToSlash(exe)
	if strings.Contains(p, "/installs/github-guettli-dotfiles/") {
		return dotfilesMiseTool
	}
	if strings.Contains(p, "/installs/go-github-com-guettli-dotfiles/") {
		return dotfilesMiseToolGo
	}
	return ""
}

func installedByMise(exe string) bool {
	return installedWith(exe) != ""
}

// switchToReleaseHint tells a user of the former Go build how to switch.
// `mise use` respects minimum_release_age, so it may install the previous
// release: `dotfiles update` brings the newest one.
const switchToReleaseHint = "mise use -g " + dotfilesMiseTool + "\nmise unuse -g " + dotfilesMiseToolGo +
	"\ndotfiles update\nmise unuse -g go   # only if you don't use Go yourself"

// updateWithMise lets mise update the program: replacing the binary inside
// mise's install directory would leave mise with a wrong idea of the version.
func updateWithMise(tool string, noApply bool) int {
	current := getVersion()
	if code := runCmd("mise", "upgrade", tool); code != 0 {
		fmt.Printf("❌ mise upgrade %s failed\n", tool)
		return code
	}
	exe, installed, err := miseDotfiles(current)
	if err != nil {
		fmt.Printf("❌ mise which dotfiles: %v\n", err)
		return 1
	}
	latest, latestErr := latestVersion()
	if latestErr == nil && isNewer(latest, installed) {
		// mise's `latest` skips releases younger than minimum_release_age
		// (24 hours by default), and its version list (from GitHub or the Go
		// proxy) is cached. Install the release explicitly, which the age limit allows:
		// a "latest" request resolves to the newest installed version, so mise
		// uses it from now on (checked on Windows with mise 2026.12).
		fmt.Printf("⬇️  mise's `latest` doesn't offer dotfiles %s yet (by default mise skips releases younger than a day), installing it explicitly\n", latest)
		spec := tool + "@" + strings.TrimPrefix(latest, "v")
		if code := runCmd("mise", "install", spec); code != 0 {
			fmt.Printf("❌ mise install %s failed\n", spec)
			return code
		}
		exe, installed, err = miseDotfiles(current)
		if err != nil {
			fmt.Printf("❌ mise which dotfiles: %v\n", err)
			return 1
		}
	}
	switch {
	case latestErr != nil:
		fmt.Printf("dotfiles %s (could not check for a newer release: %v)\n", installed, latestErr)
	case isNewer(latest, installed):
		// Installed, but not used: the mise config asks for another version.
		fmt.Printf("⚠️  dotfiles %s is installed, but mise uses %s. Check that %s is not pinned\n", latest, installed, tool)
		fmt.Println("   to an older version in your mise config (mise ls dotfiles shows where).")
	case installed != current:
		fmt.Printf("✅ Updated dotfiles %s -> %s\n", current, installed)
	default:
		fmt.Printf("✅ dotfiles %s is the newest version.\n", installed)
	}
	if tool == dotfilesMiseToolGo {
		fmt.Println("💡 mise builds dotfiles with Go. The prebuilt release installs faster and needs no Go; to switch:")
		fmt.Println("    " + strings.ReplaceAll(switchToReleaseHint, "\n", "\n    "))
	}
	if noApply {
		return 0
	}
	// Apply with the new program, so the new templates are used.
	return runCmd(exe, "apply")
}

// miseDotfiles returns the dotfiles program mise resolves now (it respects a
// pinned version) and its version; fallback if it can't tell.
func miseDotfiles(fallback string) (exe, version string, err error) {
	out, err := exec.Command("mise", "which", "dotfiles").Output()
	if err != nil {
		return "", "", err
	}
	exe = strings.TrimSpace(string(out))
	version = fallback
	if out, err := exec.Command(exe, "version").Output(); err == nil {
		version = strings.TrimSpace(string(out))
	}
	return exe, version, nil
}

func runCmd(name string, args ...string) int {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode()
		}
		fmt.Printf("❌ %v\n", err)
		return 1
	}
	return 0
}

// archiveName is the release asset for this platform (see .goreleaser.yaml).
func archiveName() string {
	return fmt.Sprintf("dotfiles_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
}

func download(url string) ([]byte, error) {
	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// downloadRelease fetches the release archive for tag, checks it against the
// release's checksums.txt and replaces exe with the binary inside.
func downloadRelease(tag, exe string) error {
	base := repoURL + "/releases/download/" + tag + "/"
	name := archiveName()
	archive, err := download(base + name)
	if err != nil {
		return err
	}
	sums, err := download(base + "checksums.txt")
	if err != nil {
		return err
	}
	if err := verifyChecksum(sums, name, archive); err != nil {
		return err
	}
	bin, err := extractBinary(archive, "dotfiles")
	if err != nil {
		return err
	}
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, bin, 0755); err != nil {
		return err
	}
	if err := os.Rename(tmp, exe); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func verifyChecksum(sums []byte, name string, data []byte) error {
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) == 2 && fields[1] == name {
			if fields[0] != got {
				return fmt.Errorf("checksum mismatch for %s", name)
			}
			return nil
		}
	}
	return fmt.Errorf("%s not listed in checksums.txt", name)
}

func extractBinary(archive []byte, name string) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil, fmt.Errorf("%s not found in the release archive", name)
		}
		if err != nil {
			return nil, err
		}
		if filepath.Base(hdr.Name) == name && hdr.Typeflag == tar.TypeReg {
			return io.ReadAll(io.LimitReader(tr, 200<<20))
		}
	}
}
