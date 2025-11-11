-- Add system_last_modified column to resource_snapshot table
alter table analytics.resource_snapshot
    add system_last_modified timestamptz default now() not null;
-- Backfill existing records with created_on timestamp
update analytics.resource_snapshot
set system_last_modified = created_on;
-- Add comment to the new column
comment on column analytics.resource_snapshot.system_last_modified is 'When the resource was last modified in the underlying system';

alter table analytics.async_ai_task
    add type text not null default '';

comment on column analytics.async_ai_task.type is 'The type of AI task (e.g., refactor, decomposition, etc.)';

-- Recreate index on async_ai_task to include type
drop index analytics.idx_async_ai_task_payload_hash;

create index idx_async_ai_task_payload_hash
    on analytics.async_ai_task (payload_hash, type);

