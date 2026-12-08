//go:build !windows

package network

// Owner returns the process owning a listening TCP port on Unix systems.
func Owner(port int) (OwnerInfo, bool) {
	return OwnerInfo{}, false
}
