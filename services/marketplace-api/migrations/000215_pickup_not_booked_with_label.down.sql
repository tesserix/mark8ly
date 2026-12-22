SET lock_timeout = '5s';
ALTER TABLE shipping_carrier_configs ALTER COLUMN auto_schedule_pickup SET DEFAULT TRUE;
