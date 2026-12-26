SET lock_timeout = '5s';
-- Owner, 26 Dec 2026: back to the 12 countries with a tested carrier. The 30 countries opened
-- with Easyship as their only carrier (000222, 000223) close until Easyship passes for them on
-- dev; their rows stay so reopening is one UPDATE. No store was created in them.
UPDATE supported_countries SET is_active = false WHERE country_code IN ('BE','HK','SG','TH','MY','AT','BG','HR','CY','CZ','DK','EE','FI','GR','HU','LV','LT','LU','MT','NO','PL','PT','RO','SK','SI','SE','CH','MX','JP','AE');
