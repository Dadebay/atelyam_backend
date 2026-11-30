-- Additive indexes for the existing Django schema. Run with psql autocommit:
-- CREATE INDEX CONCURRENTLY cannot run inside a transaction.
CREATE INDEX CONCURRENTLY IF NOT EXISTS atelyam_views_product_device_idx
    ON public.mobile_devices (product_id, device);

CREATE INDEX CONCURRENTLY IF NOT EXISTS atelyam_product_review_idx
    ON public.mobile_product (pending, created DESC, id DESC);

CREATE INDEX CONCURRENTLY IF NOT EXISTS atelyam_product_owner_created_idx
    ON public.mobile_product (user_id, created DESC, id DESC);
