//go:build !windows

package platform

// VCRedistIssue reports missing Windows VC++ runtime dependencies. On non-Windows
// platforms there is no VC++ redistributable to check.
func VCRedistIssue() string { return "" }
