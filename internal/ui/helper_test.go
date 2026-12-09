package ui

import "os/exec"

func runAlive(pid string) bool { return exec.Command("kill", "-0", pid).Run() == nil }
