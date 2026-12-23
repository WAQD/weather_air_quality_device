// Package auth provides password hashing, JWT token handling, and Echo
// middleware for authenticating requests.
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"waqd/waqd-website-go/database"
)

const (
	algorithm               = "HS256"
	tokenExpireShortMinutes = 120 // 2 hours, refreshed by frontend keepalive
	tokenExpireLongDays     = 30  // "remember me" mode
	AdminPermission         = "users:admin"

	bcryptCost = 12
)

// Authenticator holds the dependencies for password hashing and JWT handling.
type Authenticator struct {
	users  *database.UserStore
	config *database.ConfigStore

	// jwtSecret is loaded once at startup from the config store.
	jwtSecret []byte
}

// NewAuthenticator creates an Authenticator and loads (or creates) the JWT
// secret from the database.
func NewAuthenticator(users *database.UserStore, config *database.ConfigStore) (*Authenticator, error) {
	secret, err := getOrCreateJWTSecret(config)
	if err != nil {
		return nil, err
	}
	authenticator := &Authenticator{
		users:     users,
		config:    config,
		jwtSecret: []byte(secret),
	}
	// Wire password hashing into the user store.
	users.HashPassword = authenticator.HashPassword
	return authenticator, nil
}

// HashPassword hashes a plaintext password with bcrypt.
func (auth *Authenticator) HashPassword(plaintext string) string {
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(plaintext), bcryptCost)
	if err != nil {
		// bcrypt only fails on invalid cost or input too long; neither
		// should happen in practice.
		panic(fmt.Sprintf("auth: bcrypt hash failed: %v", err))
	}
	return string(hashedBytes)
}

// VerifyPassword checks a plaintext password against a bcrypt hash.
func (auth *Authenticator) VerifyPassword(plaintext string, hashedPassword string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(plaintext)) == nil
}

// TokenData holds the decoded claims from a JWT.
type TokenData struct {
	Username   string
	Expires    time.Time
	RememberMe bool
}

// CreateAccessToken creates a signed JWT for the given username.
func (auth *Authenticator) CreateAccessToken(username string, rememberMe bool) (string, error) {
	var expiresAt time.Time
	if rememberMe {
		expiresAt = time.Now().UTC().Add(time.Duration(tokenExpireLongDays) * 24 * time.Hour)
	} else {
		expiresAt = time.Now().UTC().Add(time.Duration(tokenExpireShortMinutes) * time.Minute)
	}

	claims := jwt.MapClaims{
		"sub":      username,
		"exp":      jwt.NewNumericDate(expiresAt),
		"remember": rememberMe,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(auth.jwtSecret)
}

// DecodeAccessToken validates and decodes a JWT. Returns nil if the token
// is invalid, expired, or malformed.
func (auth *Authenticator) DecodeAccessToken(tokenString string) *TokenData {
	token, err := jwt.Parse(tokenString, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return auth.jwtSecret, nil
	})
	if err != nil || !token.Valid {
		return nil
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil
	}
	username, ok := claims["sub"].(string)
	if !ok || username == "" {
		return nil
	}

	expiresFloat, ok := claims["exp"].(float64)
	if !ok {
		return nil
	}
	rememberMe, _ := claims["remember"].(bool)

	return &TokenData{
		Username:   username,
		Expires:    time.Unix(int64(expiresFloat), 0).UTC(),
		RememberMe: rememberMe,
	}
}

// AuthenticateUser verifies username/password and checks that the account
// is enabled and email-verified (if required). Returns the user or nil.
func (auth *Authenticator) AuthenticateUser(username string, password string) (*database.User, error) {
	user, err := auth.users.GetUserByUsername(username)
	if err != nil || user == nil {
		return nil, err
	}
	if user.Disabled || !auth.VerifyPassword(password, user.HashedPassword) {
		return nil, nil
	}
	if user.EmailVerificationRequired && user.EmailVerifiedAt == nil {
		return nil, nil
	}
	return user, nil
}

// GetCurrentUser resolves a JWT token to a user. Returns nil if the token
// is invalid, expired, or the user no longer exists.
func (auth *Authenticator) GetCurrentUser(tokenString string) (*database.User, error) {
	if tokenString == "" {
		return nil, nil
	}
	tokenData := auth.DecodeAccessToken(tokenString)
	if tokenData == nil {
		return nil, nil
	}
	if tokenData.Expires.Before(time.Now().UTC()) {
		return nil, nil
	}
	return auth.users.GetUserByUsername(tokenData.Username)
}

// GetOrCreateJWTSecret returns the JWT secret from the config store,
// creating a random one if it doesn't exist.
func getOrCreateJWTSecret(config *database.ConfigStore) (string, error) {
	secret, err := config.GetConfigValue("jwt_secret")
	if err != nil {
		return "", err
	}
	if secret != nil && *secret != "" {
		return *secret, nil
	}

	secretBytes := make([]byte, 32)
	_, err = rand.Read(secretBytes)
	if err != nil {
		return "", err
	}
	newSecret := hex.EncodeToString(secretBytes)
	if err := config.SetConfigValue("jwt_secret", newSecret); err != nil {
		return "", err
	}
	return newSecret, nil
}

// ErrInvalidCredentials is returned when authentication fails.
var ErrInvalidCredentials = errors.New("could not validate credentials")
