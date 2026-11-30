BEGIN;

-- Existing messages and attempts keep their one-part value. These additions
-- let the new dispatcher reserve every SMS segment before a device sends it.
ALTER TABLE public.atelyam_sms_campaigns
    ALTER COLUMN message TYPE text,
    ADD COLUMN IF NOT EXISTS part_count smallint NOT NULL DEFAULT 1
        CHECK (part_count BETWEEN 1 AND 5);

ALTER TABLE public.atelyam_sms_jobs
    ALTER COLUMN message TYPE text,
    ADD COLUMN IF NOT EXISTS part_count smallint NOT NULL DEFAULT 1
        CHECK (part_count BETWEEN 1 AND 5);

ALTER TABLE public.atelyam_sms_attempts
    ADD COLUMN IF NOT EXISTS part_count smallint NOT NULL DEFAULT 1
        CHECK (part_count BETWEEN 1 AND 5);

COMMIT;
