SET lock_timeout = '5s';
UPDATE supported_countries SET is_active = true WHERE country_code IN ('BE','HK','SG','TH','MY','AT','BG','HR','CY','CZ','DK','EE','FI','GR','HU','LV','LT','LU','MT','NO','PL','PT','RO','SK','SI','SE','CH','MX','JP','AE');
