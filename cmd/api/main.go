package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"github.com/warui/event-ticketing-api/internal/config"
	"github.com/warui/event-ticketing-api/internal/database"
	"github.com/warui/event-ticketing-api/internal/middleware"
	"github.com/warui/event-ticketing-api/internal/routes"
	"github.com/warui/event-ticketing-api/internal/services"
	"gorm.io/gorm"
)

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system environment variables")
	}

	// Load configuration
	cfg := config.LoadConfig()

	// Initialize database
	db, err := database.InitDB(cfg)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}

	// Check for pending migrations and ask user
	if err := checkAndPromptMigrations(db); err != nil {
		log.Fatalf("Migration error: %v", err)
	}

	// Set Gin mode
	gin.SetMode(cfg.GinMode)

	// Initialize router
	router := gin.New()

	// Global middleware
	router.Use(gin.Logger())
	router.Use(gin.Recovery())
	router.Use(middleware.CORS())
	router.Use(middleware.ErrorHandler())

	// Health check endpoint
	router.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"status":  "ok",
			"message": "Event Ticketing API is running",
		})
	})

	// Initialize routes
	routes.SetupRoutes(router, db, cfg)

	// Initialize automated payout system if enabled
	if cfg.AutoProcessWithdrawals && cfg.PaystackTransferEnabled {
		log.Println("Starting automated withdrawal processing...")
		
		// Initialize services for scheduler
		payoutService := services.NewPayoutService(cfg, db)
		schedulerService := services.NewSchedulerService(cfg, db, payoutService)
		
		// Start scheduler in background
		go schedulerService.Start()
		
		log.Println("Automated withdrawal processing started")
	} else {
		log.Println("Automated withdrawal processing is disabled")
	}

	// Start server
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Starting server on port %s...", port)
	if err := router.Run(":" + port); err != nil {
		log.Fatalf("Failed to start server: %v", err)
	}
}

// checkAndPromptMigrations checks for pending migrations and prompts user
func checkAndPromptMigrations(db *gorm.DB) error {
	// Skip prompting if running in non-interactive mode or if explicitly disabled
	if os.Getenv("SKIP_MIGRATION_PROMPT") == "true" || os.Getenv("CI") == "true" {
		return nil
	}

	// Skip prompting if migrations are explicitly enabled via environment
	if os.Getenv("RUN_MIGRATIONS") == "true" {
		log.Println("🔄 Running database migrations (RUN_MIGRATIONS=true)...")
		if err := database.RunMigrations(db); err != nil {
			return fmt.Errorf("failed to run migrations: %w", err)
		}
		log.Println("✅ Migrations completed successfully")
		return nil
	}

	// Check if there are pending migrations
	hasPending, pendingMigrations, err := database.CheckPendingMigrations(db)
	if err != nil {
		log.Printf("⚠️  Warning: Could not check migration status: %v", err)
		return nil // Don't fail server startup for migration check errors
	}

	if !hasPending {
		log.Println("✅ Database is up to date")
		return nil
	}

	// Display pending migrations
	fmt.Println("\n" + strings.Repeat("=", 60))
	fmt.Println("🔄 PENDING DATABASE MIGRATIONS DETECTED")
	fmt.Println(strings.Repeat("=", 60))
	fmt.Printf("Found %d pending migration(s):\n\n", len(pendingMigrations))
	
	for i, migration := range pendingMigrations {
		fmt.Printf("  %d. %s\n", i+1, migration)
	}
	
	fmt.Println("\n" + strings.Repeat("-", 60))
	fmt.Println("⚠️  IMPORTANT: Running migrations will modify your database schema.")
	fmt.Println("   Make sure you have a backup before proceeding.")
	fmt.Println(strings.Repeat("-", 60))

	// Prompt user for action
	fmt.Print("\nWould you like to run these migrations now? [y/N]: ")
	
	reader := bufio.NewReader(os.Stdin)
	response, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("failed to read user input: %w", err)
	}

	response = strings.TrimSpace(strings.ToLower(response))
	
	if response == "y" || response == "yes" {
		fmt.Println("\n🔄 Running database migrations...")
		if err := database.RunMigrations(db); err != nil {
			return fmt.Errorf("failed to run migrations: %w", err)
		}
		fmt.Println("✅ Migrations completed successfully!")
		fmt.Println(strings.Repeat("=", 60))
	} else {
		fmt.Println("\n⏭️  Skipping migrations. Server will start without running migrations.")
		fmt.Println("   You can run them later using: go run ./cmd/migrate -up")
		fmt.Println(strings.Repeat("=", 60))
	}

	return nil
}
