-- Additive admin audit for targeted notifications. Replaying a request ID is safe.
BEGIN;

CREATE TABLE IF NOT EXISTS public.atelyam_admin_pushes (
    request_id uuid PRIMARY KEY,
    actor_user_id integer NOT NULL REFERENCES public.auth_user(id),
    target_user_id integer NOT NULL REFERENCES public.auth_user(id),
    title varchar(100) NOT NULL,
    body text NOT NULL,
    state varchar(16) NOT NULL CHECK (state IN ('sending', 'sent', 'failed')),
    sent_count integer NOT NULL DEFAULT 0,
    failed_count integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);

CREATE INDEX IF NOT EXISTS atelyam_admin_pushes_target_idx
    ON public.atelyam_admin_pushes (target_user_id, created_at DESC);

COMMIT;
