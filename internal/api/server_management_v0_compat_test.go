package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/api/handlers/management"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/config"
)

func homelabManagementRequest(t *testing.T, compat string) func(method, path, body string, key bool) int {
	t.Helper()
	gin.SetMode(gin.TestMode)
	t.Setenv(managementV0CompatEnv, compat)
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("port: 8317\nremote-management: {secret-key: test-password}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg.AuthDir = t.TempDir()
	cfg.Plugins.Dir = filepath.Dir(path)
	h := management.NewHandler(cfg, path, nil)
	h.SetLocalPassword("test-password")
	s := &Server{cfg: cfg, engine: gin.New(), mgmt: h}
	s.managementRoutesEnabled.Store(true)
	s.registerManagementRoutes()
	return func(method, path, body string, key bool) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:1234"
		if key {
			req.Header.Set("Authorization", "Bearer test-password")
		}
		rec := httptest.NewRecorder()
		s.engine.ServeHTTP(rec, req)
		return rec.Code
	}
}

// The management paths the homelab's clients call. A 404 here means an upstream release moved one of
// them: bring it back in server_management_v0_compat.go, or change the client (HOMELAB.md).
func TestHomelabManagementPathsInUse(t *testing.T) {
	do := homelabManagementRequest(t, "1")
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{"GET", "/v0/management/auth-files", "", 200},                        // T3 Code, Waybar
		{"GET", "/v0/management/auth-files/models?name=x", "", 0},            // T3 Code
		{"POST", "/v0/management/api-call", "{}", 400},                       // T3 Code, Waybar
		{"GET", "/v8/management/credentials", "", 200},                       // homelab scripts
		{"GET", "/v8/management/observability/usage/queue?count=0", "", 400}, // agent-history poller
	} {
		got := do(tc.method, tc.path, tc.body, true)
		if got == http.StatusNotFound || (tc.want != 0 && got != tc.want) {
			t.Errorf("%s %s: status=%d want=%d", tc.method, tc.path, got, tc.want)
		}
		if got := do(tc.method, tc.path, tc.body, false); got != http.StatusUnauthorized {
			t.Errorf("%s %s without key: status=%d want=401", tc.method, tc.path, got)
		}
	}
}

func TestHomelabManagementV0CompatOffByDefault(t *testing.T) {
	if got := homelabManagementRequest(t, "")("GET", "/v0/management/auth-files", "", true); got != http.StatusNotFound {
		t.Fatalf("status=%d want=404", got)
	}
}
