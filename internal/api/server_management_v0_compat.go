package api

import (
	"os"

	"github.com/gin-gonic/gin"
)

// managementV0CompatEnv turns the routes below on. It is off by default, so upstream's own tests
// (which expect 404 on the retired paths) keep passing unchanged.
const managementV0CompatEnv = "HOMELAB_MANAGEMENT_V0_COMPAT"

// registerManagementV0CompatRoutes brings back, on this fork only, the three /v0/management routes
// that clients we do not control still call: T3 Code's CLIProxy hub (Usage -> Limits) and the
// Waybar CodexBar plugin. Upstream retired them in v8.2.0 (PR #9463). Each one uses the same handler
// as its /v8/management equivalent, with the same management key. See HOMELAB.md.
func (s *Server) registerManagementV0CompatRoutes(v0 *gin.RouterGroup) {
	if os.Getenv(managementV0CompatEnv) != "1" {
		return
	}
	v0.GET("/auth-files", s.mgmt.ListAuthFiles)            // /v8/management/credentials
	v0.GET("/auth-files/models", s.mgmt.GetAuthFileModels) // /v8/management/credentials/models
	v0.POST("/api-call", s.mgmt.APICall)                   // /v8/management/requests/api-call
}
