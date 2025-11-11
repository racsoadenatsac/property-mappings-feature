package postgresql

const (
	createAsyncAITaskSQL = `
		INSERT INTO analytics.async_ai_task (id, tenant_id, type, request_id, payload_hash, payload, response, error_detail, model, provider, status, started_on, created_on, last_checked_on, resolved_on)
		VALUES (@id, @tenant_id, @type, @request_id, @payload_hash, @payload, @response, @error_detail, @model, @provider, @status, @started_on, @created_on, @last_checked_on, @resolved_on);`

	baseAsyncAITaskSQL = `SELECT id, tenant_id, type, request_id, payload_hash, payload, response, error_detail, model, provider, status, started_on, created_on, last_checked_on, resolved_on FROM analytics.async_ai_task`

	getAsyncAITaskByIDSQL = baseAsyncAITaskSQL + ` WHERE id = @id;`

	getAsyncAITaskByPayloadHashSQL = baseAsyncAITaskSQL + ` WHERE payload_hash = @payload_hash AND type = @type AND status != 'FAILED';`

	updateAsyncAITaskSQL = `
		UPDATE analytics.async_ai_task 
		SET request_id = @request_id,
			payload = @payload,
			payload_hash = @payload_hash,
			response = @response,
			error_detail = @error_detail,
			model = @model,
			provider = @provider,
			status = @status,
			type = @type,
			started_on = @started_on,
			last_checked_on = @last_checked_on,
			resolved_on = @resolved_on
		WHERE id = @id;`

	getPendingAsyncAITasksSQL = baseAsyncAITaskSQL + ` 
		WHERE status = 'PENDING' 
		ORDER BY created_on ASC 
		LIMIT @limit;`

	getPendingAsyncAITasksByProviderSQL = baseAsyncAITaskSQL + ` 
		WHERE status = 'PENDING' AND provider = @provider
		ORDER BY created_on ASC 
		LIMIT @limit;`

	markAsyncAITaskInProgressSQL = `
		UPDATE analytics.async_ai_task
		SET status = 'IN_PROGRESS',
			started_on = COALESCE(started_on, NOW()),
			last_checked_on = NOW()
		WHERE id = @id
		  AND status IN ('PENDING', 'IN_PROGRESS');`

	markAsyncAITaskResolvedSQL = `
		UPDATE analytics.async_ai_task 
		SET response = @response,
			error_detail = NULL,
			status = 'COMPLETED',
			resolved_on = @resolved_on
		WHERE id = @id;`

	markAsyncAITaskFailedSQL = `
		UPDATE analytics.async_ai_task
		SET response = NULL,
			error_detail = @error_detail,
			status = 'FAILED',
			resolved_on = @resolved_on
		WHERE id = @id;`

	deleteAsyncAITaskSQL = `
		DELETE FROM analytics.async_ai_task 
		WHERE id = @id;`

	cleanupOldAsyncAITasksSQL = `
		DELETE FROM analytics.async_ai_task 
		WHERE created_on < @cutoff_time;`
)
