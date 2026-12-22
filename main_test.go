package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// writeConfig writes body to <home>/.config/dotfiles/<name> and returns home.
func writeConfig(t *testing.T, name, body string) string {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "dotfiles")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	return home
}

func TestLoadUserConfig_Valid(t *testing.T) {
	home := writeConfig(t, "config.toml", `
name = "Jane"
personal_email = "jane@example.com"

[[orgs]]
url   = "github.com/acme"
email = "jane@acme.com"
`)
	cfg, err := loadUserConfig(home, "")
	if err != nil {
		t.Fatalf("valid config returned error: %v", err)
	}
	if cfg.Name != "Jane" || cfg.PersonalEmail != "jane@example.com" {
		t.Errorf("got name=%q email=%q", cfg.Name, cfg.PersonalEmail)
	}
	if len(cfg.Orgs) != 1 {
		t.Fatalf("want 1 org, got %d", len(cfg.Orgs))
	}
	// Host and Name are computed from the URL after load.
	if cfg.Orgs[0].Host != "github.com" || cfg.Orgs[0].Name != "acme" {
		t.Errorf("org host/name = %q/%q, want github.com/acme", cfg.Orgs[0].Host, cfg.Orgs[0].Name)
	}
}

func TestLoadUserConfig_UnknownFieldIsError(t *testing.T) {
	// `personal_emial` (typo) must fail loudly, not be silently ignored.
	home := writeConfig(t, "config.toml", "name = \"n\"\npersonal_emial = \"e@x.com\"\n")
	if _, err := loadUserConfig(home, ""); err == nil {
		t.Fatal("expected an error for an unknown config field, got nil")
	}
}

func TestLoadUserConfig_MiseToolsRemovedHint(t *testing.T) {
	// The removed `mise_tools` key must error with a pointer to `mise use -g`.
	home := writeConfig(t, "config.toml", "name = \"n\"\npersonal_email = \"e@x.com\"\nmise_tools = [\"claude\"]\n")
	_, err := loadUserConfig(home, "")
	if err == nil {
		t.Fatal("expected an error for the removed mise_tools field, got nil")
	}
	if !strings.Contains(err.Error(), "mise use -g") {
		t.Errorf("error should hint at `mise use -g`, got: %v", err)
	}
}

func TestLoadUserConfig_LegacyYamlRefused(t *testing.T) {
	// An old config.yaml (and no config.toml) must be refused with a migration
	// hint rather than parsed.
	home := writeConfig(t, "config.yaml", "name: n\npersonal_email: e@x.com\n")
	_, err := loadUserConfig(home, "")
	if err == nil {
		t.Fatal("expected legacy YAML config to be refused, got nil")
	}
	if !strings.Contains(err.Error(), "config.toml") {
		t.Errorf("error should point at config.toml, got: %v", err)
	}
}

func TestLoadUserConfig_ExplicitYamlPathRefused(t *testing.T) {
	home := t.TempDir()
	p := filepath.Join(home, "somewhere.yaml")
	if err := os.WriteFile(p, []byte("name: n\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadUserConfig(home, p); err == nil {
		t.Fatal("expected --config pointing at a .yaml file to be refused, got nil")
	}
}

func TestAddManagedHeader(t *testing.T) {
	// Header goes on top for a normal file...
	got := string(addManagedHeader([]byte("body\n")))
	if !strings.HasPrefix(got, managedHeader) {
		t.Errorf("header not at top: %q", got)
	}
	// ...but below a shebang.
	got = string(addManagedHeader([]byte("#!/bin/sh\nbody\n")))
	want := "#!/bin/sh\n" + managedHeader + "body\n"
	if got != want {
		t.Errorf("shebang handling: got %q want %q", got, want)
	}
	if !reflect.DeepEqual(got[:len("#!/bin/sh")], "#!/bin/sh") {
		t.Errorf("shebang must stay first line")
	}
}

func TestBashrcGivesCtrlRToAtuin(t *testing.T) {
	// `fzf --bash` binds Ctrl-R to fzf's history widget, so the bash template
	// must rebind it to Atuin *after* fzf was initialized.
	body, err := templatesFS.ReadFile("templates/bash/.bashrc")
	if err != nil {
		t.Fatal(err)
	}
	fzfInit := strings.Index(string(body), "fzf --bash")
	if fzfInit < 0 {
		t.Fatal("no `fzf --bash` initialization in templates/bash/.bashrc")
	}
	atuinBind := strings.Index(string(body), `atuin-bind -m emacs '\C-r' atuin-search-emacs`)
	if atuinBind < 0 {
		t.Fatal("templates/bash/.bashrc does not bind Ctrl-R to Atuin")
	}
	if atuinBind < fzfInit {
		t.Error("Ctrl-R is bound to Atuin before `fzf --bash` runs, so fzf wins")
	}
}

func TestLoadUserConfig_UnknownKeyUnderOrg(t *testing.T) {
	home := writeConfig(t, "config.toml", `
name = "n"
personal_email = "e@x.com"

[[orgs]]
url = "github.com/acme"
email = "j@acme.com"
bogus = "z"
`)
	if _, err := loadUserConfig(home, ""); err == nil {
		t.Fatal("expected an error for an unknown key under [[orgs]], got nil")
	}
}

func TestLoadUserConfig_TrailingSlashOrgRejected(t *testing.T) {
	// A trailing slash used to yield an empty org name (~/.gitconfig-org-).
	home := writeConfig(t, "config.toml", `
name = "n"
personal_email = "e@x.com"

[[orgs]]
url = "github.com/acme/"
email = "j@acme.com"
`)
	// After trimming, "github.com/acme" is valid and Name must be "acme".
	cfg, err := loadUserConfig(home, "")
	if err != nil {
		t.Fatalf("trailing slash should be trimmed, not error: %v", err)
	}
	if cfg.Orgs[0].Name != "acme" || cfg.Orgs[0].Host != "github.com" {
		t.Errorf("got host/name %q/%q, want github.com/acme", cfg.Orgs[0].Host, cfg.Orgs[0].Name)
	}
}

func TestLoadUserConfig_OrgWithoutSlashRejected(t *testing.T) {
	home := writeConfig(t, "config.toml", `
name = "n"
personal_email = "e@x.com"

[[orgs]]
url = "github.com"
email = "j@acme.com"
`)
	if _, err := loadUserConfig(home, ""); err == nil {
		t.Fatal("expected an error for an org url without host/name, got nil")
	}
}

func TestInstalledByMise(t *testing.T) {
	for _, tc := range []struct {
		exe  string
		want string
	}{
		{"/home/me/.local/share/mise/installs/github-guettli-dotfiles/0.1.23/dotfiles", dotfilesMiseTool},
		{"/data/mise/installs/github-guettli-dotfiles/latest/dotfiles", dotfilesMiseTool},
		{"/home/me/.local/share/mise/installs/go-github-com-guettli-dotfiles/0.1.10/bin/dotfiles", dotfilesMiseToolGo},
		{"/data/mise/installs/go-github-com-guettli-dotfiles/latest/bin/dotfiles", dotfilesMiseToolGo},
		{"/home/me/.local/bin/dotfiles", ""},
		{"/home/me/go/bin/dotfiles", ""},
	} {
		if got := installedWith(tc.exe); got != tc.want {
			t.Errorf("installedWith(%q) = %q, want %q", tc.exe, got, tc.want)
		}
		if got := installedByMise(tc.exe); got != (tc.want != "") {
			t.Errorf("installedByMise(%q) = %v", tc.exe, got)
		}
	}
}

func TestVolumeDir(t *testing.T) {
	for vol, want := range map[string]string{
		"":               "",
		"C:":             "C",
		`\\server\share`: `server\share`,
		`\\?\C:`:         "C",
		"//server/share": "server/share",
	} {
		if got := volumeDir(vol); got != want {
			t.Errorf("volumeDir(%q) = %q, want %q", vol, got, want)
		}
	}
}

func TestBackupPathUnixUnchanged(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix paths")
	}
	got := backupPath("/s/dotfiles/installed_cache", "/home/me/.bashrc")
	if want := "/s/dotfiles/backup/home/me/.bashrc"; got != want {
		t.Errorf("backupPath = %q, want %q", got, want)
	}
}

func TestLegacyInstallHint(t *testing.T) {
	home := t.TempDir()
	miseExe := filepath.Join(home, ".local/share/mise/installs/go-github-com-guettli-dotfiles/1.0.0/bin/dotfiles")
	legacy := filepath.Join(home, ".local", "bin", "dotfiles")

	if p, _ := legacyInstallHint(home, miseExe); p != "" {
		t.Errorf("no ~/.local/bin/dotfiles: got %q", p)
	}
	if err := os.MkdirAll(filepath.Dir(legacy), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, nil, 0755); err != nil {
		t.Fatal(err)
	}
	if p, fix := legacyInstallHint(home, miseExe); !strings.Contains(p, "left over") || fix != "rm "+legacy {
		t.Errorf("running from mise: got %q, %q", p, fix)
	}
	if p, fix := legacyInstallHint(home, legacy); !strings.Contains(p, "Switch to mise") || !strings.Contains(fix, "mise use -g "+dotfilesMiseTool+"\n") {
		t.Errorf("running the old program: got %q, %q", p, fix)
	}
}

func TestRunningProgram(t *testing.T) {
	exe, err := runningProgram()
	if err != nil || !filepath.IsAbs(exe) {
		t.Fatalf("runningProgram() = %q, %v", exe, err)
	}
	if _, err := os.Stat(exe); err != nil {
		t.Error(err)
	}
}

func TestWindowsMiseUpdateHint(t *testing.T) {
	for real, want := range map[string]string{
		`C:\Users\me\AppData\Local\Microsoft\WinGet\Packages\jdx.mise_Microsoft.Winget.Source_8wekyb3d8bbwe\mise\bin\mise.exe`: "winget upgrade jdx.mise",
		`C:\Users\me\scoop\apps\mise\current\bin\mise.exe`:                                                                     "scoop update mise",
		`C:\ProgramData\chocolatey\bin\mise.exe`:                                                                               "choco upgrade mise",
		`C:\ProgramData\scoop\shims\mise.exe`:                                                                                  "scoop update -g mise",
		`C:\msys64\home\me\.local\bin\mise.exe`:                                                                                "mise self-update",
		`C:\Users\me\.local\bin\mise.exe`:                                                                                      "mise self-update",
	} {
		if got := windowsMiseUpdateHint(real); got != want {
			t.Errorf("windowsMiseUpdateHint(%q) = %q, want %q", real, got, want)
		}
	}
}

func TestSamePathWindows(t *testing.T) {
	if !samePath(`C:\Users\Me`, `c:/users/me/`) {
		t.Error("same path not recognized")
	}
	if samePath(`C:\msys64\home\me`, `C:\Users\me`) {
		t.Error("different paths are the same")
	}
}

func TestEnsureBashProfile(t *testing.T) {
	home := t.TempDir()
	if err := ensureBashProfile(home, "apply"); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(home, ".bash_profile")); !strings.Contains(got, ". ~/.bashrc") {
		t.Errorf(".bash_profile = %q", got)
	}

	// An existing login file is the user's.
	home = t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".profile"), []byte("# mine\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := ensureBashProfile(home, "apply"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".bash_profile")); !os.IsNotExist(err) {
		t.Errorf("created .bash_profile next to .profile: %v", err)
	}
}

func TestToolInstalled(t *testing.T) {
	ours := filepath.Join("/home/me", ".config", "mise", "conf.d", "dotfiles.toml")
	entry := func(version string, installed, active bool, src string) miseLsEntry {
		e := miseLsEntry{Version: version, Installed: installed, Active: active}
		e.Source.Path = src
		return e
	}
	tool := miseTool{Name: "starship", Version: "1.2.3"}
	cases := []struct {
		name    string
		entries []miseLsEntry
		want    bool
	}{
		{"pinned version installed", []miseLsEntry{entry("1.2.3", true, true, ours)}, true},
		{"only an older version", []miseLsEntry{entry("1.2.2", true, true, ours)}, false},
		// Our config is active, but the pinned version is missing: not
		// mistaken for the user's own choice.
		{"pinned version missing", []miseLsEntry{entry("1.2.3", false, true, ours), entry("1.2.2", true, false, "")}, false},
		{"user's own version installed", []miseLsEntry{entry("1.0.0", true, true, "/home/me/.config/mise/config.toml")}, true},
		{"user's own version missing", []miseLsEntry{entry("1.0.0", false, true, "/home/me/.config/mise/config.toml"), entry("1.2.3", true, false, "")}, false},
	}
	for _, c := range cases {
		if got := toolInstalled(c.entries, tool, ours); got != c.want {
			t.Errorf("%s: toolInstalled = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestToolInstalledWindowsPath(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
	ours := `C:\Users\Me\.config\mise\conf.d\dotfiles.toml`
	e := miseLsEntry{Version: "1.2.3", Installed: false, Active: true}
	e.Source.Path = `c:/users/me/.config/mise/conf.d/dotfiles.toml`
	// Our config, written differently: the pinned version is missing.
	if toolInstalled([]miseLsEntry{e}, miseTool{Name: "starship", Version: "1.2.3"}, ours) {
		t.Error("our own config not recognized")
	}
}

// TestMiseSourcePathLive asks the real mise, after `dotfiles apply`, which
// config a base tool comes from: it must be dotfiles' own, as toolInstalled
// sees it. The e2e runs it; it shows how mise writes the path, e.g. on
// Windows.
func TestMiseSourcePathLive(t *testing.T) {
	if os.Getenv("DOTFILES_LIVE_MISE") == "" {
		t.Skip("needs mise and an applied home: set DOTFILES_LIVE_MISE=1")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("mise", "ls", "starship", "-J")
	cmd.Dir = home
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("mise ls: %v", err)
	}
	var entries []miseLsEntry
	if err := json.Unmarshal(out, &entries); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	ours := filepath.Join(home, ".config", "mise", "conf.d", "dotfiles.toml")
	for _, e := range entries {
		if !e.Active {
			continue
		}
		t.Logf("mise: %s from %q, dotfiles: %q", e.Version, e.Source.Path, ours)
		if !isOurs(e.Source.Path, ours) {
			t.Errorf("source %q is not dotfiles' %q", e.Source.Path, ours)
		}
		return
	}
	t.Fatalf("no active starship: %s", out)
}

// No tmux on Windows, so no ~/.tmux.conf either.
func TestTmuxConfWindows(t *testing.T) {
	has := slices.ContainsFunc(managedConfigs("/home/me", UserConfig{Shell: "bash"}), func(c Config) bool {
		return strings.HasSuffix(c.Destination, ".tmux.conf")
	})
	if has == (runtime.GOOS == "windows") {
		t.Errorf("~/.tmux.conf managed = %v on %s", has, runtime.GOOS)
	}
}

func TestRemoveBashProfile(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".bash_profile")
	if err := ensureBashProfile(home, "apply"); err != nil {
		t.Fatal(err)
	}
	if err := removeBashProfile(home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("unchanged ~/.bash_profile not removed")
	}
	// The one dotfiles created before (Windows only): removed too.
	if err := os.WriteFile(path, []byte(bashProfileV1), 0644); err != nil {
		t.Fatal(err)
	}
	if err := removeBashProfile(home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("unchanged old ~/.bash_profile not removed")
	}
	// Edited by the user: kept.
	edited := bashProfile + "export EDITOR=micro\n"
	if err := os.WriteFile(path, []byte(edited), 0644); err != nil {
		t.Fatal(err)
	}
	if err := removeBashProfile(home); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != edited {
		t.Error("edited ~/.bash_profile not kept")
	}
}

func TestWrongWindowsHome(t *testing.T) {
	if runtime.GOOS != "windows" {
		if wrongWindowsHome("/somewhere/else") != "" {
			t.Error("only on Windows")
		}
		return
	}
	t.Setenv("HOME", `C:\msys64\home\me`)
	if got := wrongWindowsHome(`C:\Users\me`); got != `C:\msys64\home\me` {
		t.Errorf("wrongWindowsHome = %q", got)
	}
	t.Setenv("HOME", `c:/users/me`)
	if got := wrongWindowsHome(`C:\Users\me`); got != "" {
		t.Errorf("same home reported: %q", got)
	}
}

func TestMacBashCompletionFix(t *testing.T) {
	files := func(names ...string) func(string) bool {
		return func(name string) bool {
			return slices.Contains(names, name)
		}
	}
	const v1, v2 = "bash_completion", "profile.d/bash_completion.sh"
	for _, tc := range []struct {
		login string
		files []string
		fix   string
	}{
		{"/bin/bash", nil, "brew install bash-completion"},
		{"/bin/bash", []string{v1}, ""},
		{"/bin/bash", []string{v2}, "brew uninstall bash-completion@2 && brew install bash-completion"},
		{"/opt/homebrew/bin/bash", nil, "brew install bash-completion@2"},
		{"/opt/homebrew/bin/bash", []string{v2}, ""},
		{"/usr/local/bin/bash", []string{v1}, ""},
		{"/bin/zsh", nil, "brew install bash-completion"},
	} {
		fix, problem := macBashCompletionFix(tc.login, files(tc.files...))
		if fix != tc.fix || (fix == "") != (problem == "") {
			t.Errorf("%s %v: fix %q, problem %q; want fix %q", tc.login, tc.files, fix, problem, tc.fix)
		}
	}
}

func TestBashLoginFile(t *testing.T) {
	home := t.TempDir()
	if name, _ := bashLoginFile(home); name != "" {
		t.Errorf("empty home: %q", name)
	}
	// Homebrew's installer: only brew shellenv.
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(home, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write(".profile", "[ -f ~/.bashrc ] && . ~/.bashrc\n")
	write(".bash_profile", `eval "$(/opt/homebrew/bin/brew shellenv)"`+"\n")
	// bash reads only ~/.bash_profile, not ~/.profile.
	if name, loads := bashLoginFile(home); name != ".bash_profile" || loads {
		t.Errorf("brew-only .bash_profile: %q, %v", name, loads)
	}
	write(".bash_profile", bashProfile)
	if name, loads := bashLoginFile(home); name != ".bash_profile" || !loads {
		t.Errorf("our .bash_profile: %q, %v", name, loads)
	}
}
