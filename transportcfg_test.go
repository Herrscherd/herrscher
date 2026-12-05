package main

import "testing"

func TestBindAddrDefaultsToLoopback(t *testing.T) {
	t.Setenv("HERRSCHER_BIND", "")
	if got := bindAddr(); got != "127.0.0.1:0" {
		t.Fatalf("default bind = %q, want 127.0.0.1:0", got)
	}
	t.Setenv("HERRSCHER_BIND", "0.0.0.0:9443")
	if got := bindAddr(); got != "0.0.0.0:9443" {
		t.Fatalf("override bind = %q, want 0.0.0.0:9443", got)
	}
}
