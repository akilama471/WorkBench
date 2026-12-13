package version

import (
	"strings"
	"testing"
)

func TestStringIncludesVersion(t *testing.T) {
	got := String()
	if !strings.Contains(got, Version) {
		t.Fatalf("String() = %q, want it to contain version %q", got, Version)
	}
	if !strings.Contains(got, "commit") {
		t.Fatalf("String() = %q, want it to mention commit", got)
	}
}

func TestFullIncludesBuildDetails(t *testing.T) {
	got := Full()
	for _, want := range []string{"WorkBench " + Version, "runtime:"} {
		if !strings.Contains(got, want) {
			t.Fatalf("Full() = %q, want it to contain %q", got, want)
		}
	}
}
