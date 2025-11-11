-- Rename the queued state to pending for document processing tasks
ALTER TYPE analytics.document_processing_task_status RENAME VALUE 'QUEUED' TO 'PENDING';

-- Ensure the default aligns with the new state name
ALTER TABLE
    analytics.document_processing_task
ALTER COLUMN
    STATUS
SET
    DEFAULT 'PENDING';

-- Add started_on tracking for document tasks
ALTER TABLE
    analytics.document_processing_task
ADD
    COLUMN IF NOT EXISTS started_on timestamptz;

COMMENT ON COLUMN analytics.document_processing_task.started_on IS 'Timestamp when the task first entered the IN_PROGRESS state.';

-- Best effort backfill: if a task has progressed, just set it to when it was created
UPDATE
    analytics.document_processing_task
SET
    started_on = created_on
WHERE
    started_on IS NULL
    AND STATUS IN ('IN_PROGRESS', 'COMPLETED', 'FAILED');

-- Add the IN_PROGRESS state to the async AI task enum
ALTER TYPE analytics.async_ai_task_status
ADD
    VALUE 'IN_PROGRESS'
AFTER
    'PENDING';

-- Add started_on tracking for async AI tasks
ALTER TABLE
    analytics.async_ai_task
ADD
    COLUMN IF NOT EXISTS started_on timestamptz;

COMMENT ON COLUMN analytics.async_ai_task.started_on IS 'Timestamp when the async task first entered the IN_PROGRESS state.';

-- Best effort backfill using the resolve timestamp for finished tasks
UPDATE
    analytics.async_ai_task
SET
    started_on = created_on
WHERE
    started_on IS NULL
    AND STATUS IN ('COMPLETED', 'FAILED');