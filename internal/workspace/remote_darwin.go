package workspace

import "golang.org/x/sys/unix"

// isRemote reports whether p is on a volume that is not local (network
// shares), where change notifications are unreliable.
func isRemote(p string) bool {
	var st unix.Statfs_t
	if err := unix.Statfs(p, &st); err != nil {
		return false
	}
	return st.Flags&unix.MNT_LOCAL == 0
}
