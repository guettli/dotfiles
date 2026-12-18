package main

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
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
		want bool
	}{
		{"/home/me/.local/share/mise/installs/go-github-com-guettli-dotfiles/0.1.10/bin/dotfiles", true},
		{"/data/mise/installs/go-github-com-guettli-dotfiles/latest/bin/dotfiles", true},
		{"/home/me/.local/bin/dotfiles", false},
		{"/home/me/go/bin/dotfiles", false},
	} {
		if got := installedByMise(tc.exe); got != tc.want {
			t.Errorf("installedByMise(%q) = %v, want %v", tc.exe, got, tc.want)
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
	if p, fix := legacyInstallHint(home, legacy); !strings.Contains(p, "Switch to mise") || !strings.Contains(fix, "mise use -g go "+dotfilesMiseTool) {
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
