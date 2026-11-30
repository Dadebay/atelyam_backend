BEGIN;

CREATE TABLE IF NOT EXISTS public.atelyam_admin_broadcasts (
    request_id uuid PRIMARY KEY,
    actor_user_id integer NOT NULL REFERENCES public.auth_user(id),
    audience varchar(16) NOT NULL CHECK (audience IN ('all','business','customer')),
    title varchar(100) NOT NULL,
    body text NOT NULL,
    state varchar(16) NOT NULL CHECK (state IN ('sending','sent','failed')),
    device_count integer NOT NULL,
    sent_count integer NOT NULL DEFAULT 0,
    failed_count integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);

CREATE INDEX IF NOT EXISTS atelyam_admin_broadcasts_created_idx
    ON public.atelyam_admin_broadcasts (created_at DESC);

COMMIT;
