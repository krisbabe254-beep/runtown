-- ============================================================================
-- Migration: Add Team Management System
-- Description: Creates comprehensive team management infrastructure
-- Version: 1.0.0
-- Date: 2025-10-19
-- Author: Event Ticketing System
-- ============================================================================

-- Enable UUID extension if not already enabled
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- ============================================================================
-- TABLE: team_members
-- Description: Core team member information and invitation system
-- ============================================================================
CREATE TABLE IF NOT EXISTS team_members (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Relationships
    organizer_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    
    -- Member Information
    email VARCHAR(255) NOT NULL,
    first_name VARCHAR(100) NOT NULL,
    last_name VARCHAR(100) NOT NULL,
    
    -- Role and Status
    role VARCHAR(20) NOT NULL CHECK (role IN ('manager', 'scanner', 'analyst', 'marketing', 'support')),
    status VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'active', 'inactive', 'removed')),
    permissions TEXT, -- JSON array of specific permissions
    
    -- Invitation System
    invitation_token VARCHAR(255) UNIQUE,
    invited_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    accepted_at TIMESTAMP WITH TIME ZONE,
    
    -- Audit Trail
    invited_by UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP WITH TIME ZONE,
    
    -- Constraints
    CONSTRAINT team_members_email_organizer_unique UNIQUE (email, organizer_id, deleted_at)
);

-- ============================================================================
-- TABLE: team_event_access
-- Description: Event-specific permissions for team members
-- ============================================================================
CREATE TABLE IF NOT EXISTS team_event_access (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Relationships
    team_member_id UUID NOT NULL REFERENCES team_members(id) ON DELETE CASCADE,
    event_id UUID NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    
    -- Permissions
    can_scan BOOLEAN DEFAULT FALSE,
    can_view_stats BOOLEAN DEFAULT FALSE,
    can_manage BOOLEAN DEFAULT FALSE,
    
    -- Audit Trail
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    
    -- Constraints
    CONSTRAINT team_event_access_unique UNIQUE(team_member_id, event_id)
);

-- ============================================================================
-- TABLE: team_activities
-- Description: Comprehensive audit trail for team member actions
-- ============================================================================
CREATE TABLE IF NOT EXISTS team_activities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Relationships
    team_member_id UUID NOT NULL REFERENCES team_members(id) ON DELETE CASCADE,
    event_id UUID REFERENCES events(id) ON DELETE SET NULL,
    
    -- Activity Information
    action VARCHAR(100) NOT NULL,
    description TEXT,
    metadata TEXT, -- JSON metadata for additional context
    
    -- Request Information
    ip_address INET,
    user_agent TEXT,
    
    -- Audit Trail
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

-- ============================================================================
-- PERFORMANCE INDEXES
-- Description: Optimized indexes for fast query performance
-- ============================================================================

-- Team Members Indexes
CREATE INDEX IF NOT EXISTS idx_team_members_organizer_id ON team_members(organizer_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_team_members_user_id ON team_members(user_id) WHERE user_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_team_members_email ON team_members(email);
CREATE INDEX IF NOT EXISTS idx_team_members_status ON team_members(status) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_team_members_invitation_token ON team_members(invitation_token) WHERE invitation_token IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_team_members_role ON team_members(role) WHERE deleted_at IS NULL;

-- Team Event Access Indexes
CREATE INDEX IF NOT EXISTS idx_team_event_access_team_member_id ON team_event_access(team_member_id);
CREATE INDEX IF NOT EXISTS idx_team_event_access_event_id ON team_event_access(event_id);
CREATE INDEX IF NOT EXISTS idx_team_event_access_permissions ON team_event_access(can_scan, can_view_stats, can_manage);

-- Team Activities Indexes
CREATE INDEX IF NOT EXISTS idx_team_activities_team_member_id ON team_activities(team_member_id);
CREATE INDEX IF NOT EXISTS idx_team_activities_event_id ON team_activities(event_id) WHERE event_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_team_activities_created_at ON team_activities(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_team_activities_action ON team_activities(action);
CREATE INDEX IF NOT EXISTS idx_team_activities_date_action ON team_activities(created_at DESC, action);

-- ============================================================================
-- TRIGGERS AND FUNCTIONS
-- Description: Automatic timestamp updates and data integrity
-- ============================================================================

-- Function to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_updated_at_column()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE 'plpgsql';

-- Apply triggers for automatic timestamp updates
DROP TRIGGER IF EXISTS update_team_members_updated_at ON team_members;
CREATE TRIGGER update_team_members_updated_at
    BEFORE UPDATE ON team_members
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

DROP TRIGGER IF EXISTS update_team_event_access_updated_at ON team_event_access;
CREATE TRIGGER update_team_event_access_updated_at
    BEFORE UPDATE ON team_event_access
    FOR EACH ROW
    EXECUTE FUNCTION update_updated_at_column();

-- ============================================================================
-- TABLE DOCUMENTATION
-- Description: Comprehensive documentation for all tables and columns
-- ============================================================================

-- Table Comments
COMMENT ON TABLE team_members IS 'Team members invited by organizers to help manage events and perform specific roles';
COMMENT ON TABLE team_event_access IS 'Event-specific permissions for team members, allowing granular access control';
COMMENT ON TABLE team_activities IS 'Comprehensive audit trail of all team member activities and actions';

-- Column Comments for team_members
COMMENT ON COLUMN team_members.role IS 'Team member role: manager (full access), scanner (ticket scanning), analyst (analytics), marketing (promotion), support (customer service)';
COMMENT ON COLUMN team_members.status IS 'Invitation/membership status: pending (invited), active (accepted), inactive (temporarily disabled), removed (permanently removed)';
COMMENT ON COLUMN team_members.permissions IS 'JSON array of specific permissions beyond role defaults for fine-grained access control';
COMMENT ON COLUMN team_members.invitation_token IS 'Unique secure token for accepting team invitations via email links';
COMMENT ON COLUMN team_members.invited_by IS 'User ID of the organizer or manager who sent the invitation';

-- Column Comments for team_event_access
COMMENT ON COLUMN team_event_access.can_scan IS 'Permission to scan tickets and check in attendees for this specific event';
COMMENT ON COLUMN team_event_access.can_view_stats IS 'Permission to view analytics and statistics for this specific event';
COMMENT ON COLUMN team_event_access.can_manage IS 'Permission to manage event details and settings for this specific event';

-- Column Comments for team_activities
COMMENT ON COLUMN team_activities.action IS 'Type of action performed (e.g., ticket_scanned, analytics_viewed, event_updated)';
COMMENT ON COLUMN team_activities.metadata IS 'JSON object containing additional context and details about the action';
COMMENT ON COLUMN team_activities.ip_address IS 'IP address from which the action was performed for security auditing';
COMMENT ON COLUMN team_activities.user_agent IS 'Browser/client user agent string for device identification';

-- ============================================================================
-- MIGRATION COMPLETION
-- ============================================================================

-- Log successful migration
DO $$
BEGIN
    RAISE NOTICE 'Team Management System migration completed successfully!';
    RAISE NOTICE 'Created tables: team_members, team_event_access, team_activities';
    RAISE NOTICE 'Created % indexes for optimal performance', (
        SELECT COUNT(*) FROM pg_indexes 
        WHERE schemaname = 'public' 
        AND tablename IN ('team_members', 'team_event_access', 'team_activities')
    );
END $$;

-- ============================================================================
-- ROLLBACK INSTRUCTIONS
-- ============================================================================
/*
To rollback this migration, execute the following SQL:

-- Remove tables (in reverse dependency order)
DROP TABLE IF EXISTS team_activities CASCADE;
DROP TABLE IF EXISTS team_event_access CASCADE;
DROP TABLE IF EXISTS team_members CASCADE;

-- Remove function (if no other tables use it)
DROP FUNCTION IF EXISTS update_updated_at_column() CASCADE;

-- Note: This will permanently delete all team management data!
-- Make sure to backup your data before rolling back.
*/
