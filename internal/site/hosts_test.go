package site

import (
	"strings"
	"testing"
)

func TestRenderHostsBlockIdempotentAndPreservesUserLines(t *testing.T) {
	initial := "127.0.0.1 localhost\n# user comment\n192.168.1.10 mynas\n"
	first := RenderHostsBlock(initial, []string{"app.test", "blog.test"})

	if !strings.Contains(first, "192.168.1.10 mynas") {
		t.Fatal("user entry was lost")
	}
	if !strings.Contains(first, "127.0.0.1  app.test") {
		t.Fatal("missing app.test IPv4")
	}
	if !strings.Contains(first, "::1        blog.test") {
		t.Fatal("missing blog.test IPv6")
	}

	second := RenderHostsBlock(first, []string{"app.test", "blog.test"})
	if first != second {
		t.Errorf("RenderHostsBlock is not idempotent:\n--- first ---\n%s\n--- second ---\n%s", first, second)
	}

	cleared := RenderHostsBlock(second, nil)
	if strings.Contains(cleared, hostsBegin) || strings.Contains(cleared, "app.test") {
		t.Errorf("expected managed block to be removed when empty, got:\n%s", cleared)
	}
	if !strings.Contains(cleared, "192.168.1.10 mynas") {
		t.Fatal("user entry lost after clearing managed block")
	}
}
