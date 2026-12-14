SET lock_timeout = '5s';

ALTER TABLE IF EXISTS passkeys
    DROP COLUMN IF EXISTS backup_state,
    DROP COLUMN IF EXISTS backup_eligible;
