package mcpctl

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"yanta/internal/config"
)

// freePort returns a currently-free localhost TCP port.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// setup isolates config in a temp YANTA_HOME with a known MCP config.
func setup(t *testing.T, enabled bool, port int) {
	t.Helper()
	t.Setenv("YANTA_HOME", t.TempDir())
	t.Setenv("YANTA_ENABLE_MCP", "") // ensure the env override is off
	config.ResetForTesting()
	if err := config.SetMCPConfig(config.MCPConfig{Enabled: enabled, Port: port}); err != nil {
		t.Fatal(err)
	}
}

func TestManagerStartStop(t *testing.T) {
	port := freePort(t)
	setup(t, true, port)

	m := NewManager(nil) // lifecycle only; tools are never invoked, so a nil vault is fine
	if err := m.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	st := m.Status()
	if !st.Running {
		t.Error("expected Running after Start")
	}
	if st.URL == "" || st.Port != port {
		t.Errorf("unexpected status: %+v", st)
	}
	discovery := filepath.Join(config.GetAppRootDirectory(), "mcp.json")
	if _, err := os.Stat(discovery); err != nil {
		t.Errorf("expected mcp.json to exist: %v", err)
	}

	if err := m.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if m.Status().Running {
		t.Error("expected not Running after Stop")
	}
	if _, err := os.Stat(discovery); !os.IsNotExist(err) {
		t.Error("expected mcp.json to be removed after Stop")
	}
}

func TestManagerStartIsIdempotent(t *testing.T) {
	setup(t, true, freePort(t))
	m := NewManager(nil)
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	if err := m.Start(); err != nil { // second Start is a no-op
		t.Fatalf("second Start should be a no-op, got %v", err)
	}
	_ = m.Stop(context.Background())
}

func TestServiceSetEnabledTogglesLifecycle(t *testing.T) {
	setup(t, false, freePort(t))

	s := NewService(NewManager(nil))
	ctx := context.Background()

	st, err := s.SetEnabled(ctx, true)
	if err != nil {
		t.Fatalf("SetEnabled(true): %v", err)
	}
	if !st.Running || !st.Enabled {
		t.Errorf("expected running+enabled: %+v", st)
	}
	if !config.GetMCPConfig().Enabled {
		t.Error("enabled flag not persisted to config")
	}

	st, err = s.SetEnabled(ctx, false)
	if err != nil {
		t.Fatalf("SetEnabled(false): %v", err)
	}
	if st.Running || st.Enabled {
		t.Errorf("expected stopped+disabled: %+v", st)
	}
	if config.GetMCPConfig().Enabled {
		t.Error("disabled flag not persisted to config")
	}
}

func TestStatusWhenStoppedUsesDefaultPort(t *testing.T) {
	setup(t, false, 0)
	st := NewManager(nil).Status()
	if st.Running {
		t.Error("expected not running")
	}
	if st.Port != defaultPort {
		t.Errorf("expected default port %d, got %d", defaultPort, st.Port)
	}
}

// openStream dials the server and sends a request with no terminating blank
// line, so the connection stays active and http.Server.Shutdown blocks on it.
func openStream(t *testing.T, port int) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := conn.Write([]byte("GET / HTTP/1.1\r\nHost: 127.0.0.1\r\n")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	return conn
}

func requireClosed(t *testing.T, conn net.Conn) {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Error("old connection still open after restart")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Error("old connection was not force-closed")
	}
}

func TestRegenerateTokenWithOpenStream(t *testing.T) {
	port := freePort(t)
	setup(t, true, port)
	svc := NewService(NewManager(nil))
	ctx := context.Background()
	st, err := svc.SetEnabled(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.mgr.Stop(context.Background()) })
	oldToken := st.Token
	conn := openStream(t, port)

	st, err = svc.RegenerateToken(ctx)
	if err != nil {
		t.Fatalf("RegenerateToken: %v", err)
	}
	if !st.Running {
		t.Fatalf("server not running after RegenerateToken: %+v", st)
	}
	if st.Token == "" || st.Token == oldToken {
		t.Errorf("token not rotated: old %q new %q", oldToken, st.Token)
	}
	requireClosed(t, conn)
}

func TestSetPortRestartsWithOpenStreamAndValidatesRange(t *testing.T) {
	portA, portB := freePort(t), freePort(t)
	setup(t, true, portA)
	svc := NewService(NewManager(nil))
	ctx := context.Background()
	if _, err := svc.SetEnabled(ctx, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.mgr.Stop(context.Background()) })
	conn := openStream(t, portA)

	st, err := svc.SetPort(ctx, portB)
	if err != nil {
		t.Fatalf("SetPort: %v", err)
	}
	if !st.Running || st.Port != portB || config.GetMCPConfig().Port != portB {
		t.Fatalf("not restarted on new port %d: %+v (config %d)", portB, st, config.GetMCPConfig().Port)
	}
	requireClosed(t, conn)

	for _, bad := range []int{0, 80, 70000} {
		if _, err := svc.SetPort(ctx, bad); err == nil {
			t.Errorf("SetPort(%d) succeeded, want range error", bad)
		}
		if got := config.GetMCPConfig().Port; got != portB {
			t.Errorf("SetPort(%d) changed config port to %d", bad, got)
		}
	}
}

func TestStartRemovesStaleDiscoveryOnBindFailure(t *testing.T) {
	port := freePort(t)
	setup(t, true, port)
	squatter, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatal(err)
	}
	defer squatter.Close()
	if err := os.WriteFile(discoveryPath(), []byte(`{"url":"http://127.0.0.1:1/","token":"old","pid":1}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := NewManager(nil).Start(); err == nil {
		t.Fatal("Start succeeded on an occupied port")
	}
	if _, err := os.Stat(discoveryPath()); !os.IsNotExist(err) {
		t.Errorf("stale mcp.json survived a bind failure: %v", err)
	}
}
