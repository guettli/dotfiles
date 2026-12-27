// dotfiles is now shellenv (https://github.com/guettli/shellenv). This last
// version of dotfiles writes none of its own files any more: it installs
// shellenv with mise and runs it. `shellenv apply` takes over a dotfiles
// install (imports its config, removes its files and the dotfiles program).
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
)

// version is set by goreleaser (-ldflags "-X main.version=...").
var version = ""

func getVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

const usage = `dotfiles is now shellenv: ` + shellenvURL + `

Every command runs shellenv (installed with mise, if needed):
  dotfiles apply      Install shellenv and run "shellenv apply" (takes over dotfiles)
  dotfiles update     The same
  dotfiles diff       shellenv diff
  dotfiles doctor     shellenv doctor
  dotfiles tips       shellenv tips
  dotfiles uninstall  Tells how to uninstall shellenv
  dotfiles version    Print the version of dotfiles
`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Print(usage)
		return 1
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "apply", "update", "init":
		return runApply(cmd, rest)
	case "diff":
		return runForward(cmd, rest, "force")
	case "doctor", "tips":
		return runForward(cmd, rest)
	case "uninstall":
		fmt.Printf("dotfiles is now shellenv (%s).\n", shellenvURL)
		fmt.Println("If you ran `dotfiles apply` since, shellenv took over: uninstall it with")
		fmt.Println("    shellenv uninstall")
		return 1
	case "version", "--version":
		fmt.Println(getVersion())
		return 0
	case "help", "-h", "--help":
		fmt.Print(usage)
		return 0
	default:
		fmt.Printf("Unknown command: %s\n\n", cmd)
		fmt.Print(usage)
		return 1
	}
}

// parseFlags parses the flags dotfiles had for command. Those which shellenv
// has too (passThrough) are returned as shellenv arguments; the others are
// accepted, so old scripts keep working, but have no effect.
func parseFlags(command string, args []string, passThrough ...string) (shellenvArgs []string, fs *flag.FlagSet, ok bool) {
	fs = flag.NewFlagSet("dotfiles "+command, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	bools := map[string]*bool{}
	for _, name := range []string{"force", "no-apply"} {
		bools[name] = fs.Bool(name, false, "")
	}
	for _, name := range []string{"config", "name", "email", "org-url", "org-email", "shell", "profile"} {
		fs.String(name, "", "")
	}
	if err := fs.Parse(args); err != nil {
		return nil, fs, false
	}
	for _, name := range passThrough {
		if *bools[name] {
			shellenvArgs = append(shellenvArgs, "--"+name)
		}
	}
	return append(shellenvArgs, fs.Args()...), fs, true
}

func hello() {
	fmt.Printf("ℹ️  dotfiles is now shellenv: %s\n", shellenvURL)
	fmt.Println("   This runs shellenv; from now on, use `shellenv` instead of `dotfiles`.")
	fmt.Println()
}

// runApply installs shellenv, runs `shellenv apply` (which takes over the
// dotfiles install), then removes what is left of the dotfiles program.
func runApply(command string, args []string) int {
	var passThrough []string
	if command != "init" { // init's --force meant: overwrite the config
		passThrough = []string{"force"}
	}
	sargs, fs, ok := parseFlags(command, args, passThrough...)
	if !ok {
		return 2
	}
	hello()
	for _, name := range []string{"config", "profile", "org-url", "org-email"} {
		if fs.Lookup(name).Value.String() != "" {
			fmt.Printf("❌ --%s is not supported any more. shellenv imports ~/.config/dotfiles/config.toml;\n", name)
			fmt.Printf("   or set profile and orgs in ~/.config/shellenv/config.toml, see %s#configuration\n", shellenvURL)
			return 2
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Printf("❌ %v\n", err)
		return 1
	}
	if !haveMise() {
		return 1
	}
	shellenv, err := installShellenv(home)
	if err != nil {
		fmt.Printf("❌ %v\n", err)
		return 1
	}
	if command == "update" && fs.Lookup("no-apply").Value.String() == "true" {
		return 0
	}
	if command == "init" {
		setIdentity(home, fs.Lookup("name").Value.String(), fs.Lookup("email").Value.String())
	}
	code := runIn(home, append(shellenv, append([]string{"apply"}, sargs...)...)...)
	if code != 0 {
		return code
	}
	removeDotfiles(home)
	return 0
}

// runForward runs `shellenv <command>`, with the pinned shellenv release if
// no recent one is installed. It changes no config.
func runForward(command string, args []string, passThrough ...string) int {
	sargs, _, ok := parseFlags(command, args, passThrough...)
	if !ok {
		return 2
	}
	if command != "tips" {
		hello()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Printf("❌ %v\n", err)
		return 1
	}
	shellenv := installedShellenv(home)
	if shellenv == nil {
		if !haveMise() {
			return 1
		}
		shellenv = pinnedShellenv()
	}
	return runIn(home, append(shellenv, append([]string{command}, sargs...)...)...)
}

func haveMise() bool {
	if _, err := exec.LookPath("mise"); err == nil {
		return true
	}
	fmt.Printf(`❌ mise is not installed (or not on PATH). shellenv, which replaces dotfiles,
   is installed with it. Install shellenv, it installs mise too:

      curl -fsSL https://raw.githubusercontent.com/guettli/shellenv/main/install.sh | sh

   On Windows, and for more, see %s#readme
`, shellenvURL)
	return false
}

// setIdentity sets git's user.name and user.email (from `dotfiles init
// --name --email`) if git has none yet. Before `shellenv apply`, so it does
// not ask for them. In ~/.gitconfig, the user's file: without --file, git
// would write to ~/.config/git/config (managed) if ~/.gitconfig is missing.
func setIdentity(home, name, email string) {
	for key, value := range map[string]string{"user.name": name, "user.email": email} {
		if value == "" || gitGlobal(key) != "" {
			continue
		}
		out, err := exec.Command("git", "config", "--file", filepath.Join(home, ".gitconfig"), key, value).CombinedOutput()
		if err != nil {
			fmt.Printf("⚠️  git config %s: %v: %s\n", key, err, strings.TrimSpace(string(out)))
		}
	}
}

func gitGlobal(key string) string {
	out, err := exec.Command("git", "config", "--global", key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// runIn runs a program in dir with this program's stdin, stdout and stderr
// and returns its exit code.
func runIn(dir string, args ...string) int {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode()
		}
		fmt.Printf("❌ %s: %v\n", strings.Join(args, " "), err)
		return 1
	}
	return 0
}
