package main

import (
	"flag"
	"log"

	"github.com/joho/godotenv"
	"github.com/warui/event-ticketing-api/internal/config"
	"github.com/warui/event-ticketing-api/internal/database"
)

func main() {
	// Command line flags
	var (
		up   = flag.Bool("up", false, "Run migrations up")
		down = flag.Bool("down", false, "Run migrations down (rollback)")
		help = flag.Bool("help", false, "Show help")
	)
	flag.Parse()

	if *help {
		showHelp()
		return
	}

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

	if *up {
		log.Println("Running database migrations...")
		if err := database.RunMigrations(db); err != nil {
			log.Fatalf("Failed to run migrations: %v", err)
		}
		log.Println("✅ Migrations completed successfully")
	} else if *down {
		log.Println("Rolling back migrations...")
		// You can implement rollback logic here if needed
		log.Println("⚠️  Rollback functionality not implemented yet")
		log.Println("   Manual rollback required using SQL scripts")
	} else {
		log.Println("No action specified. Use -up to run migrations or -down to rollback")
		showHelp()
	}
}

func showHelp() {
	log.Println("Database Migration Tool")
	log.Println("Usage:")
	log.Println("  go run ./cmd/migrate -up     # Run migrations")
	log.Println("  go run ./cmd/migrate -down   # Rollback migrations (not implemented)")
	log.Println("  go run ./cmd/migrate -help   # Show this help")
	log.Println("")
	log.Println("Examples:")
	log.Println("  # Run all pending migrations")
	log.Println("  go run ./cmd/migrate -up")
	log.Println("")
	log.Println("  # Run migrations with custom environment")
	log.Println("  DB_HOST=localhost go run ./cmd/migrate -up")
}
