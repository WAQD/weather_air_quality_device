package main

import (
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	pathfs "path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"waqd/waqd-website-go/api/device"
	"waqd/waqd-website-go/api/public"
	"waqd/waqd-website-go/api/user"
	weatherapi "waqd/waqd-website-go/api/weather"
	"waqd/waqd-website-go/auth"
	"waqd/waqd-website-go/database"
	"waqd/waqd-website-go/i18n"
	"waqd/waqd-website-go/mail"
	"waqd/waqd-website-go/ratelimit"
	"waqd/waqd-website-go/service"
	"waqd/waqd-website-go/service/devicecon"
)

func main() {
	var port int
	var hostname string
	flag.IntVar(&port, "port", 8000, "default startup port")
	flag.Parse()
	flag.StringVar(&hostname, "hostname", "127.0.0.1", "hostname to serve on")
	fmt.Printf("Starting up server under %s:%d\n\n", hostname, port)

	server := echo.New()
	// Silence Echo's built-in startup banner; our own logging covers errors.
	server.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	server.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogMethod:   true,
		LogURIPath:  true,
		LogRemoteIP: true,
		LogStatus:   true,
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			if v.Error != nil {
				fmt.Printf("ERROR %s %s %s status=%d: %v\n", v.Method, v.URIPath, v.RemoteIP, v.Status, v.Error)
			}
			return nil
		},
	}))
	server.Use(middleware.Recover())
	server.Use(middleware.BodyLimit(10 * 1024 * 1024))

	// CORS: allow configured origins + localhost for development.
	allowedOrigins := buildAllowedOrigins()
	server.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		UnsafeAllowOriginFunc: func(c *echo.Context, origin string) (string, bool, error) {
			for _, allowed := range allowedOrigins {
				if origin == allowed {
					return origin, true, nil
				}
			}
			return "", false, nil
		},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Authorization", "Content-Type"},
		AllowCredentials: true,
	}))

	// Rate limiter (Redis-backed). Disabled when WAQD_RATE_LIMIT_STORAGE_URI
	// is not set (local development without Redis).
	redisAddr := os.Getenv("WAQD_RATE_LIMIT_STORAGE_URI")
	if redisAddr != "" {
		// Parse the URI: redis://host:port/db → host:port + db number.
		redisAddr = strings.TrimPrefix(redisAddr, "redis://")
		redisDB := 0
		if slashIdx := strings.LastIndex(redisAddr, "/"); slashIdx >= 0 {
			if db, err := strconv.Atoi(redisAddr[slashIdx+1:]); err == nil {
				redisDB = db
				redisAddr = redisAddr[:slashIdx]
			}
		}

		limiter, err := ratelimit.NewLimiter(ratelimit.Config{
			RedisAddr:     redisAddr,
			RedisDB:       redisDB,
			KeyPrefix:     "waqd:ratelimit:",
			DefaultLimit:  100,
			DefaultWindow: time.Minute,
		})
		if err != nil {
			fmt.Println("failed to initialize rate limiter:", err)
			os.Exit(1)
		}
		defer limiter.Close()
		server.Use(limiter.Middleware())
		fmt.Printf("Rate limiter: enabled (redis=%s)\n", redisAddr)
	} else {
		fmt.Println("Rate limiter: disabled (no WAQD_RATE_LIMIT_STORAGE_URI)")
	}

	// Database
	dbConfig := database.ConfigFromEnv()
	fmt.Printf("Database: driver=%s dsn=%s\n", dbConfig.Driver, database.MaskDSN(dbConfig.DSN))
	if dbConfig.Driver == "sqlite3" {
		absPath, err := filepath.Abs(strings.SplitN(dbConfig.DSN, "?", 2)[0])
		if err == nil {
			fmt.Printf("Database: sqlite file=%s\n", absPath)
		}
	}
	db, err := database.NewDB(dbConfig)
	if err != nil {
		fmt.Println("failed to connect database:", err)
		os.Exit(1)
	}
	fmt.Println("Database: connected")
	defer db.Close()
	if err := database.CreateSchema(db); err != nil {
		fmt.Println("failed to create schema:", err)
		os.Exit(1)
	}
	fmt.Println("Database: schema ready")

	// Stores
	userStore := database.NewUserStore(db)
	weatherStore := database.NewWeatherStore(db)
	configStore := database.NewConfigStore(db)
	deviceStore := database.NewDeviceStore(db, userStore)

	// Auth (wires password hashing into userStore)
	authenticator, err := auth.NewAuthenticator(userStore, configStore)
	if err != nil {
		fmt.Println("failed to initialize auth:", err)
		os.Exit(1)
	}

	// Mail sender
	emailSender := mail.NewSender(mail.ConfigFromEnv())

	// Services
	weatherService := service.NewWeatherService(weatherStore)

	// Device connection manager
	deviceManager := devicecon.NewManager(deviceStore, userStore)
	defer deviceManager.Shutdown()

	deviceRegStore := database.NewDeviceRegStore(db, userStore, deviceStore)

	mount_routes(server, db, weatherService, userStore, weatherStore, deviceStore, deviceRegStore, emailSender, authenticator, deviceManager)

	fmt.Printf("Application is ready: listening on %s:%d\n", hostname, port)

	error := server.Start("0.0.0.0:" + strconv.Itoa(port))
	if error != nil {
		fmt.Println(error.Error())
	}
}

func mount_routes(server *echo.Echo, db *sqlx.DB, weatherService *service.WeatherService, userStore *database.UserStore, weatherStore *database.WeatherStore, deviceStore *database.DeviceStore, deviceRegStore *database.DeviceRegStore, emailSender mail.Sender, authenticator *auth.Authenticator, deviceManager *devicecon.Manager) {

	// health endpoints
	server.GET("/health/live", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "alive"})
	})

	server.GET("/health/ready", func(c *echo.Context) error {
		// Sanity check: can we read users from the database?
		var userCount int
		err := db.Get(&userCount, "SELECT COUNT(*) FROM \"user\"")
		if err != nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{
				"status": fmt.Sprintf("not ready: %v", err),
			})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ready"})
	})

	// API routes
	apiGroup := server.Group("/api")

	// Frontend dist location: next to the executable by default (container
	// layout), overridable via WAQD_FRONTEND_DIR for development where the
	// binary runs from the source tree.
	frontend_dist_dir := os.Getenv("WAQD_FRONTEND_DIR")
	if frontend_dist_dir == "" {
		execPath, execErr := os.Executable()
		if execErr != nil {
			frontend_dist_dir = pathfs.Join(get_current_path(), "../frontend/dist")
		} else {
			frontend_dist_dir = pathfs.Join(pathfs.Dir(execPath), "frontend/dist")
		}
	}

	// Public routes (auth, signup, widget)
	publicRoutes := public.NewRoutes(userStore, weatherStore, emailSender, authenticator)
	// Locale files for translations live in the frontend dist static dir
	// (copied from waqd_assets/locales at build time).
	publicRoutes.SetTranslator(i18n.NewTranslation(pathfs.Join(frontend_dist_dir, "static", "locales")))
	publicGroup := apiGroup.Group("/public")
	publicRoutes.Register(publicGroup)
	widgetGroup := apiGroup.Group("/public/widget")
	publicRoutes.RegisterWidget(widgetGroup)

	// Protected user routes (require authentication)
	protectedGroup := apiGroup.Group("/user", authenticator.Middleware())

	userRoutes := user.NewRoutes(userStore, emailSender)
	userRoutes.Register(protectedGroup)

	// Device routes (also under /api/user)
	deviceRoutes := device.NewRoutes(deviceStore, deviceRegStore, deviceManager)
	deviceRoutes.Register(protectedGroup)

	// Public device routes (no auth — called by devices and unauthenticated users)
	devicePublicGroup := apiGroup.Group("/user")
	deviceRoutes.RegisterPublic(devicePublicGroup)

	// Weather routes (also under /api/user)
	weatherRoutes := weatherapi.NewRoutes(weatherService)
	weatherGroup := protectedGroup.Group("/weather")
	weatherRoutes.Register(weatherGroup)

	// Admin-only routes
	adminGroup := protectedGroup.Group("/admin", authenticator.RequirePermission(auth.AdminPermission))
	userRoutes.RegisterAdmin(adminGroup)

	// Device connection routes (WebSocket + REST)
	deviceConHandler := devicecon.NewHandler(deviceManager, deviceStore, userStore, authenticator)
	deviceConHandler.Register(server)

	server.Filesystem = os.DirFS(frontend_dist_dir)

	// copy of waqd static assets
	static_dir := os.DirFS(pathfs.Join(frontend_dist_dir, "static"))
	server.StaticFS("/static", static_dir)

	// js snippets
	static_dir = os.DirFS(pathfs.Join(frontend_dist_dir, "assets"))
	server.StaticFS("/assets", static_dir)

	// Serve sw.js with service-worker headers (must be before /* fallback)
	server.GET("/sw.js", func(c *echo.Context) error {
		c.Response().Header().Set("Service-Worker-Allowed", "/")
		c.Response().Header().Set("Cache-Control", "no-cache")
		return c.FileFS("sw.js", server.Filesystem)
	})

	// SPA fallback for everything else (index.html, manifest, sw.js, etc.)
	server.GET("/*", func(c *echo.Context) error {
		path := c.Param("*")

		if path == "" {
			path = "index.html"
		}
		err := c.FileFS(path, server.Filesystem)
		if err != nil {
			// file not found in FS, serve SPA
			return c.FileFS("index.html", server.Filesystem)
		}
		return err
	})

}

func get_current_path() string {
	_, filename, _, _ := runtime.Caller(0)
	return pathfs.Dir(filename)
}

// buildAllowedOrigins returns the list of allowed CORS origins.
// Includes WAQD_PUBLIC_URL (if set) plus localhost variants for development.
func buildAllowedOrigins() []string {
	origins := []string{
		"http://localhost:8080",
		"http://localhost:8000",
		"http://127.0.0.1:8080",
		"http://127.0.0.1:8000",
	}
	if publicURL := os.Getenv("WAQD_PUBLIC_URL"); publicURL != "" {
		origins = append(origins, strings.TrimRight(publicURL, "/"))
	}
	return origins
}
