package workspace

import (
	"path/filepath"

	"golang.org/x/sys/windows"

	"github.com/shu-go/mdview/internal/safepath"
)

// isRemote reports whether p is on a network volume (UNC path or mapped
// drive), where change notifications are unreliable.
func isRemote(p string) bool {
	if safepath.IsNetwork(p) {
		return true
	}
	root, err := windows.UTF16PtrFromString(filepath.VolumeName(p) + `\`)
	if err != nil {
		return false
	}
	return windows.GetDriveType(root) == windows.DRIVE_REMOTE
}
