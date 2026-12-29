package main

import "testing"

func TestIsLoopbackAddress(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8787", "localhost:8787", "[::1]:8787"} {
		if !isLoopbackAddress(addr) {
			t.Errorf("expected %q to be loopback", addr)
		}
	}
	for _, addr := range []string{"0.0.0.0:8787", ":8787", "192.0.2.1:8787", "bad-address"} {
		if isLoopbackAddress(addr) {
			t.Errorf("expected %q not to be loopback", addr)
		}
	}
}
