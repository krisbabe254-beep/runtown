package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/warui/event-ticketing-api/internal/config"
	"github.com/warui/event-ticketing-api/internal/handlers"
	"github.com/warui/event-ticketing-api/internal/middleware"
	"github.com/warui/event-ticketing-api/internal/services"
	"github.com/warui/event-ticketing-api/internal/websocket"
	"github.com/ulule/limiter/v3"
	"gorm.io/gorm"
)

func SetupRoutes(router *gin.Engine, db *gorm.DB, cfg *config.Config) {
	// Initialize services
	storageService, _ := services.NewStorageService(cfg)
	emailService := services.NewEmailService(cfg)
	twoFAService := services.NewTwoFAService(cfg)
	paystackService := services.NewPaystackService(cfg)
	qrcodeService := services.NewQRCodeService()
	pdfService := services.NewPDFService()
	imageService := services.NewImageService()
	payoutService := services.NewPayoutService(cfg, db)

	// Initialize handlers
	// Initialize WebSocket hub and notification service
	hub := websocket.NewHub()
	go hub.Run() // Start the WebSocket hub
	
	notificationService := services.NewNotificationService(db, hub, emailService)
	
	authHandler := handlers.NewAuthHandler(db, cfg, emailService, twoFAService)
	adminHandler := handlers.NewAdminHandler(db, cfg, emailService, payoutService)
	moderatorHandler := handlers.NewModeratorHandler(db, cfg, emailService, notificationService)
	organizerHandler := handlers.NewOrganizerHandler(db, cfg, storageService, imageService)
	attendeeHandler := handlers.NewAttendeeHandler(db, cfg, paystackService, storageService, qrcodeService, pdfService, emailService)
	webhookHandler := handlers.NewWebhookHandler(cfg, db, payoutService, emailService)
	trendingHandler := handlers.NewTrendingHandler(db)
	teamHandler := handlers.NewTeamHandler(db, cfg, emailService, notificationService)

	// Rate limiter
	rate := limiter.Rate{
		Period: cfg.RateLimitWindow,
		Limit:  int64(cfg.RateLimitRequests),
	}

	// API v1 routes
	v1 := router.Group("/api/v1")
	v1.Use(middleware.RateLimiter(rate))

	// Public routes
	public := v1.Group("/")
	{
		// Auth routes
		auth := public.Group("/auth")
		{
			auth.POST("/register", authHandler.Register)
			auth.POST("/login", authHandler.Login)
			auth.GET("/verify-email", authHandler.VerifyEmail)
			auth.POST("/resend-verification", authHandler.ResendVerification)
			auth.POST("/forgot-password", authHandler.ForgotPassword)
			auth.POST("/reset-password", authHandler.ResetPassword)
		}

		// Public event routes
		events := public.Group("/events")
		{
			events.GET("", attendeeHandler.GetPublishedEvents)
			events.GET("/featured", adminHandler.GetFeaturedEvents)
			events.GET("/trending", trendingHandler.GetTrendingEvents)
			events.GET("/trending/health", trendingHandler.GetTrendingHealth)
			events.GET("/trending/category/:category", trendingHandler.GetTrendingByCategory)
			events.GET("/trending/location", trendingHandler.GetTrendingByLocation)
			events.GET("/:id", attendeeHandler.GetEventDetails)
			events.POST("/:id/view", trendingHandler.TrackEventView) // For analytics
		}

		// Public category routes
		public.GET("/categories", adminHandler.GetCategories)
		public.GET("/settings", adminHandler.GetPlatformSettings)

		// Payment verification and callback
		public.GET("/payments/verify", attendeeHandler.VerifyPayment)
		public.GET("/payments/callback", attendeeHandler.VerifyPayment) // Paystack redirect endpoint
		
		// Webhook endpoints
		public.POST("/webhooks/paystack", webhookHandler.HandlePaystackWebhook)
	}

	// Protected routes (require authentication)
	protected := v1.Group("/")
	protected.Use(middleware.AuthMiddleware(cfg))
	{
		// Profile routes
		protected.GET("/profile", authHandler.GetProfile)
		protected.PUT("/profile", authHandler.UpdateProfile)

		// WebSocket connection for real-time notifications
		protected.GET("/ws", hub.HandleWebSocket)

		// 2FA routes
		twofa := protected.Group("/2fa")
		{
			twofa.POST("/setup", authHandler.Setup2FA)
			twofa.POST("/enable", authHandler.Enable2FA)
			twofa.POST("/disable", authHandler.Disable2FA)
		}

		// 2FA verification (public route for login flow)
		public.POST("/auth/verify-2fa", authHandler.Verify2FA)

		// Admin routes
		admin := protected.Group("/admin")
		admin.Use(middleware.RequireAdmin())
		{
			// Platform settings
			admin.PUT("/settings", adminHandler.UpdatePlatformSettings)

			// Withdrawal management
			admin.GET("/withdrawals", adminHandler.GetWithdrawalRequests)
			admin.POST("/withdrawals/:id/review", adminHandler.ReviewWithdrawalRequest)
			admin.POST("/withdrawals/:id/process", adminHandler.ProcessWithdrawal)
			admin.POST("/withdrawals/:id/process-auto", adminHandler.ProcessWithdrawalAutomatically)

			// Trending cache management
			admin.POST("/trending/refresh", trendingHandler.RefreshTrendingCache)

			// User management
			admin.GET("/users", adminHandler.GetAllUsers)
			admin.PUT("/users/:id/role", adminHandler.ManageUserRole)
			admin.PUT("/users/:id/toggle-status", adminHandler.ToggleUserStatus)

			// Statistics
			admin.GET("/stats", adminHandler.GetPlatformStats)

			// Category management
			admin.POST("/categories", adminHandler.CreateCategory)
			admin.PUT("/categories/:id", adminHandler.UpdateCategory)
			admin.DELETE("/categories/:id", adminHandler.DeleteCategory)

			// Featured events management
			admin.PATCH("/events/:id/featured", adminHandler.ToggleEventFeatured)
		}

		// Moderator routes
		moderator := protected.Group("/moderator")
		moderator.Use(middleware.RequireModerator())
		{
			moderator.GET("/events/pending", moderatorHandler.GetPendingEvents)
			moderator.GET("/events/:id", moderatorHandler.GetEventForReview)
			moderator.POST("/events/:id/review", moderatorHandler.ReviewEvent)
			moderator.GET("/stats", moderatorHandler.GetModerationStats)
			moderator.GET("/reviews", moderatorHandler.GetMyReviews)
		}

		// Organizer routes
		organizer := protected.Group("/organizer")
		organizer.Use(middleware.RequireOrganizer())
		organizer.Use(middleware.Require2FAForOrganizers(db))
		{
			// Event management
			organizer.POST("/events", organizerHandler.CreateEvent)
			organizer.GET("/events", organizerHandler.GetMyEvents)
			organizer.GET("/events/:id", organizerHandler.GetMyEvent)
			organizer.PUT("/events/:id", organizerHandler.UpdateEvent)
			organizer.POST("/events/:id/image", organizerHandler.UploadEventImage)
			organizer.POST("/events/:id/submit", organizerHandler.SubmitEventForReview)
			organizer.GET("/events/:id/stats", organizerHandler.GetEventStats)

			// Ticket type management
			organizer.POST("/events/:id/ticket-types", organizerHandler.CreateTicketType)

			// Balance and withdrawals
			organizer.GET("/balance", organizerHandler.GetOrganizerBalance)
			organizer.POST("/withdrawals", organizerHandler.RequestWithdrawal)
			organizer.GET("/withdrawals", organizerHandler.GetMyWithdrawals)

			// Payment settings
			organizer.GET("/payment-settings", organizerHandler.GetPaymentSettings)
			organizer.PUT("/payment-settings", organizerHandler.UpdatePaymentSettings)
			organizer.PUT("/payment-settings/2fa", organizerHandler.Toggle2FARequirement)

			// Team management
			organizer.GET("/team", teamHandler.GetTeamMembers)
			organizer.POST("/team/invite", teamHandler.InviteTeamMember)
			organizer.PUT("/team/:id", teamHandler.UpdateTeamMember)
			organizer.DELETE("/team/:id", teamHandler.RemoveTeamMember)
			organizer.GET("/team/activities", teamHandler.GetTeamMemberActivities)
		}

		// Attendee routes (all authenticated users can purchase tickets)
		tickets := protected.Group("/tickets")
		{
			tickets.GET("/my-tickets", attendeeHandler.GetMyTickets)
			tickets.GET("/:id", attendeeHandler.GetTicketDetails)
			tickets.GET("/:id/download", attendeeHandler.DownloadTicketPDF)
		}

		// Transaction routes
		protected.GET("/transactions", attendeeHandler.GetTransactionHistory)
	}

	// Serve static files for local storage
	if cfg.StorageType == "local" {
		router.Static("/storage", cfg.LocalStoragePath)
	}
}
