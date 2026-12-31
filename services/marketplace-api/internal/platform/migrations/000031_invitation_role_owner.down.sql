-- Co-owners go back to admin so the narrower constraint holds.
UPDATE invitations SET role = 'admin' WHERE role = 'owner';
ALTER TABLE invitations DROP CONSTRAINT IF EXISTS invitations_role_valid;
ALTER TABLE invitations ADD CONSTRAINT invitations_role_valid
    CHECK (role IN ('admin', 'manager', 'staff', 'viewer', 'cashier'));
