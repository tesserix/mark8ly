BEGIN;
SET LOCAL lock_timeout = '5s';
DELETE FROM trial_reminders WHERE offset_key = 'no_pm_t_minus_14';
ALTER TABLE trial_reminders DROP CONSTRAINT IF EXISTS trial_reminders_offset_key_check;
ALTER TABLE trial_reminders ADD CONSTRAINT trial_reminders_offset_key_check CHECK (offset_key IN (
    'no_pm_t_minus_15', 'no_pm_t_minus_10', 'no_pm_t_minus_7',
    'no_pm_t_minus_3', 'no_pm_t_minus_1', 'has_pm_t_minus_1'
));
COMMIT;
