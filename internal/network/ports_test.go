package network

import (
	"net"
	"testing"
)

func TestIsFreeAndFindFree(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to bind ephemeral port: %v", err)
	}
	defer ln.Close()

	usedPort := ln.Addr().(*net.TCPAddr).Port
	if IsFree(usedPort) {
		t.Errorf("IsFree(%d) = true while bound, want false", usedPort)
	}

	freePort, err := FindFree(usedPort)
	if err != nil {
		t.Fatalf("FindFree(%d) error = %v", usedPort, err)
	}
	if freePort == usedPort {
		t.Errorf("FindFree(%d) returned busy port %d", usedPort, freePort)
	}
	if !IsFree(freePort) {
		t.Errorf("FindFree returned port %d that is not free", freePort)
	}
}

func TestIsFreeInvalidPort(t *testing.T) {
	if IsFree(0) {
		t.Error("IsFree(0) should be false")
	}
	if IsFree(70000) {
		t.Error("IsFree(70000) should be false")
	}
}
