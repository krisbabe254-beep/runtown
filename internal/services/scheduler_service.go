package services

import (
	"log"
	"time"

	"github.com/warui/event-ticketing-api/internal/config"
	"gorm.io/gorm"
)

type SchedulerService struct {
	cfg           *config.Config
	db            *gorm.DB
	payoutService *PayoutService
	stopChan      chan bool
}

func NewSchedulerService(cfg *config.Config, db *gorm.DB, payoutService *PayoutService) *SchedulerService {
	return &SchedulerService{
		cfg:           cfg,
		db:            db,
		payoutService: payoutService,
		stopChan:      make(chan bool),
	}
}

// Start begins the automated withdrawal processing
func (s *SchedulerService) Start() {
	log.Println("Starting automated withdrawal scheduler...")
	
	// Process withdrawals every 5 minutes
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	// Process immediately on start
	s.processWithdrawals()

	for {
		select {
		case <-ticker.C:
			s.processWithdrawals()
		case <-s.stopChan:
			log.Println("Stopping automated withdrawal scheduler...")
			return
		}
	}
}

// Stop stops the scheduler
func (s *SchedulerService) Stop() {
	s.stopChan <- true
}

// processWithdrawals processes approved withdrawals automatically
func (s *SchedulerService) processWithdrawals() {
	log.Println("Processing approved withdrawals...")
	s.payoutService.AutoProcessApprovedWithdrawals()
}
