package workspace

import "golang.org/x/sys/unix"

// isRemote reports whether p is on a network (or FUSE) file system, where
// inotify does not see changes made elsewhere.
func isRemote(p string) bool {
	var st unix.Statfs_t
	if err := unix.Statfs(p, &st); err != nil {
		return false
	}
	switch uint32(st.Type) {
	case 0x6969, // NFS
		0x517b,     // SMB
		0xff534d42, // CIFS
		0xfe534d42, // SMB2
		0x01021997, // 9P (e.g. WSL)
		0x65735546: // FUSE (sshfs, rclone, ...)
		return true
	}
	return false
}
