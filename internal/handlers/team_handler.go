package handlers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/warui/event-ticketing-api/internal/config"
	"github.com/warui/event-ticketing-api/internal/middleware"
	"github.com/warui/event-ticketing-api/internal/models"
	"github.com/warui/event-ticketing-api/internal/services"
	"gorm.io/gorm"
)

type TeamHandler struct {
	db                  *gorm.DB
	cfg                 *config.Config
	emailService        *services.EmailService
	notificationService *services.NotificationService
}

func NewTeamHandler(db *gorm.DB, cfg *config.Config, emailService *services.EmailService, notificationService *services.NotificationService) *TeamHandler {
	return &TeamHandler{
		db:                  db,
		cfg:                 cfg,
		emailService:        emailService,
		notificationService: notificationService,
	}
}

type InviteTeamMemberRequest struct {
	Email     string           `json:"email" binding:"required,email"`
	FirstName string           `json:"first_name" binding:"required"`
	LastName  string           `json:"last_name" binding:"required"`
	Role      models.TeamRole  `json:"role" binding:"required"`
	EventIDs  []uuid.UUID      `json:"event_ids,omitempty"` // Specific events they can access
}

type UpdateTeamMemberRequest struct {
	Role        models.TeamRole         `json:"role"`
	Status      models.TeamMemberStatus `json:"status"`
	EventAccess []EventAccessRequest    `json:"event_access,omitempty"`
}

type EventAccessRequest struct {
	EventID      uuid.UUID `json:"event_id" binding:"required"`
	CanScan      bool      `json:"can_scan"`
	CanViewStats bool      `json:"can_view_stats"`
	CanManage    bool      `json:"can_manage"`
}

// GetTeamMembers retrieves all team members for an organizer
func (h *TeamHandler) GetTeamMembers(c *gin.Context) {
	organizerID, err := middleware.GetUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var teamMembers []models.TeamMember
	if err := h.db.Where("organizer_id = ?", organizerID).
		Preload("User").
		Preload("InvitedByUser").
		Order("created_at DESC").
		Find(&teamMembers).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch team members"})
		return
	}

	c.JSON(http.StatusOK, teamMembers)
}

// InviteTeamMember sends an invitation to join the team
func (h *TeamHandler) InviteTeamMember(c *gin.Context) {
	organizerID, err := middleware.GetUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var req InviteTeamMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Check if user is already a team member
	var existingMember models.TeamMember
	if err := h.db.Where("organizer_id = ? AND email = ? AND status != ?", 
		organizerID, req.Email, models.TeamMemberStatusRemoved).First(&existingMember).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "User is already a team member"})
		return
	}

	// Check if email belongs to an existing user
	var existingUser models.User
	var userID *uuid.UUID
	if err := h.db.Where("email = ?", req.Email).First(&existingUser).Error; err == nil {
		userID = &existingUser.ID
	}

	// Create team member invitation
	teamMember := models.TeamMember{
		OrganizerID: organizerID,
		UserID:      userID,
		Email:       req.Email,
		FirstName:   req.FirstName,
		LastName:    req.LastName,
		Role:        req.Role,
		Status:      models.TeamMemberStatusPending,
		InvitedBy:   organizerID,
	}

	if err := h.db.Create(&teamMember).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create team member invitation"})
		return
	}

	// Create event access permissions if specified
	if len(req.EventIDs) > 0 {
		for _, eventID := range req.EventIDs {
			eventAccess := models.TeamEventAccess{
				TeamMemberID: teamMember.ID,
				EventID:      eventID,
				CanScan:      req.Role == models.TeamRoleScanner || req.Role == models.TeamRoleManager,
				CanViewStats: req.Role == models.TeamRoleAnalyst || req.Role == models.TeamRoleManager,
				CanManage:    req.Role == models.TeamRoleManager,
			}
			h.db.Create(&eventAccess)
		}
	}

	// Send invitation email
	go h.sendTeamInvitationEmail(&teamMember)

	// Send notification if user exists
	if userID != nil {
		go h.notificationService.NotifyTeamInvitation(&teamMember)
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Team member invitation sent",
		"team_member": teamMember,
	})
}

// AcceptTeamInvitation accepts a team invitation
func (h *TeamHandler) AcceptTeamInvitation(c *gin.Context) {
	token := c.Param("token")
	if token == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid invitation token"})
		return
	}

	userID, err := middleware.GetUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	// Find the invitation
	var teamMember models.TeamMember
	if err := h.db.Where("invitation_token = ? AND status = ?", 
		token, models.TeamMemberStatusPending).First(&teamMember).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Invalid or expired invitation"})
		return
	}

	// Verify the user email matches
	var user models.User
	if err := h.db.Where("id = ?", userID).First(&user).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to verify user"})
		return
	}

	if user.Email != teamMember.Email {
		c.JSON(http.StatusForbidden, gin.H{"error": "Email mismatch"})
		return
	}

	// Accept the invitation
	now := time.Now()
	teamMember.UserID = &userID
	teamMember.Status = models.TeamMemberStatusActive
	teamMember.AcceptedAt = &now

	if err := h.db.Save(&teamMember).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to accept invitation"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Team invitation accepted successfully",
		"team_member": teamMember,
	})
}

// UpdateTeamMember updates a team member's role and permissions
func (h *TeamHandler) UpdateTeamMember(c *gin.Context) {
	organizerID, err := middleware.GetUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	memberID := c.Param("id")
	if memberID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Member ID required"})
		return
	}

	var req UpdateTeamMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Find the team member
	var teamMember models.TeamMember
	if err := h.db.Where("id = ? AND organizer_id = ?", memberID, organizerID).First(&teamMember).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Team member not found"})
		return
	}

	// Update team member
	if req.Role != "" {
		teamMember.Role = req.Role
	}
	if req.Status != "" {
		teamMember.Status = req.Status
	}

	if err := h.db.Save(&teamMember).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update team member"})
		return
	}

	// Update event access if provided
	if len(req.EventAccess) > 0 {
		// Delete existing access
		h.db.Where("team_member_id = ?", teamMember.ID).Delete(&models.TeamEventAccess{})
		
		// Create new access
		for _, access := range req.EventAccess {
			eventAccess := models.TeamEventAccess{
				TeamMemberID: teamMember.ID,
				EventID:      access.EventID,
				CanScan:      access.CanScan,
				CanViewStats: access.CanViewStats,
				CanManage:    access.CanManage,
			}
			h.db.Create(&eventAccess)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Team member updated successfully",
		"team_member": teamMember,
	})
}

// RemoveTeamMember removes a team member
func (h *TeamHandler) RemoveTeamMember(c *gin.Context) {
	organizerID, err := middleware.GetUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	memberID := c.Param("id")
	if memberID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Member ID required"})
		return
	}

	// Find and update the team member status
	var teamMember models.TeamMember
	if err := h.db.Where("id = ? AND organizer_id = ?", memberID, organizerID).First(&teamMember).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Team member not found"})
		return
	}

	teamMember.Status = models.TeamMemberStatusRemoved
	if err := h.db.Save(&teamMember).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to remove team member"})
		return
	}

	// Remove event access
	h.db.Where("team_member_id = ?", teamMember.ID).Delete(&models.TeamEventAccess{})

	c.JSON(http.StatusOK, gin.H{"message": "Team member removed successfully"})
}

// GetTeamMemberActivities retrieves activities for team members
func (h *TeamHandler) GetTeamMemberActivities(c *gin.Context) {
	organizerID, err := middleware.GetUserID(c)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Unauthorized"})
		return
	}

	var activities []models.TeamActivity
	query := h.db.Joins("JOIN team_members ON team_activities.team_member_id = team_members.id").
		Where("team_members.organizer_id = ?", organizerID).
		Preload("TeamMember").
		Preload("Event").
		Order("team_activities.created_at DESC").
		Limit(100)

	if err := query.Find(&activities).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch activities"})
		return
	}

	c.JSON(http.StatusOK, activities)
}

// sendTeamInvitationEmail sends invitation email to team member
func (h *TeamHandler) sendTeamInvitationEmail(teamMember *models.TeamMember) {
	// Get organizer details
	var organizer models.User
	if err := h.db.Where("id = ?", teamMember.OrganizerID).First(&organizer).Error; err != nil {
		return
	}

	// TODO: Implement team invitation email template
	// For now, just log
	println("Team invitation email sent to:", teamMember.Email)
}

