SET lock_timeout = '5s';
-- Creating a label booked a carrier pickup, and cancelling the shipment left
-- that pickup booked. The pickup is now a separate step on the order. Before
-- launch no merchant relies on the old behaviour, so existing rows go off too.
ALTER TABLE shipping_carrier_configs ALTER COLUMN auto_schedule_pickup SET DEFAULT FALSE;
UPDATE shipping_carrier_configs SET auto_schedule_pickup = FALSE WHERE auto_schedule_pickup;
