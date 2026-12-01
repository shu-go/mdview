//go:build !windows && !linux && !darwin

package workspace

func isRemote(string) bool { return false }
