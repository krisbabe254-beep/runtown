package services

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/warui/event-ticketing-api/internal/config"
	"github.com/warui/event-ticketing-api/internal/models"
	"gorm.io/gorm"
)

type PayoutService struct {
	cfg *config.Config
	db  *gorm.DB
}

type PayoutMethod string

const (
	PayoutMethodBank       PayoutMethod = "bank"
	PayoutMethodMobileMoney PayoutMethod = "mobile_money"
	PayoutMethodPaybill    PayoutMethod = "paybill"
)

// PaystackTransferRequest represents the request to Paystack Transfer API
type PaystackTransferRequest struct {
	Source    string `json:"source"`
	Amount    int    `json:"amount"` // Amount in kobo/cents
	Recipient string `json:"recipient"`
	Reason    string `json:"reason"`
	Reference string `json:"reference"`
}

// PaystackTransferResponse represents Paystack transfer response
type PaystackTransferResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		Reference     string    `json:"reference"`
		TransferCode  string    `json:"transfer_code"`
		Status        string    `json:"status"`
		Amount        int       `json:"amount"`
		CreatedAt     time.Time `json:"createdAt"`
		UpdatedAt     time.Time `json:"updatedAt"`
	} `json:"data"`
}

// PaystackRecipientRequest for creating transfer recipients
type PaystackRecipientRequest struct {
	Type          string            `json:"type"`
	Name          string            `json:"name"`
	AccountNumber string            `json:"account_number"`
	BankCode      string            `json:"bank_code"`
	Currency      string            `json:"currency"`
	Metadata      map[string]string `json:"metadata,omitempty"`
}

type PaystackRecipientResponse struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    struct {
		RecipientCode string `json:"recipient_code"`
		Type          string `json:"type"`
		Name          string `json:"name"`
		Description   string `json:"description"`
		Metadata      map[string]interface{} `json:"metadata"`
		Domain        string `json:"domain"`
		Details       struct {
			AccountNumber string `json:"account_number"`
			AccountName   string `json:"account_name"`
			BankCode      string `json:"bank_code"`
			BankName      string `json:"bank_name"`
		} `json:"details"`
		Currency  string    `json:"currency"`
		CreatedAt time.Time `json:"createdAt"`
		UpdatedAt time.Time `json:"updatedAt"`
	} `json:"data"`
}

func NewPayoutService(cfg *config.Config, db *gorm.DB) *PayoutService {
	return &PayoutService{
		cfg: cfg,
		db:  db,
	}
}

// ProcessAutomaticPayout processes approved withdrawals automatically
func (p *PayoutService) ProcessAutomaticPayout(withdrawal *models.WithdrawalRequest) error {
	// Determine payout method based on amount and account details
	method := p.determinePayoutMethod(withdrawal)
	
	switch method {
	case PayoutMethodMobileMoney:
		return p.processMobileMoneyPayout(withdrawal)
	case PayoutMethodBank:
		return p.processBankPayout(withdrawal)
	case PayoutMethodPaybill:
		return p.processPaybillPayout(withdrawal)
	default:
		return fmt.Errorf("unsupported payout method: %s", method)
	}
}

// determinePayoutMethod decides the best payout method based on amount and recipient details
func (p *PayoutService) determinePayoutMethod(withdrawal *models.WithdrawalRequest) PayoutMethod {
	// For large amounts (>100,000 KES), use bank transfer
	if withdrawal.NetAmount > 100000 {
		return PayoutMethodBank
	}
	
	// Check if account number looks like mobile money (starts with 254, 07, etc.)
	if p.isMobileMoneyAccount(withdrawal.AccountNumber) {
		return PayoutMethodMobileMoney
	}
	
	// Check if it's a paybill number (typically 5-7 digits)
	if p.isPaybillAccount(withdrawal.AccountNumber) {
		return PayoutMethodPaybill
	}
	
	// Default to bank transfer
	return PayoutMethodBank
}

// isMobileMoneyAccount checks if account number is mobile money format
func (p *PayoutService) isMobileMoneyAccount(accountNumber string) bool {
	// Kenya mobile numbers: 254xxxxxxxxx or 07xxxxxxxx or 01xxxxxxxx
	if len(accountNumber) == 12 && accountNumber[:3] == "254" {
		return true
	}
	if len(accountNumber) == 10 && (accountNumber[:2] == "07" || accountNumber[:2] == "01") {
		return true
	}
	return false
}

// isPaybillAccount checks if account number is paybill format
func (p *PayoutService) isPaybillAccount(accountNumber string) bool {
	// Paybill numbers are typically 5-7 digits
	return len(accountNumber) >= 5 && len(accountNumber) <= 7
}

// processMobileMoneyPayout handles mobile money transfers via Paystack
func (p *PayoutService) processMobileMoneyPayout(withdrawal *models.WithdrawalRequest) error {
	// First create a mobile money recipient
	recipient, err := p.createMobileMoneyRecipient(withdrawal)
	if err != nil {
		return fmt.Errorf("failed to create mobile money recipient: %v", err)
	}
	
	// Then initiate the transfer
	return p.initiatePaystackTransfer(withdrawal, recipient.Data.RecipientCode, "mobile_money")
}

// processBankPayout handles bank transfers via Paystack
func (p *PayoutService) processBankPayout(withdrawal *models.WithdrawalRequest) error {
	// First create a bank recipient
	recipient, err := p.createBankRecipient(withdrawal)
	if err != nil {
		return fmt.Errorf("failed to create bank recipient: %v", err)
	}
	
	// Then initiate the transfer
	return p.initiatePaystackTransfer(withdrawal, recipient.Data.RecipientCode, "bank")
}

// processPaybillPayout handles paybill transfers (could use different provider)
func (p *PayoutService) processPaybillPayout(withdrawal *models.WithdrawalRequest) error {
	// For paybill, you might want to use a different provider like Safaricom API
	// or handle it as a special case through Paystack
	return p.processMobileMoneyPayout(withdrawal) // Fallback to mobile money for now
}

// createMobileMoneyRecipient creates a mobile money recipient in Paystack
func (p *PayoutService) createMobileMoneyRecipient(withdrawal *models.WithdrawalRequest) (*PaystackRecipientResponse, error) {
	reqBody := PaystackRecipientRequest{
		Type:          "mobile_money",
		Name:          withdrawal.AccountName,
		AccountNumber: withdrawal.AccountNumber,
		BankCode:      "mpesa", // or "airtel" depending on provider
		Currency:      "KES",
		Metadata: map[string]string{
			"withdrawal_id": withdrawal.ID.String(),
			"organizer_id":  withdrawal.OrganizerID.String(),
		},
	}
	
	return p.createPaystackRecipient(reqBody)
}

// createBankRecipient creates a bank recipient in Paystack
func (p *PayoutService) createBankRecipient(withdrawal *models.WithdrawalRequest) (*PaystackRecipientResponse, error) {
	// You'll need to map bank names to Paystack bank codes
	bankCode := p.getBankCode(withdrawal.BankName)
	
	reqBody := PaystackRecipientRequest{
		Type:          "nuban",
		Name:          withdrawal.AccountName,
		AccountNumber: withdrawal.AccountNumber,
		BankCode:      bankCode,
		Currency:      "KES", // or "NGN" depending on your setup
		Metadata: map[string]string{
			"withdrawal_id": withdrawal.ID.String(),
			"organizer_id":  withdrawal.OrganizerID.String(),
		},
	}
	
	return p.createPaystackRecipient(reqBody)
}

// createPaystackRecipient makes API call to create recipient
func (p *PayoutService) createPaystackRecipient(reqBody PaystackRecipientRequest) (*PaystackRecipientResponse, error) {
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}
	
	req, err := http.NewRequest("POST", "https://api.paystack.co/transferrecipient", bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, err
	}
	
	req.Header.Set("Authorization", "Bearer "+p.cfg.PaystackSecretKey)
	req.Header.Set("Content-Type", "application/json")
	
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	
	var response PaystackRecipientResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, err
	}
	
	if !response.Status {
		return nil, fmt.Errorf("paystack error: %s", response.Message)
	}
	
	return &response, nil
}

// AutoProcessApprovedWithdrawals automatically processes approved withdrawals
func (p *PayoutService) AutoProcessApprovedWithdrawals() {
	var approvedWithdrawals []models.WithdrawalRequest
	
	// Find all approved withdrawals that haven't been processed yet
	if err := p.db.Where("status = ? AND processed_at IS NULL", models.WithdrawalStatusApproved).Find(&approvedWithdrawals).Error; err != nil {
		return
	}

	for _, withdrawal := range approvedWithdrawals {
		// Process each withdrawal automatically
		if err := p.ProcessAutomaticPayout(&withdrawal); err != nil {
			// Log error but continue with other withdrawals
			// logger.Error("Failed to process automatic payout", "withdrawal_id", withdrawal.ID, "error", err)
			continue
		}
	}
}

// initiatePaystackTransfer initiates the actual transfer
func (p *PayoutService) initiatePaystackTransfer(withdrawal *models.WithdrawalRequest, recipientCode, transferType string) error {
	// Convert amount to kobo/cents (multiply by 100)
	amountInKobo := int(withdrawal.NetAmount * 100)
	
	reqBody := PaystackTransferRequest{
		Source:    "balance", // Transfer from Paystack balance
		Amount:    amountInKobo,
		Recipient: recipientCode,
		Reason:    fmt.Sprintf("Withdrawal for organizer %s", withdrawal.OrganizerID.String()),
		Reference: fmt.Sprintf("WD-%s", withdrawal.ID.String()),
	}
	
	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}
	
	req, err := http.NewRequest("POST", "https://api.paystack.co/transfer", bytes.NewBuffer(jsonData))
	if err != nil {
		return err
	}
	
	req.Header.Set("Authorization", "Bearer "+p.cfg.PaystackSecretKey)
	req.Header.Set("Content-Type", "application/json")
	
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	
	var response PaystackTransferResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return err
	}
	
	if !response.Status {
		return fmt.Errorf("paystack transfer failed: %s", response.Message)
	}
	
	// Update withdrawal with transfer reference
	withdrawal.TransactionRef = response.Data.Reference
	withdrawal.Status = models.WithdrawalStatusProcessed
	now := time.Now()
	withdrawal.ProcessedAt = &now
	
	return p.db.Save(withdrawal).Error
}

// getBankCode maps bank names to Paystack bank codes
func (p *PayoutService) getBankCode(bankName string) string {
	bankCodes := map[string]string{
		"Equity Bank":           "068",
		"KCB Bank":             "001",
		"Cooperative Bank":      "011",
		"NCBA Bank":            "007",
		"Absa Bank":            "003",
		"Standard Chartered":    "002",
		"Diamond Trust Bank":    "063",
		"I&M Bank":             "057",
		"Family Bank":          "070",
		"Gulf African Bank":     "072",
		// Add more banks as needed
	}
	
	if code, exists := bankCodes[bankName]; exists {
		return code
	}
	
	// Default to a common bank code or return error
	return "001" // KCB as default
}

// VerifyTransferStatus checks the status of a transfer via webhook or polling
func (p *PayoutService) VerifyTransferStatus(transferReference string) error {
	// This would be called by webhook handler or periodic job
	req, err := http.NewRequest("GET", fmt.Sprintf("https://api.paystack.co/transfer/verify/%s", transferReference), nil)
	if err != nil {
		return err
	}
	
	req.Header.Set("Authorization", "Bearer "+p.cfg.PaystackSecretKey)
	
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	
	var response PaystackTransferResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return err
	}
	
	// Update withdrawal status based on transfer status
	var withdrawal models.WithdrawalRequest
	if err := p.db.Where("transaction_ref = ?", transferReference).First(&withdrawal).Error; err != nil {
		return err
	}
	
	switch response.Data.Status {
	case "success":
		withdrawal.Status = models.WithdrawalStatusProcessed
	case "failed":
		withdrawal.Status = models.WithdrawalStatusRejected
		withdrawal.ReviewComment = "Transfer failed: " + response.Message
	}
	
	return p.db.Save(&withdrawal).Error
}
