-- 000161_deactivate_sea_countries.up.sql
-- Stop offering Southeast Asia (product decision, 8 Dec 2026): the markets need
-- the Ninja Van carrier, which has never been tested. Rows are kept, only
-- hidden from signup. Idempotent; VN may have no row, which is fine.
UPDATE supported_countries
   SET is_active = false
 WHERE country_code IN ('SG', 'MY', 'TH', 'PH', 'ID', 'VN')
   AND is_active;
