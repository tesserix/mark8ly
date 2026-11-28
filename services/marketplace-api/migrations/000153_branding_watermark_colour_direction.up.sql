-- Watermark mark colour and repeat direction. Defaults reproduce the 000151 look.
ALTER TABLE store_branding
    ADD COLUMN watermark_color     varchar(10) NOT NULL DEFAULT 'original'
        CHECK (watermark_color IN ('original', 'white', 'dark')),
    ADD COLUMN watermark_direction varchar(12) NOT NULL DEFAULT 'diagonal'
        CHECK (watermark_direction IN ('diagonal', 'horizontal', 'vertical'));
