package mcpbridge

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"

	"yanta/internal/config"
)

func setHome(t *testing.T) {
	t.Helper()
	t.Setenv("YANTA_HOME", t.TempDir())
	config.ResetForTesting()
	t.Cleanup(config.ResetForTesting)
}

func writeDiscoveryFile(t *testing.T, d map[string]any) {
	t.Helper()
	data, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.MCPDiscoveryPath(), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func exitedPID(t *testing.T) int {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	return cmd.Process.Pid
}

func TestRunRefusesStaleDiscovery(t *testing.T) {
	cases := map[string]func(t *testing.T) int{
		"zero pid":       func(*testing.T) int { return 0 },
		"nonexistent":    func(*testing.T) int { return math.MaxInt32 },
		"exited process": exitedPID,
		"other user's process": func(t *testing.T) int {
			if os.Geteuid() == 0 {
				t.Skip("root can signal every process")
			}
			return 1
		},
	}
	for name, pid := range cases {
		t.Run(name, func(t *testing.T) {
			setHome(t)
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				w.WriteHeader(http.StatusUnauthorized)
			}))
			defer srv.Close()
			writeDiscoveryFile(t, map[string]any{"url": srv.URL, "token": "secret", "pid": pid(t)})

			err := Run(context.Background())
			if err == nil || !strings.Contains(err.Error(), "isn't running") || !strings.Contains(err.Error(), "stale discovery file") {
				t.Fatalf("err = %v, want stale discovery error", err)
			}
			if n := hits.Load(); n != 0 {
				t.Fatalf("server got %d request(s); the token must not be sent to a stale endpoint", n)
			}
		})
	}
}

func TestReadDiscovery(t *testing.T) {
	cases := []struct {
		name    string
		file    map[string]any
		wantErr string
	}{
		{name: "missing file", wantErr: "discovery file not found"},
		{name: "empty url", file: map[string]any{"token": "t", "pid": 1}, wantErr: "no url"},
		{name: "empty token", file: map[string]any{"url": "http://127.0.0.1:1/", "pid": 1}, wantErr: "no token"},
		{name: "valid", file: map[string]any{"url": "http://127.0.0.1:1/", "token": "t", "pid": 42}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setHome(t)
			if tc.file != nil {
				writeDiscoveryFile(t, tc.file)
			}
			d, err := readDiscovery()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if d.URL != "http://127.0.0.1:1/" || d.Token != "t" || d.PID != 42 {
				t.Errorf("got %+v", d)
			}
		})
	}
}

func TestAuthTransport_SetsBearer(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get("Authorization")
	}))
	defer srv.Close()

	client := &http.Client{Transport: &authTransport{token: "tok", base: http.DefaultTransport}}
	req, err := http.NewRequest(http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if got != "Bearer tok" {
		t.Errorf("Authorization = %q, want Bearer tok", got)
	}
	if req.Header.Get("Authorization") != "" {
		t.Error("authTransport mutated the caller's request")
	}
}
