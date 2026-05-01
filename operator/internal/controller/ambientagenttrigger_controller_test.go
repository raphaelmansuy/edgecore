package controller

import "testing"

func TestDefaultRoute(t *testing.T) {
	cases := map[string]string{
		"":      "/run",
		"run":   "/run",
		"/cron": "/cron",
	}
	for in, want := range cases {
		if got := defaultRoute(in); got != want {
			t.Fatalf("defaultRoute(%q) = %q, want %q", in, got, want)
		}
	}
}
