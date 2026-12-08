-- 000161_deactivate_sea_countries.down.sql
UPDATE supported_countries
   SET is_active = true
 WHERE country_code IN ('SG', 'MY', 'TH', 'PH', 'ID', 'VN')
   AND NOT is_active;
