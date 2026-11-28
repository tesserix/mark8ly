-- Per-store product-image watermark settings (design 2026-11-27). Off by default.
ALTER TABLE store_branding
    ADD COLUMN watermark_enabled   boolean     NOT NULL DEFAULT false,
    ADD COLUMN watermark_mark      varchar(10) NOT NULL DEFAULT 'logo'
        CHECK (watermark_mark IN ('logo', 'name')),
    ADD COLUMN watermark_placement varchar(20) NOT NULL DEFAULT 'bottom-right'
        CHECK (watermark_placement IN ('top-left', 'top-right', 'bottom-left', 'bottom-right', 'centre', 'repeated')),
    ADD COLUMN watermark_opacity   smallint    NOT NULL DEFAULT 30
        CHECK (watermark_opacity BETWEEN 10 AND 60),
    ADD COLUMN watermark_size      varchar(10) NOT NULL DEFAULT 'medium'
        CHECK (watermark_size IN ('small', 'medium', 'large'));
