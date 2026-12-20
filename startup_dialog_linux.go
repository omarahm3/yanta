//go:build linux

package main

import "os/exec"

func showStartupErrorDialog(body string) {
	zenity, err := exec.LookPath("zenity")
	if err != nil {
		return
	}
	_ = exec.Command(zenity, "--error", "--title=YANTA failed to start", "--no-markup", "--text="+body).Run()
}
