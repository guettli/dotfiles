package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

type doctor struct {
	problems int
}

func (d *doctor) ok(format string, a ...any) {
	fmt.Printf("✅ "+format+"\n", a...)
}

// warn reports a problem and how to fix it.
func (d *doctor) warn(fix string, format string, a ...any) {
	d.problems++
	fmt.Printf("⚠️  "+format+"\n", a...)
	printFix(fix)
}

// hint suggests an improvement for a setup that works: not a problem.
func (d *doctor) hint(fix string, format string, a ...any) {
	fmt.Printf("💡 "+format+"\n", a...)
	printFix(fix)
}

func printFix(fix string) {
	if fix != "" {
		for _, line := range strings.Split(fix, "\n") {
			fmt.Printf("     %s\n", line)
		}
	}
}

func runDoctor(args []string) int {
	fs := newFlagSet("doctor")
	configPath := fs.String("config", "", "path to config.toml (default ~/.config/dotfiles/config.toml)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	d := &doctor{}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		fmt.Printf("❌ %v\n", err)
		return 1
	}

	// Version
	current := getVersion()
	if latest, err := latestVersion(); err != nil {
		d.ok("dotfiles %s (could not check for updates: %v)", current, err)
	} else if isNewer(latest, current) {
		d.warn("dotfiles update", "dotfiles %s is installed, %s is available", current, latest)
	} else {
		d.ok("dotfiles %s", current)
	}
	checkInstall(d, homeDir)

	// Config
	cfg, err := loadUserConfig(homeDir, *configPath)
	if err != nil {
		d.warn("dotfiles init", "%v", err)
		return finishDoctor(d)
	}
	d.ok("config: shell=%s, name=%q, email=%q", cfg.Shell, cfg.Name, cfg.PersonalEmail)

	checkWindowsHome(d, homeDir)
	checkShell(d, cfg)
	checkMise(d)
	checkManagedFiles(d, homeDir, cfg)
	checkCompletions(d, homeDir, cfg)
	checkGit(d, homeDir, cfg)
	checkClipboard(d)

	return finishDoctor(d)
}

// checkInstall reports the program the former install.sh put into
// ~/.local/bin: it is not updated by mise, and it can shadow mise's dotfiles
// in shells without mise activation (~/.local/bin comes first in PATH).
func checkInstall(d *doctor, homeDir string) {
	exe, err := runningProgram()
	if err != nil {
		return
	}
	problem, fix := legacyInstallHint(homeDir, exe)
	if problem != "" {
		d.warn(fix, "%s", problem)
	}
	if installedWith(exe) == dotfilesMiseToolGo {
		d.hint(switchToReleaseHint, "mise builds dotfiles with Go (%s). The prebuilt release installs faster and needs no Go; to switch:", dotfilesMiseToolGo)
	}
}

// legacyInstallHint returns what to say about an old ~/.local/bin/dotfiles;
// exe is the running program. Empty when there is none.
func legacyInstallHint(homeDir, exe string) (problem, fix string) {
	legacy := filepath.Join(homeDir, ".local", "bin", "dotfiles")
	if _, err := os.Lstat(legacy); err != nil {
		return "", ""
	}
	if installedByMise(exe) {
		return fmt.Sprintf("%s is left over from the former install.sh. mise installs dotfiles now; remove it:", tildePath(legacy)),
			"rm " + legacy
	}
	return fmt.Sprintf("%s was installed by the former install.sh. Switch to mise, then remove it:", tildePath(legacy)),
		fmt.Sprintf("mise use -g %s\nrm %s", dotfilesMiseTool, legacy)
}

func finishDoctor(d *doctor) int {
	fmt.Println()
	if d.problems == 0 {
		fmt.Println("🎉 Everything looks good.")
		return 0
	}
	fmt.Printf("Found %d problem(s). Run the commands shown above to fix them.\n", d.problems)
	return 1
}

func checkShell(d *doctor, cfg UserConfig) {
	if runtime.GOOS == "windows" {
		checkShellWindows(d, cfg)
	} else {
		checkLoginShell(d, cfg)
	}
	if cfg.Shell != "bash" {
		return
	}
	checkBashCompletion(d)
	// Login shells (ssh, macOS Terminal, MSYS2 and Git Bash terminals) read
	// ~/.bash_profile instead of ~/.bashrc. It must load ~/.bashrc, or the
	// setup is missing there.
	home, _ := os.UserHomeDir()
	if name, loads := bashLoginFile(home); name != "" {
		if !loads {
			warnBashLoginFile(d, name)
		}
		return
	}
	// None exists. On Linux, terminals start non-login shells, which read
	// ~/.bashrc. macOS Terminal and MSYS2 terminals start login shells, and
	// their /etc/profile does not load ~/.bashrc. (`dotfiles apply` creates
	// it on Windows and macOS, so does Git Bash.)
	if needsBashProfile() {
		d.warn("dotfiles apply   (creates a ~/.bash_profile that loads ~/.bashrc)",
			"there is no ~/.bash_profile, so the login shells of new terminals do not load ~/.bashrc")
	}
}

// bashLoginFile returns the file login shells of bash read (bash reads only
// the first one that exists; "" if none), and whether it loads ~/.bashrc.
func bashLoginFile(homeDir string) (name string, loadsBashrc bool) {
	for _, name := range []string{".bash_profile", ".bash_login", ".profile"} {
		b, err := os.ReadFile(filepath.Join(homeDir, name))
		if err != nil {
			continue
		}
		return name, bytes.Contains(b, []byte(".bashrc"))
	}
	return "", false
}

// warnBashLoginFile: name is a login file that does not load ~/.bashrc.
func warnBashLoginFile(d *doctor, name string) {
	d.warn("echo '[ -f ~/.bashrc ] && . ~/.bashrc' >> ~/"+name,
		"~/%s does not load ~/.bashrc, so login shells miss the setup", name)
}

func checkLoginShell(d *doctor, cfg UserConfig) {
	login := loginShell()
	if filepath.Base(login) == cfg.Shell {
		d.ok("login shell is %s", login)
		return
	}
	shellPath, err := exec.LookPath(cfg.Shell)
	if err != nil {
		d.warn(installHint(cfg.Shell), "%s is not installed", cfg.Shell)
		return
	}
	d.warn("chsh -s "+shellPath+"\nor set shell = \""+filepath.Base(login)+"\" in ~/.config/dotfiles/config.toml",
		"your login shell is %q, but the config says shell = %q", login, cfg.Shell)
}

func checkBashCompletion(d *doctor) {
	if runtime.GOOS == "darwin" {
		checkBashCompletionMac(d, loginShell())
		return
	}
	if !bashCompletionInstalled() {
		d.warn(installHint("bash-completion"), "bash-completion is not installed: Tab completes only file names")
	}
}

// bashCompletionInstalled looks for the file the managed ~/.bashrc sources.
func bashCompletionInstalled() bool {
	if runtime.GOOS == "windows" {
		// Only MSYS2 has a bash-completion package; its /usr/share is a
		// path Go can only reach through cygpath. Git Bash: nothing to do.
		if _, err := exec.LookPath("pacman"); err != nil {
			return true
		}
		out, err := exec.Command("cygpath", "-w", "/usr/share/bash-completion/bash_completion").Output()
		return err != nil || fileExists(strings.TrimSpace(string(out)))
	}
	return fileExists("/usr/share/bash-completion/bash_completion") || fileExists("/etc/bash_completion")
}

// homebrewPrefixes: Apple Silicon, Intel.
var homebrewPrefixes = []string{"/opt/homebrew", "/usr/local"}

// checkBashCompletionMac: Homebrew has bash-completion (1.x) for the
// system's bash 3.2, and bash-completion@2 for bash 4.2 and newer (Homebrew's
// bash). The managed ~/.bashrc loads the one that works with its bash.
func checkBashCompletionMac(d *doctor, login string) {
	fix, problem := macBashCompletionFix(login, func(name string) bool {
		for _, prefix := range homebrewPrefixes {
			if fileExists(prefix + "/etc/" + name) {
				return true
			}
		}
		return false
	})
	if problem != "" {
		d.warn(fix, "%s", problem)
	}
}

// macBashCompletionFix returns the fix and the problem, or "" if the
// bash-completion for the login shell's bash is installed. has reports
// whether a file below Homebrew's etc exists.
func macBashCompletionFix(login string, has func(name string) bool) (fix, problem string) {
	v1 := has("bash_completion")
	v2 := has("profile.d/bash_completion.sh")
	// /bin/bash is 3.2 on every Mac; another bash is Homebrew's (5.x).
	newBash := login != "/bin/bash" && path.Base(login) == "bash"
	if v1 || (v2 && newBash) {
		return "", ""
	}
	if v2 {
		return "brew uninstall bash-completion@2 && brew install bash-completion",
			"bash-completion@2 needs bash 4.2 or newer, but your login shell is /bin/bash 3.2: Tab completes only file names"
	}
	if newBash {
		return "brew install bash-completion@2", "bash-completion is not installed: Tab completes only file names"
	}
	return "brew install bash-completion", "bash-completion is not installed: Tab completes only file names"
}

// checkShellWindows: Windows has no login shell (and no chsh).
func checkShellWindows(d *doctor, cfg UserConfig) {
	// From PowerShell, bash may not be on the PATH (Git for Windows only adds
	// Git\cmd), or it is WSL's: neither says anything about Git Bash.
	if windowsNativeShell() {
		d.ok("%s", windowsNativeShellNote)
		return
	}
	if _, err := exec.LookPath(cfg.Shell); err != nil {
		d.warn(installHint(cfg.Shell), "%s is not installed", cfg.Shell)
		return
	}
	// SHELL is the default shell of MSYS2 or Git Bash, when bash exports it.
	sh := os.Getenv("SHELL")
	if sh == "" {
		return
	}
	if name := strings.TrimSuffix(path.Base(filepath.ToSlash(sh)), ".exe"); name != cfg.Shell {
		d.warn("set shell = \""+name+"\" in ~/.config/dotfiles/config.toml",
			"your shell is %s, but the config says shell = %q", sh, cfg.Shell)
		return
	}
	d.ok("shell is %s", sh)
}

// checkWindowsHome: dotfiles writes below the Windows home (%USERPROFILE%).
// MSYS2 starts bash with HOME=/home/<user> (db_home: cygwin), which then never
// reads those files. The MSYS2 runtime passes HOME to dotfiles as a Windows
// path (C:\msys64\home\<user>). Git Bash uses the Windows home.
func checkWindowsHome(d *doctor, homeDir string) {
	if runtime.GOOS != "windows" || os.Getenv("HOME") == "" {
		return
	}
	home := wrongWindowsHome(homeDir)
	if home == "" {
		d.ok("HOME is %s, where dotfiles writes", homeDir)
		return
	}
	d.warn(windowsHomeFix(homeDir), "HOME is %s, but dotfiles writes to %s: your shell does not read the files dotfiles writes", home, homeDir)
}

// wrongWindowsHome returns $HOME on Windows if it is not homeDir, the
// directory dotfiles writes to; else "".
func wrongWindowsHome(homeDir string) string {
	home := os.Getenv("HOME")
	if runtime.GOOS != "windows" || home == "" || samePath(home, homeDir) {
		return ""
	}
	return home
}

// windowsHomeFix: the db_home setting exists only in MSYS2 (pacman); Git Bash
// gets another HOME e.g. from HOMEDRIVE/HOMEPATH, setx HOME fixes both.
func windowsHomeFix(homeDir string) string {
	setx := "setx HOME \"" + homeDir + "\""
	copyOld := "Copy what you need from the old HOME (.ssh, .bash_history, ...) to " + homeDir + "."
	if _, err := exec.LookPath("pacman"); err != nil {
		return "Make the Windows home your HOME, then open a new terminal:\n    " + setx + "\n" + copyOld
	}
	return "MSYS2: make the Windows home your HOME, then open a new terminal:\n" +
		"    sed -i 's/^db_home:.*/db_home: windows/' /etc/nsswitch.conf\n" +
		"or: " + setx + "\n" + copyOld
}

// windowsNativeShell reports whether dotfiles runs in PowerShell or cmd, not
// in Git Bash or MSYS2 (they set MSYSTEM). dotfiles doesn't configure those.
func windowsNativeShell() bool {
	return runtime.GOOS == "windows" && os.Getenv("MSYSTEM") == ""
}

const windowsNativeShellNote = "dotfiles sets up bash (and zsh), not PowerShell or cmd: use it in Git Bash or an MSYS2 terminal"

// samePath compares Windows paths: case-insensitive, / or \.
func samePath(a, b string) bool {
	clean := func(p string) string {
		return strings.TrimRight(strings.ToLower(strings.ReplaceAll(p, `\`, "/")), "/")
	}
	return clean(a) == clean(b)
}

func installHint(pkg string) string {
	if runtime.GOOS == "darwin" {
		return "brew install " + pkg
	}
	if runtime.GOOS == "windows" {
		return windowsInstallHint(pkg)
	}
	switch {
	case fileExists("/usr/bin/apt-get"):
		return "sudo apt-get install " + pkg
	case fileExists("/usr/bin/dnf"):
		return "sudo dnf install " + pkg
	case fileExists("/usr/bin/pacman"):
		return "sudo pacman -S " + pkg
	}
	return "install " + pkg + " with your package manager"
}

func windowsInstallHint(pkg string) string {
	if pkg == "git" {
		// Git for Windows reads ~/.config/git/config below the Windows home,
		// like the native tools do; MSYS2's git uses the MSYS2 HOME.
		return "winget install Git.Git"
	}
	if _, err := exec.LookPath("pacman"); err == nil {
		return "pacman -S " + pkg + "   (MSYS2)"
	}
	return "install " + pkg + " (MSYS2: pacman -S " + pkg + ")"
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func checkMise(d *doctor) {
	if _, err := exec.LookPath("mise"); err != nil {
		fix := "curl https://mise.run | sh\ndotfiles apply"
		if runtime.GOOS == "windows" {
			fix = "winget install jdx.mise   (then open a new terminal from the Start menu)\ndotfiles apply"
			if _, err := exec.LookPath("pacman"); err == nil { // MSYS2, not Git Bash
				// MSYS2 does not inherit the Windows PATH by default, so it
				// would not find the program winget installs. /etc/profile
				// reads MSYS2_PATH_TYPE before ~/.bash_profile, so it must
				// come from the Windows environment.
				fix = "winget install jdx.mise\n" +
					"setx MSYS2_PATH_TYPE inherit   (MSYS2 then uses the Windows PATH; open a new terminal from the Start menu)\n" +
					"dotfiles apply"
			}
		}
		d.warn(fix, "mise is not installed")
		return
	}
	tools, err := baseMiseTools()
	if err != nil {
		d.warn("", "could not read the tool list: %v", err)
		return
	}
	if problem, fix := miseTooOld(tools); problem != "" {
		d.warn(fix, "%s", problem)
		return
	}
	var missing []string
	for _, tool := range tools {
		if !miseToolInstalled(tool) {
			missing = append(missing, tool.String())
		}
	}
	if len(missing) > 0 {
		d.warn("dotfiles apply", "tools missing or outdated: %s", strings.Join(missing, ", "))
	} else {
		d.ok("all %d tools installed", len(tools))
	}
}

// checkManagedFiles finds managed files which are missing, edited, or out of
// date compared to this version's templates.
func checkManagedFiles(d *doctor, homeDir string, cfg UserConfig) {
	cacheDir := cacheDirFor(homeDir)
	var missing, edited, outdated []string
	for _, c := range managedConfigs(homeDir, cfg) {
		dest, err := os.ReadFile(c.Destination)
		if err != nil {
			missing = append(missing, tildePath(c.Destination))
			continue
		}
		rendered, err := renderConfig(c, c.Data)
		if err != nil || bytes.Equal(dest, rendered) {
			continue
		}
		if cached, err := os.ReadFile(cacheFileFor(c, cacheDir)); err == nil && bytes.Equal(cached, dest) {
			outdated = append(outdated, tildePath(c.Destination))
		} else {
			edited = append(edited, tildePath(c.Destination))
		}
	}
	switch {
	case len(missing) > 0:
		d.warn("dotfiles apply", "not installed yet: %s", strings.Join(missing, ", "))
	case len(outdated) > 0:
		d.warn("dotfiles apply", "out of date: %s", strings.Join(outdated, ", "))
	}
	if len(edited) > 0 {
		d.warn("dotfiles diff   (shows the changes)\nMove your own settings to ~/.bashrc.local, ~/.zshrc.local or ~/.config/shell/local.sh",
			"edited by hand (apply will stop): %s", strings.Join(edited, ", "))
	}
	if len(missing)+len(outdated)+len(edited) == 0 {
		d.ok("all config files are up to date")
	}
}

func checkGit(d *doctor, homeDir string, cfg UserConfig) {
	if _, err := exec.LookPath("git"); err != nil {
		d.warn(installHint("git"), "git is not installed")
		return
	}
	if err := checkXDGConfigHome(homeDir); err != nil {
		d.warn("", "%v", err)
	}
	// ~/.gitconfig wins over the managed ~/.config/git/config, so an email
	// there disables the per-org emails.
	userFile := filepath.Join(homeDir, ".gitconfig")
	out, err := exec.Command("git", "config", "--file", userFile, "user.email").Output()
	email := strings.TrimSpace(string(out))
	if err == nil && (len(cfg.Orgs) > 0 || email != cfg.PersonalEmail) {
		d.warn("git config --file ~/.gitconfig --unset user.email",
			"~/.gitconfig sets user.email = %s, which overrides the emails from the dotfiles config", email)
	} else {
		d.ok("git identity comes from the dotfiles config")
	}
}

func checkClipboard(d *doctor) {
	if runtime.GOOS != "linux" {
		return
	}
	switch {
	case os.Getenv("WAYLAND_DISPLAY") != "":
		if _, err := exec.LookPath("wl-copy"); err != nil {
			d.warn(installHint("wl-clipboard"), "toClipboard/fromClipboard need wl-clipboard")
		}
	case os.Getenv("DISPLAY") != "":
		if _, err := exec.LookPath("xclip"); err != nil {
			d.warn(installHint("xclip"), "toClipboard/fromClipboard need xclip")
		}
	}
}

// checkCompletions finds kubectl completion files apply has not created yet
// (kubectl installed after the last apply); the shells only source them.
func checkCompletions(d *doctor, homeDir string, cfg UserConfig) {
	if _, err := exec.LookPath("kubectl"); err != nil {
		return
	}
	for _, sh := range completionShells(cfg.Shell) {
		path := filepath.Join(completionsDir(homeDir), "kubectl."+sh)
		if fi, err := os.Stat(path); err != nil || fi.Size() == 0 {
			// apply can only help if kubectl itself works.
			if _, err := kubectlCompletion(sh); err != nil {
				d.warn("", "kubectl does not work, so `k <Tab>` does not complete: %v", err)
			} else {
				d.warn("dotfiles apply", "kubectl completion for %s is missing, so `k <Tab>` does not complete", sh)
			}
			return
		}
	}
	d.ok("kubectl completion is set up")
}
