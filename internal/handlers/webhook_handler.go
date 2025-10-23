package handlers

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/warui/event-ticketing-api/internal/config"
	"github.com/warui/event-ticketing-api/internal/models"
	"github.com/warui/event-ticketing-api/internal/services"
	"gorm.io/gorm"
)

type WebhookHandler struct {
	cfg           *config.Config
	db            *gorm.DB
	payoutService *services.PayoutService
	emailService  *services.EmailService
}

type PaystackWebhookEvent struct {
	Event string      `json:"event"`
	Data  interface{} `json:"data"`
}

type PaystackTransferEvent struct {
	Reference    string  `json:"reference"`
	Status       string  `json:"status"`
	TransferCode string  `json:"transfer_code"`
	Amount       int     `json:"amount"`
	Currency     string  `json:"currency"`
	Reason       string  `json:"reason"`
	Recipient    struct {
		Name          string `json:"name"`
		AccountNumber string `json:"account_number"`
		BankName      string `json:"bank_name"`
		BankCode      string `json:"bank_code"`
		Type          string `json:"type"`
	} `json:"recipient"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

func NewWebhookHandler(cfg *config.Config, db *gorm.DB, payoutService *services.PayoutService, emailService *services.EmailService) *WebhookHandler {
	return &WebhookHandler{
		cfg:           cfg,
		db:            db,
		payoutService: payoutService,
		emailService:  emailService,
	}
}

// HandlePaystackWebhook handles Paystack webhook events
func (h *WebhookHandler) HandlePaystackWebhook(c *gin.Context) {
	// Verify webhook signature
	signature := c.GetHeader("X-Paystack-Signature")
	if signature == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Missing signature"})
		return
	}

	body, err := io.ReadAll(c.Request.Body)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to read request body"})
		return
	}

	if !h.verifySignature(body, signature) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid signature"})
		return
	}

	var event PaystackWebhookEvent
	if err := json.Unmarshal(body, &event); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid JSON"})
		return
	}

	// Handle different event types
	switch event.Event {
	case "transfer.success":
		h.handleTransferSuccess(event.Data)
	case "transfer.failed":
		h.handleTransferFailed(event.Data)
	case "transfer.reversed":
		h.handleTransferReversed(event.Data)
	default:
		// Log unknown event type but don't fail
		// logger.Info("Unknown webhook event", "event", event.Event)
	}

	c.JSON(http.StatusOK, gin.H{"status": "success"})
}

// verifySignature verifies the Paystack webhook signature
func (h *WebhookHandler) verifySignature(body []byte, signature string) bool {
	mac := hmac.New(sha512.New, []byte(h.cfg.PaystackSecretKey))
	mac.Write(body)
	expectedSignature := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(signature), []byte(expectedSignature))
}

// handleTransferSuccess processes successful transfer events
func (h *WebhookHandler) handleTransferSuccess(data interface{}) {
	transferData, err := h.parseTransferEvent(data)
	if err != nil {
		return
	}

	// Find the withdrawal request by reference
	var withdrawal models.WithdrawalRequest
	if err := h.db.Preload("Organizer").Where("transaction_ref = ?", transferData.Reference).First(&withdrawal).Error; err != nil {
		return
	}

	// Update withdrawal status
	withdrawal.Status = models.WithdrawalStatusProcessed
	if err := h.db.Save(&withdrawal).Error; err != nil {
		return
	}

	// Update organizer balance
	var balance models.OrganizerBalance
	if err := h.db.Where("organizer_id = ?", withdrawal.OrganizerID).First(&balance).Error; err == nil {
		balance.WithdrawnAmount += withdrawal.NetAmount
		balance.PendingBalance -= withdrawal.Amount
		h.db.Save(&balance)
	}

	// Send success notification email
	go h.emailService.SendWithdrawalStatusEmail(&withdrawal, &withdrawal.Organizer)
}

// handleTransferFailed processes failed transfer events
func (h *WebhookHandler) handleTransferFailed(data interface{}) {
	transferData, err := h.parseTransferEvent(data)
	if err != nil {
		return
	}

	// Find the withdrawal request by reference
	var withdrawal models.WithdrawalRequest
	if err := h.db.Preload("Organizer").Where("transaction_ref = ?", transferData.Reference).First(&withdrawal).Error; err != nil {
		return
	}

	// Update withdrawal status to failed
	withdrawal.Status = models.WithdrawalStatusRejected
	withdrawal.ReviewComment = "Transfer failed: " + transferData.Status
	if err := h.db.Save(&withdrawal).Error; err != nil {
		return
	}

	// Return funds to organizer's available balance
	var balance models.OrganizerBalance
	if err := h.db.Where("organizer_id = ?", withdrawal.OrganizerID).First(&balance).Error; err == nil {
		balance.AvailableBalance += withdrawal.Amount
		balance.PendingBalance -= withdrawal.Amount
		h.db.Save(&balance)
	}

	// Send failure notification email
	go h.emailService.SendWithdrawalStatusEmail(&withdrawal, &withdrawal.Organizer)
}

// handleTransferReversed processes reversed transfer events
func (h *WebhookHandler) handleTransferReversed(data interface{}) {
	transferData, err := h.parseTransferEvent(data)
	if err != nil {
		return
	}

	// Find the withdrawal request by reference
	var withdrawal models.WithdrawalRequest
	if err := h.db.Preload("Organizer").Where("transaction_ref = ?", transferData.Reference).First(&withdrawal).Error; err != nil {
		return
	}

	// Update withdrawal status to rejected (reversed)
	withdrawal.Status = models.WithdrawalStatusRejected
	withdrawal.ReviewComment = "Transfer was reversed"
	if err := h.db.Save(&withdrawal).Error; err != nil {
		return
	}

	// Return funds to organizer's available balance
	var balance models.OrganizerBalance
	if err := h.db.Where("organizer_id = ?", withdrawal.OrganizerID).First(&balance).Error; err == nil {
		balance.AvailableBalance += withdrawal.Amount
		balance.WithdrawnAmount -= withdrawal.NetAmount // Subtract from withdrawn amount
		h.db.Save(&balance)
	}

	// Send reversal notification email
	go h.emailService.SendWithdrawalStatusEmail(&withdrawal, &withdrawal.Organizer)
}

// parseTransferEvent parses transfer event data
func (h *WebhookHandler) parseTransferEvent(data interface{}) (*PaystackTransferEvent, error) {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}

	var transferEvent PaystackTransferEvent
	if err := json.Unmarshal(jsonData, &transferEvent); err != nil {
		return nil, err
	}

	return &transferEvent, nil
}

