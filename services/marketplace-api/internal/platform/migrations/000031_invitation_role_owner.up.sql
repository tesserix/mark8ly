-- Allow the owner label a co-owner grant writes (#1565). Confirming a
-- co-owner failed on this constraint.
ALTER TABLE invitations DROP CONSTRAINT IF EXISTS invitations_role_valid;

ALTER TABLE invitations ADD CONSTRAINT invitations_role_valid
    CHECK (role IN ('admin', 'manager', 'staff', 'viewer', 'cashier', 'owner'));
