//go:build !windows

package main

import "os/exec"

func hideConsole(cmd *exec.Cmd) {}

// imeOff is Windows only.
func imeOff(hwnd uintptr) {}
