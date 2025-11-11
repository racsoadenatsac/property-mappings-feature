package postgresql

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"iqnect.ai/api/internal/model"
)

func (r *postgresRepository) CreateAsyncAITask(ctx context.Context, task *model.AsyncAITask) error {
	if task.Status == "" {
		task.Status = model.AsyncAITaskStatusPending
	}
	return execute(ctx, r.conn(ctx), createAsyncAITaskSQL, pgx.NamedArgs{
		"id":              task.ID,
		"tenant_id":       task.TenantID,
		"type":            task.Type,
		"request_id":      task.RequestID,
		"payload":         task.Payload,
		"payload_hash":    task.PayloadHash,
		"response":        task.Response,
		"error_detail":    task.ErrorDetail,
		"model":           task.Model,
		"provider":        task.Provider,
		"status":          task.Status,
		"started_on":      task.StartedOn,
		"created_on":      task.CreatedOn,
		"last_checked_on": task.LastCheckedOn,
		"resolved_on":     task.ResolvedOn,
	})
}

func (r *postgresRepository) GetAsyncAITask(ctx context.Context, id uuid.UUID) (*model.AsyncAITask, error) {
	return getOne[model.AsyncAITask](ctx, r.conn(ctx), getAsyncAITaskByIDSQL, pgx.NamedArgs{
		"id": id,
	})
}

func (r *postgresRepository) GetAsyncAITaskByPayloadHash(ctx context.Context, taskType model.AsyncAITaskType, payloadHash string) (*model.AsyncAITask, error) {
	return getOne[model.AsyncAITask](ctx, r.conn(ctx), getAsyncAITaskByPayloadHashSQL, pgx.NamedArgs{
		"payload_hash": payloadHash,
		"type":         taskType,
	})
}

func (r *postgresRepository) UpdateAsyncAITask(ctx context.Context, task *model.AsyncAITask) error {
	return execute(ctx, r.conn(ctx), updateAsyncAITaskSQL, pgx.NamedArgs{
		"id":              task.ID,
		"request_id":      task.RequestID,
		"payload":         task.Payload,
		"payload_hash":    task.PayloadHash,
		"response":        task.Response,
		"error_detail":    task.ErrorDetail,
		"model":           task.Model,
		"provider":        task.Provider,
		"status":          task.Status,
		"type":            task.Type,
		"started_on":      task.StartedOn,
		"last_checked_on": task.LastCheckedOn,
		"resolved_on":     task.ResolvedOn,
	})
}

func (r *postgresRepository) GetPendingAsyncAITasks(ctx context.Context, limit int) ([]model.AsyncAITask, error) {
	return getMany[model.AsyncAITask](ctx, r.conn(ctx), getPendingAsyncAITasksSQL, pgx.NamedArgs{
		"limit": limit,
	})
}

func (r *postgresRepository) MarkAsyncAITaskInProgress(ctx context.Context, id uuid.UUID) error {
	return execute(ctx, r.conn(ctx), markAsyncAITaskInProgressSQL, pgx.NamedArgs{
		"id": id,
	})
}

func (r *postgresRepository) MarkAsyncAITaskResolved(ctx context.Context, id uuid.UUID, response []byte) error {
	now := time.Now()
	return execute(ctx, r.conn(ctx), markAsyncAITaskResolvedSQL, pgx.NamedArgs{
		"id":          id,
		"response":    response,
		"resolved_on": now,
	})
}

func (r *postgresRepository) MarkAsyncAITaskFailed(ctx context.Context, id uuid.UUID, errorDetail string) error {
	now := time.Now()
	return execute(ctx, r.conn(ctx), markAsyncAITaskFailedSQL, pgx.NamedArgs{
		"id":           id,
		"error_detail": errorDetail,
		"resolved_on":  now,
	})
}

func (r *postgresRepository) GetPendingAsyncAITasksByProvider(ctx context.Context, provider string, limit int) ([]model.AsyncAITask, error) {
	return getMany[model.AsyncAITask](ctx, r.conn(ctx), getPendingAsyncAITasksByProviderSQL, pgx.NamedArgs{
		"provider": provider,
		"limit":    limit,
	})
}

func (r *postgresRepository) DeleteAsyncAITask(ctx context.Context, id uuid.UUID) error {
	return execute(ctx, r.conn(ctx), deleteAsyncAITaskSQL, pgx.NamedArgs{
		"id": id,
	})
}

func (r *postgresRepository) cleanupOldAsyncAITasks(ctx context.Context, olderThan time.Duration) (int64, error) {
	cutoffTime := time.Now().Add(-olderThan)
	result, err := r.conn(ctx).Exec(ctx, cleanupOldAsyncAITasksSQL, pgx.NamedArgs{
		"cutoff_time": cutoffTime,
	})
	if err != nil {
		return 0, err
	}
	return result.RowsAffected(), nil
}
