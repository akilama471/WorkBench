//go:build !windows

package platform

// EnsureElevated is a no-op on non-Windows platforms.
func EnsureElevated() (alreadyElevated bool, err error) {
	return true, nil
}
