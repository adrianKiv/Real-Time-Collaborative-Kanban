package routes

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"kanban/internal/config"
	"kanban/internal/docs"
	"kanban/internal/handler"
	"kanban/internal/middleware"
	"kanban/internal/repository"
	"kanban/internal/service"
	"kanban/internal/ws"
)

// New wires dependencies and returns the fully configured router.
func New(db *gorm.DB, cfg *config.Config) *gin.Engine {
	router := gin.New()
	// Trust nothing unless TRUSTED_PROXIES says otherwise: ClientIP (and the
	// rate limiter keyed on it) must not be spoofable via X-Forwarded-For.
	if err := router.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		_ = router.SetTrustedProxies(nil)
	}
	router.Use(middleware.RequestID(), middleware.RequestLogger(), gin.Recovery(), middleware.CORS(cfg.AllowedOrigins))

	// /health is a readiness probe: the process is useless without its database.
	router.GET("/health", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
		defer cancel()

		sqlDB, err := db.DB()
		if err != nil || sqlDB.PingContext(ctx) != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "database unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"status": "ok"}})
	})

	// Repositories
	userRepo := repository.NewUserRepository(db)
	refreshRepo := repository.NewRefreshTokenRepository(db)
	boardRepo := repository.NewBoardRepository(db)
	columnRepo := repository.NewColumnRepository(db)
	taskRepo := repository.NewTaskRepository(db)
	activityRepo := repository.NewActivityRepository(db)

	// Realtime hub (also the service Broadcaster)
	hub := ws.NewHub()

	// Services
	authService := service.NewAuthService(userRepo, refreshRepo, cfg.JWT)
	activityService := service.NewActivityService(activityRepo, boardRepo, hub)
	boardService := service.NewBoardService(boardRepo, userRepo, hub).WithRecorder(activityService)
	columnService := service.NewColumnService(columnRepo, boardRepo, hub)
	taskService := service.NewTaskService(taskRepo, columnRepo, boardRepo, hub).WithRecorder(activityService)

	// Handlers
	authHandler := handler.NewAuthHandler(authService)
	boardHandler := handler.NewBoardHandler(boardService)
	columnHandler := handler.NewColumnHandler(columnService)
	taskHandler := handler.NewTaskHandler(taskService)
	activityHandler := handler.NewActivityHandler(activityService)
	wsHandler := ws.NewHandler(hub, boardRepo, cfg.JWT.Secret, cfg.AllowedOrigins)

	api := router.Group("/api")

	auth := api.Group("/auth")
	{
		// Credential endpoints are the cheapest attack surface to abuse, so they
		// are throttled per client IP (5 attempts per minute).
		auth.POST("/register", middleware.RateLimit(5, time.Minute), authHandler.Register)
		auth.POST("/login", middleware.RateLimit(5, time.Minute), authHandler.Login)
		// Rotation is cheap but still throttled: a stolen refresh token must
		// not become an unthrottled oracle.
		auth.POST("/refresh", middleware.RateLimit(30, time.Minute), authHandler.Refresh)
		auth.POST("/logout", middleware.RateLimit(30, time.Minute), authHandler.Logout)
		auth.GET("/me", middleware.RequireAuth(cfg.JWT.Secret), authHandler.Me)
	}

	protected := api.Group("", middleware.RequireAuth(cfg.JWT.Secret))
	{
		boards := protected.Group("/boards")
		{
			boards.GET("", boardHandler.List)
			boards.POST("", boardHandler.Create)
			boards.GET("/:id", boardHandler.Get)
			boards.GET("/:id/activities", activityHandler.List)
			boards.PUT("/:id", boardHandler.Update)
			boards.DELETE("/:id", boardHandler.Delete)
			boards.POST("/:id/members", boardHandler.AddMember)
			boards.PUT("/:id/members/:userId", boardHandler.UpdateMemberRole)
			boards.DELETE("/:id/members/:userId", boardHandler.RemoveMember)
			boards.POST("/:id/columns", columnHandler.Create)
		}

		columns := protected.Group("/columns")
		{
			columns.PUT("/:id", columnHandler.Update)
			columns.DELETE("/:id", columnHandler.Delete)
			columns.PATCH("/:id/move", columnHandler.Move)
			columns.POST("/:id/tasks", taskHandler.Create)
		}

		tasks := protected.Group("/tasks")
		{
			tasks.PUT("/:id", taskHandler.Update)
			tasks.DELETE("/:id", taskHandler.Delete)
			tasks.PATCH("/:id/move", taskHandler.Move)
		}
	}

	// Websocket room: token + board membership checked before the upgrade.
	router.GET("/ws/boards/:id", wsHandler.ServeWS)

	// API documentation (embedded OpenAPI spec + Swagger UI).
	router.GET("/docs", docs.UI)
	router.GET("/docs/openapi.yaml", docs.Spec)

	return router
}
