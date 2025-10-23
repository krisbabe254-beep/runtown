-- Migration: Add payout method fields to withdrawal_requests table
-- Date: 2025-10-18

-- Add new columns for flexible payout methods
ALTER TABLE withdrawal_requests 
ADD COLUMN IF NOT EXISTS payout_method VARCHAR(20) DEFAULT 'bank',
ADD COLUMN IF NOT EXISTS phone_number VARCHAR(20),
ADD COLUMN IF NOT EXISTS paybill_number VARCHAR(10);

-- Update existing records to have default payout method
UPDATE withdrawal_requests 
SET payout_method = 'bank' 
WHERE payout_method IS NULL;

-- Add index for better query performance
CREATE INDEX IF NOT EXISTS idx_withdrawal_requests_payout_method ON withdrawal_requests(payout_method);
CREATE INDEX IF NOT EXISTS idx_withdrawal_requests_status_created ON withdrawal_requests(status, created_at);

-- Add comments for documentation
COMMENT ON COLUMN withdrawal_requests.payout_method IS 'Payment method: bank, mobile_money, paybill';
COMMENT ON COLUMN withdrawal_requests.phone_number IS 'Phone number for mobile money transfers (254xxxxxxxxx format)';
COMMENT ON COLUMN withdrawal_requests.paybill_number IS 'Paybill number for business payments';
