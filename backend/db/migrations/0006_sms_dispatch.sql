BEGIN;

CREATE TABLE IF NOT EXISTS public.atelyam_sms_campaigns (
    id uuid PRIMARY KEY,
    actor_user_id integer NOT NULL REFERENCES public.auth_user(id),
    message varchar(70) NOT NULL,
    state varchar(12) NOT NULL DEFAULT 'active' CHECK (state IN ('active','paused','completed')),
    total_count integer NOT NULL DEFAULT 0,
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);

CREATE TABLE IF NOT EXISTS public.atelyam_sms_jobs (
    id bigserial PRIMARY KEY,
    kind varchar(10) NOT NULL CHECK (kind IN ('otp','campaign')),
    region varchar(2),
    source_id bigint,
    campaign_id uuid REFERENCES public.atelyam_sms_campaigns(id),
    phone varchar(20) NOT NULL,
    message varchar(70) NOT NULL,
    state varchar(12) NOT NULL DEFAULT 'pending'
        CHECK (state IN ('pending','leased','sent','failed','unknown','cancelled')),
    lease_hash bytea,
    lease_until timestamptz,
    error_code varchar(80),
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    CONSTRAINT atelyam_sms_job_source_unique UNIQUE (kind,region,source_id),
    CONSTRAINT atelyam_sms_job_campaign_phone_unique UNIQUE (campaign_id,phone)
);

CREATE INDEX IF NOT EXISTS atelyam_sms_jobs_pending_idx
    ON public.atelyam_sms_jobs (state,kind,created_at,id);
CREATE INDEX IF NOT EXISTS atelyam_sms_jobs_campaign_idx
    ON public.atelyam_sms_jobs (campaign_id,state);

CREATE TABLE IF NOT EXISTS public.atelyam_sms_attempts (
    id bigserial PRIMARY KEY,
    job_id bigint NOT NULL REFERENCES public.atelyam_sms_jobs(id),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS atelyam_sms_attempts_recent_idx
    ON public.atelyam_sms_attempts (created_at DESC);

COMMIT;
