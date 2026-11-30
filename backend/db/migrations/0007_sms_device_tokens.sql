BEGIN;

CREATE TABLE IF NOT EXISTS public.atelyam_sms_device_tokens (
    id bigserial PRIMARY KEY,
    label varchar(80) NOT NULL,
    actor_user_id integer NOT NULL REFERENCES public.auth_user(id),
    token_hash bytea NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    last_used_at timestamptz,
    revoked_at timestamptz
);

COMMIT;
