package middleware

import (
	"github.com/gin-gonic/gin"

	"github.com/dezhishen/now-and-again/backend/pkg/scopes"
)

const (
	authMethodJWT    = "jwt"
	authMethodAPIKey = "api_key"
)

// authMethodAction encapsulates the authorization behavior that differs between
// JWT sessions and API-key requests. Registered in authMethodActions.
type authMethodAction interface {
	Name() string
	ScopeGuard(c *gin.Context) (status int, message string)
	AdminGuard(c *gin.Context, av AdminValidator, userID string) (status int, message string)
	OwnerGuard(c *gin.Context, fv FamilyValidator, userID, familyID string) (status int, message string)
}

type jwtAuthAction struct{}

func (jwtAuthAction) Name() string { return authMethodJWT }

func (jwtAuthAction) ScopeGuard(*gin.Context) (int, string) { return 0, "" }

func (jwtAuthAction) AdminGuard(c *gin.Context, av AdminValidator, userID string) (int, string) {
	if av == nil || !av.IsAdmin(userID) {
		return 403, "admin role required"
	}
	return 0, ""
}

func (jwtAuthAction) OwnerGuard(c *gin.Context, fv FamilyValidator, userID, familyID string) (int, string) {
	if err := fv.IsOwner(userID, familyID); err != nil {
		return 403, "family owner required"
	}
	return 0, ""
}

type apiKeyAuthAction struct{}

func (apiKeyAuthAction) Name() string { return authMethodAPIKey }

func contextScopes(c *gin.Context) []string {
	granted, _ := c.Get("api_key_scopes")
	list, _ := granted.([]string)
	return list
}

func (apiKeyAuthAction) ScopeGuard(c *gin.Context) (int, string) {
	required := scopes.RouteScope(c.Request.Method, c.FullPath())
	if required == "" {
		return 403, "route scope not configured"
	}
	if !scopes.Has(contextScopes(c), required) {
		return 403, "insufficient scope, need: " + required
	}
	return 0, ""
}

func (apiKeyAuthAction) AdminGuard(c *gin.Context, _ AdminValidator, _ string) (int, string) {
	if !scopes.Has(contextScopes(c), scopes.AdminRead) {
		return 403, "admin scope required"
	}
	return 0, ""
}

func (apiKeyAuthAction) OwnerGuard(c *gin.Context, _ FamilyValidator, _, _ string) (int, string) {
	if !scopes.Has(contextScopes(c), scopes.FamilyAdmin) {
		return 403, "family admin scope required"
	}
	return 0, ""
}

var authMethodActions = map[string]authMethodAction{
	authMethodJWT:    jwtAuthAction{},
	authMethodAPIKey: apiKeyAuthAction{},
}

func authMethodActionFor(method string) authMethodAction {
	if action := authMethodActions[method]; action != nil {
		return action
	}
	return authMethodActions[authMethodJWT]
}
