package postgresql

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"iqnect.ai/api/internal/model"
)

func (r *postgresRepository) CreateDocumentTask(ctx context.Context, task *model.DocumentTask) error {
	return execute(ctx, r.conn(ctx), createDocumentTaskSQL, pgx.NamedArgs{
		"id":          task.ID,
		"tenant_id":   task.TenantID,
		"started_on":  task.StartedOn,
		"created_by":  task.CreatedBy.ID,
		"storage_key": task.StorageKey,
		"file_type":   task.FileType,
		"task_type":   task.TaskType,
		"file_name":   task.FileName,
		"status":      task.Status,
		"errors":      task.Errors,
		"response":    task.Response,
		"arguments":   task.Arguments,
	})
}

func (r *postgresRepository) GetDocumentTask(ctx context.Context, taskId uuid.UUID) (*model.DocumentTask, error) {
	return getOne[model.DocumentTask](ctx, r.conn(ctx), getDocumentTaskSQL, pgx.NamedArgs{"id": taskId})
}

func (r *postgresRepository) UpdateDocumentTask(ctx context.Context, task *model.DocumentTask) error {
	return execute(ctx, r.conn(ctx), updateDocumentTaskSQL, pgx.NamedArgs{
		"id":         task.ID,
		"status":     task.Status,
		"errors":     task.Errors,
		"response":   task.Response,
		"arguments":  task.Arguments,
		"started_on": task.StartedOn,
	})
}
