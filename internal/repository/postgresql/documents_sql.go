package postgresql

const (
	createDocumentTaskSQL = `INSERT INTO analytics.document_processing_task (id, tenant_id, created_on, updated_on, started_on, created_by, storage_key, file_type, task_type,
                                                file_name, status, errors, response, arguments)
			VALUES (@id, @tenant_id, NOW(), NOW(), @started_on, @created_by, @storage_key, @file_type, @task_type, @file_name, @status, @errors, @response, @arguments)`

	updateDocumentTaskSQL = `UPDATE analytics.document_processing_task
			SET updated_on = NOW(),
				status     = @status,
				errors     = @errors,
				response   = @response,
				arguments  = @arguments,
				started_on = COALESCE(@started_on, started_on)
			WHERE id = @id;`

	getDocumentTaskSQL = `SELECT t.id, t.tenant_id, t.created_on, updated_on, started_on, auth.get_user_json(u_created_by) as created_by, storage_key, file_type, task_type,
							   file_name, status, errors, response, arguments
			FROM analytics.document_processing_task t
				JOIN auth."user" u_created_by on t.created_by = u_created_by.id
			WHERE t.id = @id;`
)
