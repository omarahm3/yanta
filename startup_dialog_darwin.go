//go:build darwin

package main

import "os/exec"

func showStartupErrorDialog(body string) {
	_ = exec.Command(
		"osascript",
		"-e", "on run argv",
		"-e", `display alert "YANTA failed to start" message (item 1 of argv) as critical`,
		"-e", "end run",
		body,
	).Run()
}
