package cli

import "testing"

func TestRewriteDSNHost(t *testing.T) {
	got, err := rewriteDSNHost("postgres://user:pass@postgresql:5432/hnb_platform?sslmode=disable", "127.0.0.1:12345")
	if err != nil {
		t.Fatal(err)
	}
	want := "postgres://user:pass@127.0.0.1:12345/hnb_platform?sslmode=disable"
	if got != want {
		t.Fatalf("rewrite = %q, want %q", got, want)
	}
	if _, err := rewriteDSNHost("not-a-dsn", "127.0.0.1:1"); err == nil {
		t.Fatal("expected invalid DSN error")
	}
}

func TestParseForwardedPort(t *testing.T) {
	cases := map[string]struct {
		port int
		ok   bool
	}{
		"Forwarding from 127.0.0.1:54321 -> 5432": {54321, true},
		"Forwarding from [::1]:54322 -> 5432":     {54322, true},
		"Handling connection for 54321":           {0, false},
	}
	for line, want := range cases {
		port, ok := parseForwardedPort(line)
		if port != want.port || ok != want.ok {
			t.Fatalf("parse(%q) = %d,%v want %d,%v", line, port, ok, want.port, want.ok)
		}
	}
}

func TestShouldResetFreshSchema(t *testing.T) {
	cases := []struct {
		ledger int
		exists bool
		users  int
		want   bool
	}{
		{0, false, 0, false},
		{0, true, 0, true},
		{0, true, 1, false},
		{1, true, 0, false},
	}
	for _, tc := range cases {
		if got := shouldResetFreshSchema(tc.ledger, tc.exists, tc.users); got != tc.want {
			t.Fatalf("shouldResetFreshSchema(%d,%v,%d) = %v want %v", tc.ledger, tc.exists, tc.users, got, tc.want)
		}
	}
}
