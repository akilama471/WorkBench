package platform

import "testing"

func TestVCRedistIssueDoesNotPanic(t *testing.T) {
	// The check is platform-specific; on non-Windows it must return empty.
	// On Windows it may or may not report an issue depending on the host.
	_ = VCRedistIssue()
}
