package auth

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"waqd/waqd-website-go/database"
)

const userContextKey = "auth.user"

// Middleware returns an Echo middleware that extracts a Bearer token from
// the Authorization header or cookie, validates it, and stores the user
// in the request context. Returns 401 if authentication fails.
func (auth *Authenticator) Middleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			tokenString := extractBearerToken(c)
			user, err := auth.GetCurrentUser(tokenString)
			if err != nil {
				return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
			}
			if user == nil {
				return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
			}
			c.Set(userContextKey, user)
			return next(c)
		}
	}
}

// RequirePermission returns middleware that checks the authenticated user
// has all of the given permissions. Must be used after Middleware().
func (auth *Authenticator) RequirePermission(permissions ...string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			user := UserFromContext(c)
			if user == nil {
				return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
			}
			for _, required := range permissions {
				if !hasPermission(user, required) {
					return echo.NewHTTPError(http.StatusUnauthorized, "Permissions")
				}
			}
			return next(c)
		}
	}
}

// UserFromContext retrieves the authenticated user from the request context.
// Returns nil if no user is present (middleware not applied or failed).
func UserFromContext(c *echo.Context) *database.User {
	value := c.Get(userContextKey)
	if value == nil {
		return nil
	}
	user, ok := value.(*database.User)
	if !ok {
		return nil
	}
	return user
}

// extractBearerToken reads the Authorization header or cookie and returns
// the token if the scheme is "Bearer" (case-insensitive).
func extractBearerToken(c *echo.Context) string {
	// Header first: "Authorization: Bearer <token>"
	headerValue := c.Request().Header.Get("Authorization")
	if headerValue != "" {
		scheme, token, found := strings.Cut(headerValue, " ")
		if found && strings.EqualFold(scheme, "Bearer") {
			return token
		}
	}

	// Cookie fallback: "Authorization: Bearer <token>"
	cookieValue, err := c.Cookie("Authorization")
	if err == nil && cookieValue != nil && cookieValue.Value != "" {
		scheme, token, found := strings.Cut(cookieValue.Value, " ")
		if found && strings.EqualFold(scheme, "Bearer") {
			return token
		}
	}

	return ""
}

func hasPermission(user *database.User, permission string) bool {
	for _, existing := range user.Permissions {
		if existing == permission {
			return true
		}
	}
	return false
}
