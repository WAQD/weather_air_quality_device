// Package public contains the HTTP routes for /api/public (auth, signup, widget).
package public

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"waqd/waqd-website-go/auth"
	"waqd/waqd-website-go/database"
	"waqd/waqd-website-go/i18n"
	"waqd/waqd-website-go/mail"
	"waqd/waqd-website-go/service"
	"waqd/waqd-website-go/weather"
)

// Routes holds dependencies and registers handlers.
type Routes struct {
	users         *database.UserStore
	weatherStore  *database.WeatherStore
	sender        mail.Sender
	authenticator *auth.Authenticator
	translator    *i18n.Translation
}

// NewRoutes creates a Routes instance.
func NewRoutes(users *database.UserStore, weatherStore *database.WeatherStore, sender mail.Sender, authenticator *auth.Authenticator) *Routes {
	return &Routes{users: users, weatherStore: weatherStore, sender: sender, authenticator: authenticator}
}

// SetTranslator attaches the translation instance used for localized
// widget responses.
func (r *Routes) SetTranslator(translator *i18n.Translation) {
	r.translator = translator
}

// Register mounts all public routes onto the given Echo group.
func (r *Routes) Register(g *echo.Group) {
	g.POST("/signup", r.signup)
	g.POST("/verify-email", r.verifyEmail)
	g.POST("/resend-verification", r.resendVerification)
	g.POST("/token", r.loginForAccessToken)
	g.GET("/keepalive", r.keepalive)
	g.POST("/logout", r.logout)
	g.POST("/request-reset", r.requestPasswordReset)
	g.POST("/reset-password", r.resetPassword)
}

// RegisterWidget mounts widget routes onto the given Echo group.
func (r *Routes) RegisterWidget(g *echo.Group) {
	g.GET("/locations", r.getWidgetLocations)
	g.GET("/weather", r.getWidgetWeather)
}

// --- request/response types ---

type signupForm struct {
	Username             string `form:"username"`
	Email                string `form:"email"`
	Password             string `form:"password"`
	PasswordConfirmation string `form:"password_confirmation"`
	AcceptTerms          bool   `form:"accept_terms"`
}

type loginForm struct {
	Username   string `form:"username"`
	Password   string `form:"password"`
	GrantType  string `form:"grant_type"`
	RememberMe bool   `form:"remember_me"`
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
}

type widgetForecastDay struct {
	Day                    string `json:"day"`
	Icon                   string `json:"icon"`
	TempMin                int    `json:"temp_min"`
	TempMax                int    `json:"temp_max"`
	ApparentTemperatureMin int    `json:"apparent_temperature_min"`
	ApparentTemperatureMax int    `json:"apparent_temperature_max"`
}

type widgetWeatherResponse struct {
	Temp                   int                 `json:"temp"`
	ApparentTemperature    int                 `json:"apparent_temperature"`
	TempMin                int                 `json:"temp_min"`
	TempMax                int                 `json:"temp_max"`
	ApparentTemperatureMin int                 `json:"apparent_temperature_min"`
	ApparentTemperatureMax int                 `json:"apparent_temperature_max"`
	Main                   string              `json:"main"`
	Icon                   string              `json:"icon"`
	LocationName           string              `json:"locationName"`
	Update                 int64               `json:"updateTime"`
	WidgetStyle            string              `json:"widget_style"`
	Forecast3Days          []widgetForecastDay `json:"forecast_3_days"`
}

// newWidgetWeatherResponse builds the response with an empty (non-nil)
// forecast list: the Android widget parses forecast_3_days as a JSON array,
// and a nil slice would serialize to null and crash it.
// WidgetStyle must be "forecast": the Android widget only renders the
// forecast section when widget_style == "forecast".
func newWidgetWeatherResponse() widgetWeatherResponse {
	return widgetWeatherResponse{
		WidgetStyle:   "forecast",
		Forecast3Days: []widgetForecastDay{},
	}
}

// buildWidgetWeatherResponse converts the shared weather payload into the
// JSON contract consumed by Android's WidgetRefreshWorker and
// WeatherWidgetProvider.
func buildWidgetWeatherResponse(locationName, localizedMain string, current *weather.Weather, forecast []weather.DailyWeather, updatedAt int64) widgetWeatherResponse {
	response := newWidgetWeatherResponse()
	response.LocationName = locationName
	response.Update = updatedAt
	if current != nil {
		response.Temp = int(current.Temp)
		response.ApparentTemperature = int(current.ApparentTemperature)
		response.Main = localizedMain
		response.Icon = current.Icon
	}
	if len(forecast) > 0 {
		response.TempMin = int(forecast[0].TempMin)
		response.TempMax = int(forecast[0].TempMax)
		response.ApparentTemperatureMin = int(forecast[0].ApparentTemperatureMin)
		response.ApparentTemperatureMax = int(forecast[0].ApparentTemperatureMax)
	}

	weekdayKeys := []string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}
	for i := 1; i < 4 && i < len(forecast); i++ {
		day := forecast[i]
		weekdayIndex := int(day.DateTime.Weekday()) - 1
		if weekdayIndex < 0 {
			weekdayIndex = 6
		}
		response.Forecast3Days = append(response.Forecast3Days, widgetForecastDay{
			Day:                    weekdayKeys[weekdayIndex],
			Icon:                   day.Icon,
			TempMin:                int(day.TempMin),
			TempMax:                int(day.TempMax),
			ApparentTemperatureMin: int(day.ApparentTemperatureMin),
			ApparentTemperatureMax: int(day.ApparentTemperatureMax),
		})
	}
	return response
}

type widgetLocation struct {
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type widgetLocationsResponse struct {
	Locations []widgetLocation `json:"locations"`
}

// newWidgetLocationsResponse builds the response with an empty (non-nil)
// location list: the Android widget parses locations as a JSON array, and a
// nil slice would serialize to null and crash it.
func newWidgetLocationsResponse() widgetLocationsResponse {
	return widgetLocationsResponse{
		Locations: []widgetLocation{},
	}
}

// --- handlers ---

func (r *Routes) signup(c *echo.Context) error {
	var form signupForm
	if err := c.Bind(&form); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid form data")
	}
	if !form.AcceptTerms {
		return echo.NewHTTPError(http.StatusBadRequest, "Terms and privacy policy must be accepted.")
	}
	if form.Password != form.PasswordConfirmation {
		return echo.NewHTTPError(http.StatusBadRequest, "Passwords do not match.")
	}

	_, rawToken, err := r.users.RegisterUser(form.Username, form.Password, form.Email)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}

	verificationURL := publicBaseURL(c) + "/public/verify-email?token=" + rawToken
	if !mail.SendVerificationEmail(r.sender, form.Email, verificationURL) {
		return echo.NewHTTPError(http.StatusServiceUnavailable,
			"The account was created, but verification email delivery is currently unavailable. Please try again later.")
	}

	return c.JSON(http.StatusCreated, map[string]string{
		"detail": "Account created. Please check your email to verify your account.",
	})
}

func (r *Routes) verifyEmail(c *echo.Context) error {
	token := c.FormValue("token")
	if token == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid or expired verification link.")
	}
	verified, err := r.users.ConsumeEmailVerificationToken(token)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if !verified {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid or expired verification link.")
	}
	return c.JSON(http.StatusOK, map[string]string{"detail": "Email verified successfully."})
}

func (r *Routes) resendVerification(c *echo.Context) error {
	email := strings.ToLower(strings.TrimSpace(c.FormValue("email")))
	user, err := r.users.GetUserByEmail(email)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if user != nil && user.EmailVerificationRequired && user.EmailVerifiedAt == nil {
		rawToken, err := r.users.CreateEmailVerificationToken(user.ID, email)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
		}
		verificationURL := publicBaseURL(c) + "/public/verify-email?token=" + rawToken
		mail.SendVerificationEmail(r.sender, email, verificationURL)
	}
	// Always return the same response to prevent email enumeration.
	return c.JSON(http.StatusOK, map[string]string{
		"detail": "If that email requires verification, a verification link has been sent.",
	})
}

func (r *Routes) loginForAccessToken(c *echo.Context) error {
	var form loginForm
	if err := c.Bind(&form); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid form data")
	}

	user, err := r.authenticator.AuthenticateUser(form.Username, form.Password)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if user == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Incorrect username or password")
	}

	accessToken, err := r.authenticator.CreateAccessToken(user.Username, form.RememberMe)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	setAccessTokenCookie(c, accessToken, form.RememberMe)

	return c.JSON(http.StatusOK, tokenResponse{AccessToken: accessToken, TokenType: "bearer"})
}

func (r *Routes) keepalive(c *echo.Context) error {
	tokenString := extractBearerTokenFromRequest(c)
	if tokenString == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "Invalid token")
	}

	tokenData := r.authenticator.DecodeAccessToken(tokenString)
	if tokenData == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Invalid token")
	}

	// Refresh if close to expiry: 30 min threshold for short tokens,
	// 7 days for long tokens.
	timeUntilExpiry := time.Until(tokenData.Expires)
	var refreshThreshold time.Duration
	if tokenData.RememberMe {
		refreshThreshold = 7 * 24 * time.Hour
	} else {
		refreshThreshold = 30 * time.Minute
	}

	if timeUntilExpiry < refreshThreshold {
		user, err := r.authenticator.GetCurrentUser(tokenString)
		if err != nil || user == nil {
			return echo.NewHTTPError(http.StatusUnauthorized, "Invalid token")
		}
		accessToken, err := r.authenticator.CreateAccessToken(user.Username, tokenData.RememberMe)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
		}
		setAccessTokenCookie(c, accessToken, tokenData.RememberMe)
		return c.JSON(http.StatusOK, tokenResponse{AccessToken: accessToken, TokenType: "bearer"})
	}

	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

func (r *Routes) logout(c *echo.Context) error {
	clearAccessTokenCookie(c)
	return c.JSON(http.StatusOK, map[string]string{"detail": "Logged out successfully"})
}

func (r *Routes) requestPasswordReset(c *echo.Context) error {
	email := strings.ToLower(strings.TrimSpace(c.FormValue("email")))
	user, err := r.users.GetUserByEmail(email)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if user != nil {
		rawToken, err := r.users.CreatePasswordResetToken(user.ID)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
		}
		resetURL := publicBaseURL(c) + "/public/reset-password?token=" + rawToken
		mail.SendResetEmail(r.sender, email, resetURL)
	}
	// Always return the same response to prevent email enumeration.
	return c.JSON(http.StatusOK, map[string]string{
		"detail": "If that email is registered, a reset link has been sent.",
	})
}

func (r *Routes) resetPassword(c *echo.Context) error {
	token := c.FormValue("token")
	newPassword := c.FormValue("new_password")
	if len(newPassword) < 8 {
		return echo.NewHTTPError(http.StatusBadRequest, "Password must be at least 8 characters.")
	}
	success, err := r.users.ConsumePasswordResetToken(token, newPassword)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	if !success {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid or expired reset token.")
	}
	return c.JSON(http.StatusOK, map[string]string{"detail": "Password updated successfully."})
}

func (r *Routes) getWidgetLocations(c *echo.Context) error {
	// Extract widget key from Authorization header or cookie.
	widgetKey := extractWidgetKey(c)
	if widgetKey == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "Widget token required")
	}

	user, err := r.users.GetUserByWidgetKey(widgetKey)
	if err != nil || user == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Invalid widget token")
	}

	locations, err := r.weatherStore.GetSavedLocations(user.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	response := newWidgetLocationsResponse()
	for _, loc := range locations {
		response.Locations = append(response.Locations, widgetLocation{
			Name:      loc.Name,
			Latitude:  loc.Latitude,
			Longitude: loc.Longitude,
		})
	}

	return c.JSON(http.StatusOK, response)
}

func (r *Routes) getWidgetWeather(c *echo.Context) error {
	// Extract widget key from Authorization header or cookie.
	widgetKey := extractWidgetKey(c)
	if widgetKey == "" {
		return echo.NewHTTPError(http.StatusUnauthorized, "Widget token required")
	}

	user, err := r.users.GetUserByWidgetKey(widgetKey)
	if err != nil || user == nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Invalid widget token")
	}

	// Get saved location or use query params.
	latitude := parseFloatDefault(c.QueryParam("latitude"), 0)
	longitude := parseFloatDefault(c.QueryParam("longitude"), 0)
	name := c.QueryParam("name")

	var location weather.Location
	if latitude != 0 && longitude != 0 {
		location = weather.Location{
			Name:      name,
			Latitude:  latitude,
			Longitude: longitude,
		}
	} else {
		savedLoc, err := r.weatherStore.GetSavedLocation(user.ID)
		if err != nil || savedLoc == nil {
			return echo.NewHTTPError(http.StatusBadRequest, "No saved location for user")
		}
		location = *savedLoc
	}

	// Fetch weather data.
	weatherService := service.NewWeatherService(r.weatherStore)
	payload, _, err := weatherService.GetWeatherForLocation(location, false)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	// Build response.
	current := payload.CurrentWeather
	forecast := payload.Forecast
	main := ""
	if current != nil {
		if r.translator != nil {
			main = r.translator.WeatherCondition(current.Wid, current.Main, c.QueryParam("lang"))
		} else {
			main = current.Main
		}
	}
	response := buildWidgetWeatherResponse(location.Name, main, current, forecast, time.Now().UnixMilli())

	return c.JSON(http.StatusOK, response)
}

// extractWidgetKey reads the widget key from Authorization header or cookie.
func extractWidgetKey(c *echo.Context) string {
	// Check header first.
	headerValue := c.Request().Header.Get("Authorization")
	if headerValue != "" {
		scheme, token, found := strings.Cut(headerValue, " ")
		if found && strings.EqualFold(scheme, "WidgetToken") {
			return token
		}
	}

	// Check cookie.
	cookieValue, err := c.Cookie("Authorization")
	if err == nil && cookieValue != nil && cookieValue.Value != "" {
		scheme, token, found := strings.Cut(cookieValue.Value, " ")
		if found && strings.EqualFold(scheme, "WidgetToken") {
			return token
		}
	}

	return ""
}

// parseFloatDefault parses a float or returns the default value.
func parseFloatDefault(value string, defaultValue float64) float64 {
	if value == "" {
		return defaultValue
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return defaultValue
	}
	return parsed
}

// publicBaseURL derives the base URL from the request, honoring
// WAQD_PUBLIC_URL and X-Forwarded-Proto (behind reverse proxy).
func publicBaseURL(c *echo.Context) string {
	if configured := os.Getenv("WAQD_PUBLIC_URL"); configured != "" {
		return strings.TrimRight(configured, "/")
	}
	scheme := "http"
	if proto := c.Request().Header.Get("X-Forwarded-Proto"); strings.Contains(proto, "https") {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s", scheme, c.Request().Host)
}

// setAccessTokenCookie sets the Authorization cookie with the given token.
// Mirrors the Python set_access_token_cookie: httponly, samesite=lax,
// secure when behind HTTPS (or when WAQD_PUBLIC_URL is https).
func setAccessTokenCookie(c *echo.Context, accessToken string, rememberMe bool) {
	maxAge := 2 * 60 * 60 // 2 hours default
	if rememberMe {
		maxAge = 30 * 24 * 60 * 60 // 30 days
	}

	secure := strings.HasPrefix(publicBaseURL(c), "https")

	cookie := &http.Cookie{
		Name:     "Authorization",
		Value:    "Bearer " + accessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
		Expires:  time.Now().UTC().Add(time.Duration(maxAge) * time.Second),
	}
	c.Response().Header().Add("Set-Cookie", cookie.String())
}

// clearAccessTokenCookie removes the Authorization cookie.
func clearAccessTokenCookie(c *echo.Context) {
	secure := strings.HasPrefix(publicBaseURL(c), "https")
	cookie := &http.Cookie{
		Name:     "Authorization",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	}
	c.Response().Header().Add("Set-Cookie", cookie.String())
}

// extractBearerTokenFromRequest reads the Bearer token from header or cookie.
func extractBearerTokenFromRequest(c *echo.Context) string {
	headerValue := c.Request().Header.Get("Authorization")
	if headerValue != "" {
		scheme, token, found := strings.Cut(headerValue, " ")
		if found && strings.EqualFold(scheme, "Bearer") {
			return token
		}
	}
	cookieValue, err := c.Cookie("Authorization")
	if err == nil && cookieValue != nil && cookieValue.Value != "" {
		scheme, token, found := strings.Cut(cookieValue.Value, " ")
		if found && strings.EqualFold(scheme, "Bearer") {
			return token
		}
	}
	return ""
}
