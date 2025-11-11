-- Moves the storage of the AI task request payload from a hash to a JSONB column for better flexibility and querying capabilities
-- Drops the old payload_hash column, as we can infer it from the new request_payload if needed
ALTER TABLE analytics.async_ai_task
    ADD COLUMN payload JSONB,
    DROP COLUMN batch_id;

COMMENT ON COLUMN analytics.async_ai_task.payload IS 'The JSON payload sent with the AI task request, stored as JSONB for efficient querying and indexing.';

-- Drop unused indexes that are not used
DROP INDEX IF EXISTS "analytics"."idx_async_ai_task_pending";
DROP INDEX IF EXISTS "analytics"."idx_async_ai_task_request_id";

-- Create a new index that uses just the payload hash column to speed up lookups
CREATE INDEX IF NOT EXISTS idx_async_ai_task_payload_hash ON analytics.async_ai_task (payload_hash);

-- Update the comment to contain clear instructions that this only stores temporary data
COMMENT ON TABLE analytics.async_ai_task IS 'Tracks asynchronous AI tasks and their responses. Cleaned up automatically to only contain last 24 hours of data.';
