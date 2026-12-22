// Package user contains the HTTP routes for /api/user.
package user

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"waqd/waqd-website-go/auth"
	"waqd/waqd-website-go/database"
	"waqd/waqd-website-go/mail"
	"waqd/waqd-website-go/util"
)

// Routes holds dependencies and registers handlers.
type Routes struct {
	users  *database.UserStore
	sender mail.Sender
}

// NewRoutes creates a Routes instance.
func NewRoutes(users *database.UserStore, sender mail.Sender) *Routes {
	return &Routes{users: users, sender: sender}
}

// Register mounts user routes onto the given Echo group (requires auth middleware).
func (r *Routes) Register(g *echo.Group) {
	g.GET("/me", r.getCurrentUser)
	g.PUT("/users/:username/password", r.setUserPassword)
	g.PUT("/users/:username/email", r.setUserEmail)
	g.PUT("/users/:username/username", r.setUsername)
}

// RegisterAdmin mounts admin-only routes onto the given Echo group
// (requires auth + admin permission middleware).
func (r *Routes) RegisterAdmin(g *echo.Group) {
	g.GET("/users", r.listUsers)
	g.POST("/users", r.addUser)
	g.DELETE("/users/:username", r.deleteUser)
}

// --- request/response types ---

type userInfo struct {
	Username    string   `json:"username"`
	Email       *string  `json:"email"`
	Permissions []string `json:"permissions"`
	WidgetKey   *string  `json:"widget_key"`
}

type userListItem struct {
	Username    string   `json:"username"`
	Email       *string  `json:"email"`
	Permissions []string `json:"permissions"`
}

// --- handlers ---

func (r *Routes) getCurrentUser(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}

	widgetKey, err := r.users.GetOrCreateWidgetKey(currentUser.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	return c.JSON(http.StatusOK, userInfo{
		Username:    currentUser.Username,
		Email:       currentUser.Email,
		Permissions: currentUser.Permissions,
		WidgetKey:   &widgetKey,
	})
}

func (r *Routes) listUsers(c *echo.Context) error {
	users, err := r.users.GetAllUsers()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	items := make([]userListItem, len(users))
	for i, user := range users {
		items[i] = userListItem{
			Username:    user.Username,
			Email:       user.Email,
			Permissions: user.Permissions,
		}
	}
	return c.JSON(http.StatusOK, items)
}

func (r *Routes) addUser(c *echo.Context) error {
	var item userListItem
	if err := c.Bind(&item); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	// Random password — the admin UI doesn't set one; user resets via email.
	randomPassword := util.RandomToken(16)
	user, err := r.users.AddUser(item.Username, randomPassword, item.Email, item.Permissions)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	return c.JSON(http.StatusOK, userListItem{
		Username:    user.Username,
		Permissions: user.Permissions,
	})
}

func (r *Routes) deleteUser(c *echo.Context) error {
	username := c.Param("username")
	deleted, err := r.users.DeleteUser(username)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if !deleted {
		return echo.NewHTTPError(http.StatusNotFound, "User not found")
	}
	return c.JSON(http.StatusOK, map[string]string{"detail": "User deleted successfully"})
}

func (r *Routes) setUserPassword(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}
	username := c.Param("username")

	// Self or admin only.
	if currentUser.Username != username && !hasPermission(currentUser, "users:admin") {
		return echo.NewHTTPError(http.StatusForbidden, "Not authorized to change this user's password")
	}

	var body struct {
		NewPassword string `json:"new_password"`
	}
	if err := c.Bind(&body); err != nil || body.NewPassword == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "New password not provided")
	}

	success, err := r.users.UpdateUserPassword(username, body.NewPassword)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if !success {
		return echo.NewHTTPError(http.StatusNotFound, "User not found")
	}

	// Send password change notification email.
	user, _ := r.users.GetUserByUsername(username)
	if user != nil && user.Email != nil && *user.Email != "" {
		mail.SendPasswordChangeEmail(r.sender, *user.Email, username)
	}

	return c.JSON(http.StatusOK, map[string]string{"detail": "Password updated successfully"})
}

func (r *Routes) setUserEmail(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}
	username := c.Param("username")

	if currentUser.Username != username && !hasPermission(currentUser, "users:admin") {
		return echo.NewHTTPError(http.StatusForbidden, "Not authorized to change this user's email")
	}

	var body struct {
		Email *string `json:"email"`
	}
	if err := c.Bind(&body); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	// Check if email is already taken by another user.
	if body.Email != nil && *body.Email != "" {
		existingUser, err := r.users.GetUserByEmail(*body.Email)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
		}
		if existingUser != nil && existingUser.Username != username {
			return echo.NewHTTPError(http.StatusBadRequest, "Email already in use by another user")
		}
	}

	success, err := r.users.UpdateUserEmail(username, body.Email)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if !success {
		return echo.NewHTTPError(http.StatusNotFound, "User not found")
	}

	// Send email change notification to old email address.
	oldUser, _ := r.users.GetUserByUsername(username)
	if oldUser != nil && oldUser.Email != nil && *oldUser.Email != "" {
		newEmail := "none"
		if body.Email != nil {
			newEmail = *body.Email
		}
		mail.SendEmailChangeEmail(r.sender, *oldUser.Email, username, newEmail)
	}

	return c.JSON(http.StatusOK, map[string]string{"detail": "Email updated successfully"})
}

func (r *Routes) setUsername(c *echo.Context) error {
	currentUser := auth.UserFromContext(c)
	if currentUser == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Could not validate credentials")
	}
	username := c.Param("username")

	if currentUser.Username != username && !hasPermission(currentUser, "users:admin") {
		return echo.NewHTTPError(http.StatusForbidden, "Not authorized to change this user's username")
	}

	var body struct {
		NewUsername string `json:"new_username"`
	}
	if err := c.Bind(&body); err != nil || body.NewUsername == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "New username not provided")
	}

	// Check if new username is already taken.
	existingUser, err := r.users.GetUserByUsername(body.NewUsername)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if existingUser != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Username already taken")
	}

	success, err := r.users.UpdateUserUsername(username, body.NewUsername)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if !success {
		return echo.NewHTTPError(http.StatusNotFound, "User not found")
	}

	// Send username change notification email.
	user, _ := r.users.GetUserByUsername(body.NewUsername)
	if user != nil && user.Email != nil && *user.Email != "" {
		mail.SendUsernameChangeEmail(r.sender, *user.Email, username, body.NewUsername)
	}

	return c.JSON(http.StatusOK, map[string]string{"detail": "Username updated successfully"})
}

func hasPermission(user *database.User, permission string) bool {
	for _, existing := range user.Permissions {
		if existing == permission {
			return true
		}
	}
	return false
}
