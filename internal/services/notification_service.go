package services

import (
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/warui/event-ticketing-api/internal/models"
	"github.com/warui/event-ticketing-api/internal/websocket"
	"gorm.io/gorm"
)

type NotificationService struct {
	db           *gorm.DB
	hub          *websocket.Hub
	emailService *EmailService
}

func NewNotificationService(db *gorm.DB, hub *websocket.Hub, emailService *EmailService) *NotificationService {
	return &NotificationService{
		db:           db,
		hub:          hub,
		emailService: emailService,
	}
}

// NotifyEventApproved sends notification when an event is approved
func (ns *NotificationService) NotifyEventApproved(event *models.Event) error {
	// Create WebSocket notification
	notification := &websocket.Notification{
		ID:       uuid.New(),
		Type:     websocket.NotificationEventApproved,
		Title:    "Event Approved! 🎉",
		Message:  fmt.Sprintf("Your event '%s' has been approved and is now live!", event.Title),
		Data: map[string]interface{}{
			"event_id":    event.ID,
			"event_title": event.Title,
			"status":      event.Status,
		},
		UserID:   event.OrganizerID,
		Read:     false,
		CreateAt: time.Now().Format(time.RFC3339),
	}

	// Send WebSocket notification
	ns.hub.SendToUser(event.OrganizerID, notification)

	// Send email notification
	var organizer models.User
	if err := ns.db.Where("id = ?", event.OrganizerID).First(&organizer).Error; err != nil {
		return fmt.Errorf("failed to find organizer: %w", err)
	}

	return ns.emailService.SendEventApprovedEmail(&organizer, event)
}

// NotifyEventDeclined sends notification when an event is declined
func (ns *NotificationService) NotifyEventDeclined(event *models.Event, reason string) error {
	// Create WebSocket notification
	notification := &websocket.Notification{
		ID:       uuid.New(),
		Type:     websocket.NotificationEventDeclined,
		Title:    "Event Needs Revision",
		Message:  fmt.Sprintf("Your event '%s' requires some changes before approval.", event.Title),
		Data: map[string]interface{}{
			"event_id":    event.ID,
			"event_title": event.Title,
			"status":      event.Status,
			"reason":      reason,
		},
		UserID:   event.OrganizerID,
		Read:     false,
		CreateAt: time.Now().Format(time.RFC3339),
	}

	// Send WebSocket notification
	ns.hub.SendToUser(event.OrganizerID, notification)

	// Send email notification
	var organizer models.User
	if err := ns.db.Where("id = ?", event.OrganizerID).First(&organizer).Error; err != nil {
		return fmt.Errorf("failed to find organizer: %w", err)
	}

	return ns.emailService.SendEventDeclinedEmail(&organizer, event, reason)
}

// NotifyEventSubmitted sends notification to moderators when an event is submitted
func (ns *NotificationService) NotifyEventSubmitted(event *models.Event) error {
	// Get all moderators
	var moderators []models.User
	if err := ns.db.Where("role = ?", models.RoleModerator).Find(&moderators).Error; err != nil {
		return fmt.Errorf("failed to find moderators: %w", err)
	}

	// Send notifications to all moderators
	for _, moderator := range moderators {
		notification := &websocket.Notification{
			ID:       uuid.New(),
			Type:     websocket.NotificationEventSubmitted,
			Title:    "New Event for Review",
			Message:  fmt.Sprintf("Event '%s' has been submitted for review.", event.Title),
			Data: map[string]interface{}{
				"event_id":    event.ID,
				"event_title": event.Title,
				"organizer":   event.Organizer.FirstName + " " + event.Organizer.LastName,
			},
			UserID:   moderator.ID,
			Read:     false,
			CreateAt: time.Now().Format(time.RFC3339),
		}

		// Send WebSocket notification
		ns.hub.SendToUser(moderator.ID, notification)

		// Send simple email notification (simplified for now)
		// TODO: Add SendEventSubmittedEmail method to EmailService
		fmt.Printf("Event submitted notification sent to moderator %s\n", moderator.Email)
	}

	return nil
}

// NotifyWithdrawalProcessed sends notification when a withdrawal is processed
func (ns *NotificationService) NotifyWithdrawalProcessed(withdrawal *models.WithdrawalRequest, approved bool) error {
	var title, message string
	var notificationType websocket.NotificationType

	if approved {
		title = "Withdrawal Approved! 💰"
		message = fmt.Sprintf("Your withdrawal request of %.2f has been approved and processed.", withdrawal.Amount)
		notificationType = websocket.NotificationWithdrawalProcessed
	} else {
		title = "Withdrawal Declined"
		message = fmt.Sprintf("Your withdrawal request of %.2f has been declined.", withdrawal.Amount)
		notificationType = websocket.NotificationWithdrawalProcessed
	}

	notification := &websocket.Notification{
		ID:       uuid.New(),
		Type:     notificationType,
		Title:    title,
		Message:  message,
		Data: map[string]interface{}{
			"withdrawal_id": withdrawal.ID,
			"amount":        withdrawal.Amount,
			"status":        withdrawal.Status,
			"approved":      approved,
		},
		UserID:   withdrawal.OrganizerID,
		Read:     false,
		CreateAt: time.Now().Format(time.RFC3339),
	}

	// Send WebSocket notification
	ns.hub.SendToUser(withdrawal.OrganizerID, notification)

	// Send email notification
	var organizer models.User
	if err := ns.db.Where("id = ?", withdrawal.OrganizerID).First(&organizer).Error; err != nil {
		return fmt.Errorf("failed to find organizer: %w", err)
	}

	// Send simple email notification (simplified for now)
	// TODO: Add SendWithdrawalProcessedEmail method to EmailService
	fmt.Printf("Withdrawal processed notification sent to organizer %s\n", organizer.Email)
	return nil
}

// NotifyTeamInvitation sends WebSocket notification for team invitation
func (ns *NotificationService) NotifyTeamInvitation(teamMember *models.TeamMember) error {
	if teamMember.UserID == nil {
		return nil // No user to notify
	}

	notification := &websocket.Notification{
		ID:       uuid.New(),
		Type:     websocket.NotificationTeamInvite,
		Title:    "Team Invitation",
		Message:  fmt.Sprintf("You've been invited to join a team as a %s", teamMember.Role),
		Data: map[string]interface{}{
			"team_member_id":   teamMember.ID,
			"role":             teamMember.Role,
			"invitation_token": teamMember.InvitationToken,
		},
		UserID:   *teamMember.UserID,
		Read:     false,
		CreateAt: time.Now().Format(time.RFC3339),
	}

	ns.hub.SendToUser(*teamMember.UserID, notification)
	return nil
}
