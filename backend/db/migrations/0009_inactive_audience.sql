BEGIN;

ALTER TABLE public.atelyam_admin_broadcasts
    DROP CONSTRAINT IF EXISTS atelyam_admin_broadcasts_audience_check;
ALTER TABLE public.atelyam_admin_broadcasts
    ADD CONSTRAINT atelyam_admin_broadcasts_audience_check
    CHECK (audience IN ('all','business','customer','inactive'));

COMMIT;
