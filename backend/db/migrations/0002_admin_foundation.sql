-- New admin state is separate from legacy Django sessions and data.
BEGIN;

CREATE TABLE IF NOT EXISTS public.atelyam_admin_sessions (
    token_hash bytea PRIMARY KEY,
    csrf_hash bytea NOT NULL,
    user_id integer NOT NULL REFERENCES public.auth_user(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz
);

CREATE INDEX IF NOT EXISTS atelyam_admin_sessions_expires_idx
    ON public.atelyam_admin_sessions (expires_at);

CREATE TABLE IF NOT EXISTS public.atelyam_admin_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_user_id integer NOT NULL REFERENCES public.auth_user(id),
    target_kind varchar(32) NOT NULL,
    target_id bigint NOT NULL,
    action varchar(32) NOT NULL,
    old_value text,
    new_value text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS atelyam_admin_events_created_idx
    ON public.atelyam_admin_events (created_at DESC, id DESC);

COMMIT;
