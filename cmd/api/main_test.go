package main

import "testing"

func TestListenAddress(t *testing.T) {
	for raw, want := range map[string]string{"": "0.0.0.0:8080", "10000": "0.0.0.0:10000", "65535": "0.0.0.0:65535"} {
		if got, err := listenAddress(raw); err != nil || got != want {
			t.Errorf("PORT %q got %q, %v", raw, got, err)
		}
	}
	for _, raw := range []string{"0", "-1", "65536", "localhost:8080", "abc"} {
		if _, err := listenAddress(raw); err == nil {
			t.Errorf("accepted PORT %q", raw)
		}
	}
}
