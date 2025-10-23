package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TeamRole represents different roles within an organizer's team
type TeamRole string

const (
	TeamRoleManager    TeamRole = "manager"    // Can manage events and team members
	TeamRoleScanner    TeamRole = "scanner"    // Can scan tickets at events
	TeamRoleAnalyst    TeamRole = "analyst"    // Can view analytics and reports
	TeamRoleMarketing  TeamRole = "marketing"  // Can manage event promotion
	TeamRoleSupport    TeamRole = "support"    // Can handle customer support
)

// TeamMemberStatus represents the status of a team member
type TeamMemberStatus string

const (
	TeamMemberStatusPending  TeamMemberStatus = "pending"  // Invitation sent, not accepted
	TeamMemberStatusActive   TeamMemberStatus = "active"   // Active team member
	TeamMemberStatusInactive TeamMemberStatus = "inactive" // Temporarily disabled
	TeamMemberStatusRemoved  TeamMemberStatus = "removed"  // Removed from team
)

// TeamMember represents a member of an organizer's team
type TeamMember struct {
	ID           uuid.UUID        `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	OrganizerID  uuid.UUID        `gorm:"type:uuid;not null" json:"organizer_id"`
	UserID       *uuid.UUID       `gorm:"type:uuid" json:"user_id,omitempty"` // Null if invitation not accepted
	Email        string           `gorm:"not null" json:"email"`
	FirstName    string           `gorm:"not null" json:"first_name"`
	LastName     string           `gorm:"not null" json:"last_name"`
	Role         TeamRole         `gorm:"type:varchar(20);not null" json:"role"`
	Status       TeamMemberStatus `gorm:"type:varchar(20);not null;default:'pending'" json:"status"`
	Permissions  string           `gorm:"type:text" json:"permissions"` // JSON array of specific permissions
	
	// Invitation details
	InvitationToken string     `gorm:"uniqueIndex" json:"invitation_token,omitempty"`
	InvitedAt       time.Time  `json:"invited_at"`
	AcceptedAt      *time.Time `json:"accepted_at,omitempty"`
	
	// Audit fields
	InvitedBy uuid.UUID `gorm:"type:uuid;not null" json:"invited_by"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`

	// Relationships
	Organizer User  `gorm:"foreignKey:OrganizerID" json:"organizer,omitempty"`
	User      *User `gorm:"foreignKey:UserID" json:"user,omitempty"`
	InvitedByUser User `gorm:"foreignKey:InvitedBy" json:"invited_by_user,omitempty"`
}

func (tm *TeamMember) BeforeCreate(tx *gorm.DB) error {
	if tm.ID == uuid.Nil {
		tm.ID = uuid.New()
	}
	if tm.InvitationToken == "" {
		tm.InvitationToken = uuid.New().String()
	}
	if tm.InvitedAt.IsZero() {
		tm.InvitedAt = time.Now()
	}
	return nil
}

// TeamEventAccess represents which events a team member can access
type TeamEventAccess struct {
	ID           uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	TeamMemberID uuid.UUID `gorm:"type:uuid;not null" json:"team_member_id"`
	EventID      uuid.UUID `gorm:"type:uuid;not null" json:"event_id"`
	CanScan      bool      `gorm:"default:false" json:"can_scan"`
	CanViewStats bool      `gorm:"default:false" json:"can_view_stats"`
	CanManage    bool      `gorm:"default:false" json:"can_manage"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`

	// Relationships
	TeamMember TeamMember `gorm:"foreignKey:TeamMemberID" json:"team_member,omitempty"`
	Event      Event      `gorm:"foreignKey:EventID" json:"event,omitempty"`
}

func (tea *TeamEventAccess) BeforeCreate(tx *gorm.DB) error {
	if tea.ID == uuid.Nil {
		tea.ID = uuid.New()
	}
	return nil
}

// TeamActivity represents activities performed by team members
type TeamActivity struct {
	ID           uuid.UUID `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"id"`
	TeamMemberID uuid.UUID `gorm:"type:uuid;not null" json:"team_member_id"`
	EventID      *uuid.UUID `gorm:"type:uuid" json:"event_id,omitempty"`
	Action       string    `gorm:"not null" json:"action"` // e.g., "scanned_ticket", "viewed_analytics"
	Description  string    `gorm:"type:text" json:"description"`
	Metadata     string    `gorm:"type:text" json:"metadata"` // JSON metadata
	IPAddress    string    `json:"ip_address"`
	UserAgent    string    `json:"user_agent"`
	CreatedAt    time.Time `json:"created_at"`

	// Relationships
	TeamMember TeamMember `gorm:"foreignKey:TeamMemberID" json:"team_member,omitempty"`
	Event      *Event     `gorm:"foreignKey:EventID" json:"event,omitempty"`
}

func (ta *TeamActivity) BeforeCreate(tx *gorm.DB) error {
	if ta.ID == uuid.Nil {
		ta.ID = uuid.New()
	}
	return nil
}

// GetPermissions returns the permissions as a slice
func (tm *TeamMember) GetPermissions() []string {
	// This would parse the JSON permissions field
	// For now, return role-based permissions
	switch tm.Role {
	case TeamRoleManager:
		return []string{"manage_events", "manage_team", "view_analytics", "scan_tickets", "handle_support"}
	case TeamRoleScanner:
		return []string{"scan_tickets", "view_event_details"}
	case TeamRoleAnalyst:
		return []string{"view_analytics", "export_reports", "view_event_details"}
	case TeamRoleMarketing:
		return []string{"manage_promotion", "view_analytics", "view_event_details"}
	case TeamRoleSupport:
		return []string{"handle_support", "view_tickets", "view_event_details"}
	default:
		return []string{}
	}
}

// HasPermission checks if the team member has a specific permission
func (tm *TeamMember) HasPermission(permission string) bool {
	permissions := tm.GetPermissions()
	for _, p := range permissions {
		if p == permission {
			return true
		}
	}
	return false
}

// CanAccessEvent checks if team member can access a specific event
func (tm *TeamMember) CanAccessEvent(eventID uuid.UUID, action string) bool {
	// Managers can access all events
	if tm.Role == TeamRoleManager {
		return true
	}
	
	// Other roles need explicit event access (would be checked in database)
	// This is a simplified version
	return tm.HasPermission(action)
}
