-- This adds the document importer permissions to system groups
-- This effectively does what internal/service/system_service.go:systemGroupAuthorizedActions already does for new systems
INSERT INTO auth.authorized_action (id, tenant_id, user_id, group_id, action, entity_type, entity_id, created_by,
                                    expires_on)
SELECT gen_random_uuid(),
       tenant_id,
       NULL,
       id,
       action,
       entity_type,
       entity_id,
       '1a9e1c1e-7f5e-4e7e-8b0e-15e9c7f5e000',
       NULL
FROM (SELECT id,
             tenant_id,
             'EntityCreate'  AS action,
             'document_task' AS entity_type,
             '*'::text        AS entity_id
      FROM integration.system
      UNION ALL
      SELECT id,
             tenant_id,
             'EntityRead'    AS action,
             'document_task' AS entity_type,
             '*'::text       AS entity_id
      FROM integration.system) AS actions;