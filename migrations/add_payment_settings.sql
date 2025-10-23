-- Add payment settings table for organizers
CREATE TABLE IF NOT EXISTS organizer_payment_settings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organizer_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    
    -- Default payout method
    default_payout_method VARCHAR(20) NOT NULL DEFAULT 'bank' CHECK (default_payout_method IN ('bank', 'mobile_money', 'paybill')),
    
    -- Bank details
    bank_name VARCHAR(100),
    bank_account_number VARCHAR(50),
    bank_account_name VARCHAR(100),
    
    -- Mobile money details
    mobile_money_phone VARCHAR(20),
    mobile_money_provider VARCHAR(20) DEFAULT 'mpesa',
    
    -- Paybill details
    paybill_number VARCHAR(10),
    paybill_account_number VARCHAR(50),
    paybill_phone VARCHAR(20),
    
    -- Security and verification
    is_verified BOOLEAN DEFAULT FALSE,
    verified_at TIMESTAMP,
    requires_2fa_for_changes BOOLEAN DEFAULT TRUE,
    
    -- Metadata
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    
    -- Constraints
    UNIQUE(organizer_id)
);

-- Create indexes for performance
CREATE INDEX IF NOT EXISTS idx_payment_settings_organizer_id ON organizer_payment_settings(organizer_id);
CREATE INDEX IF NOT EXISTS idx_payment_settings_verified ON organizer_payment_settings(is_verified);

-- Add comments for documentation
COMMENT ON TABLE organizer_payment_settings IS 'Stores organizer payment method preferences and details';
COMMENT ON COLUMN organizer_payment_settings.default_payout_method IS 'Default payout method: bank, mobile_money, paybill';
COMMENT ON COLUMN organizer_payment_settings.requires_2fa_for_changes IS 'Whether 2FA is required to modify payment settings';
COMMENT ON COLUMN organizer_payment_settings.is_verified IS 'Whether the payment settings have been verified';

-- Add trigger to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_payment_settings_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = CURRENT_TIMESTAMP;
    RETURN NEW;
END;
$$ language 'plpgsql';

CREATE TRIGGER update_payment_settings_updated_at
    BEFORE UPDATE ON organizer_payment_settings
    FOR EACH ROW
    EXECUTE FUNCTION update_payment_settings_updated_at();
