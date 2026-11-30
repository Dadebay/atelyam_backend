BEGIN;

ALTER TABLE public.atelyam_admin_broadcasts
    DROP CONSTRAINT IF EXISTS atelyam_admin_broadcasts_state_check;
ALTER TABLE public.atelyam_admin_broadcasts
    ADD CONSTRAINT atelyam_admin_broadcasts_state_check
    CHECK (state IN ('queued','sending','sent','failed'));
ALTER TABLE public.atelyam_admin_broadcasts
    ADD COLUMN IF NOT EXISTS unknown_count integer NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS public.atelyam_admin_broadcast_deliveries (
    request_id uuid NOT NULL REFERENCES public.atelyam_admin_broadcasts(request_id) ON DELETE CASCADE,
    device_token text NOT NULL,
    state varchar(16) NOT NULL DEFAULT 'pending'
        CHECK (state IN ('pending','sending','sent','failed','unknown')),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (request_id, device_token)
);

CREATE INDEX IF NOT EXISTS atelyam_admin_broadcast_deliveries_pending_idx
    ON public.atelyam_admin_broadcast_deliveries (request_id, state);

COMMIT;
