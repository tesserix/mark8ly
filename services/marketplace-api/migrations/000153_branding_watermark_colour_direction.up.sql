-- Watermark mark colour and repeat direction. Defaults reproduce the 000151 look.
-- Idempotent (IF NOT EXISTS / guarded constraints): prod has drifted from the
-- migration files before (see 000152), so this must survive a re-run.
SET lock_timeout = '5s';

ALTER TABLE store_branding
    ADD COLUMN IF NOT EXISTS watermark_color     varchar(10) NOT NULL DEFAULT 'original',
    ADD COLUMN IF NOT EXISTS watermark_direction varchar(12) NOT NULL DEFAULT 'diagonal';

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'store_branding_watermark_color_check') THEN
        ALTER TABLE store_branding ADD CONSTRAINT store_branding_watermark_color_check
            CHECK (watermark_color IN ('original', 'white', 'dark'));
    END IF;
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'store_branding_watermark_direction_check') THEN
        ALTER TABLE store_branding ADD CONSTRAINT store_branding_watermark_direction_check
            CHECK (watermark_direction IN ('diagonal', 'horizontal', 'vertical'));
    END IF;
END $$;
