package main

import "testing"

func TestBackupPathWindowsDrive(t *testing.T) {
	got := backupPath(`C:\Users\me\.local\state\dotfiles\installed_cache`, `C:\Users\me\.bashrc`)
	if want := `C:\Users\me\.local\state\dotfiles\backup\C\Users\me\.bashrc`; got != want {
		t.Errorf("backupPath = %q, want %q", got, want)
	}
}
