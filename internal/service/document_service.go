package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/authz"
	"iqnect.ai/api/internal/dispatch"
	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/repository"
	"iqnect.ai/api/internal/service/dto"
)

type DocumentService struct {
	repo       repository.EntitiesRepository
	dispatcher dispatch.Dispatcher[*dto.DocumentTaskQueueItem]
}

func NewDocumentService(repo repository.EntitiesRepository, dispatcher dispatch.Dispatcher[*dto.DocumentTaskQueueItem]) *DocumentService {
	return &DocumentService{
		repo:       repo,
		dispatcher: dispatcher,
	}
}

func (s *DocumentService) CreateTask(ctx context.Context, req dto.DocumentTaskCreateRequest) (*dto.DocumentTaskResponse, dto.ProblemError) {
	principal := internal.GetPrincipalFromContext(ctx)
	logger := internal.GetLoggerFromContext(ctx, "function", "DocumentService.CreateTask")

	// Validate that the user has permissions to create document tasks.
	if err := principal.AssertCanDoAction(authz.EntityCreate, authz.Entity{
		Type:     authz.DocumentTaskEntity,
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}
	task := &model.DocumentTask{
		ID:         uuid.New(),
		TenantID:   principal.TenantID,
		CreatedBy:  model.UserReference{ID: principal.UserID},
		StorageKey: req.FileStorageKey,
		FileType:   req.FileType,
		TaskType:   req.TaskType,
		FileName:   req.FileName,
		Status:     model.DocumentTaskStatusPending,
		Errors:     "",
		Response:   nil,
		Arguments:  req.Arguments,
	}
	err := s.repo.WithinTransaction(ctx, func(tranContext context.Context) error {
		err := s.repo.CreateDocumentTask(tranContext, task)
		if err != nil {
			logger.Error("failed to create document task", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to register document task")
		}

		// Now grant the user that just created the entity the required permissions to manage it.
		authActions, err := s.repo.CreateAndGetAuthorizedActions(tranContext, model.NewManageAuthorizedActionCreateDTO(
			task.TenantID.String(), principal.UserID, authz.DocumentTaskEntity, task.ID.String()))
		if err != nil {
			logger.Error("Failed to create entity authorized action", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create entity authorized action", err)
		}
		// Refresh the principal authorized actions, as the user now has the required permissions to manage the entity.
		principal.UpdateAuthorizedActions(authActions)
		return nil
	})
	if err != nil {
		// if the error is a StatusError, it means that the transaction has already been rolled back.
		var problemError dto.ProblemError
		if errors.As(err, &problemError) {
			return nil, problemError
		} else {
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create entity", err)
		}
	}

	// Queue the item for processing
	if s.dispatcher == nil {
		logger.Error("document task dispatcher not configured")
		return nil, dto.Error500InternalServerError(dto.ErrorConfigurationType, "document task dispatcher not configured")
	}
	err = s.dispatcher.Dispatch(ctx, &dto.DocumentTaskQueueItem{
		ID:   task.ID,
		Type: task.TaskType,
	})
	if err != nil {
		logger.Error("failed to queue document task", "error", err)
		// If the queuing fails, we should mark the task as failed
		task.Status = model.DocumentTaskStatusFailed
		task.Errors = "Failed to queue document task for processing"
		updateErr := s.repo.UpdateDocumentTask(ctx, task)
		if updateErr != nil {
			logger.Error("failed to update document task after queuing failure", "error", updateErr)
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to update document task after queuing failure", updateErr)
		}
	}

	return s.GetTask(ctx, task.ID)
}

func (s *DocumentService) GetTask(ctx context.Context, taskID uuid.UUID) (*dto.DocumentTaskResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	task, err := s.repo.GetDocumentTask(ctx, taskID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("Document task not found")
		}
		logger.Error("failed to retrieve document task", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve document task", err)
	}

	// Validate that the user has permissions to read the entity.
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       task.ID.String(),
		Type:     authz.DocumentTaskEntity,
		TenantID: task.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	return &dto.DocumentTaskResponse{
		ID:        task.ID,
		UpdatedOn: task.UpdatedOn,
		CreatedOn: task.CreatedOn,
		StartedOn: task.StartedOn,
		Status:    task.Status,
		FileType:  task.FileType,
		TaskType:  task.TaskType,
		Filename:  task.FileName,
		Response:  task.Response,
		Errors:    task.Errors,
		Arguments: task.Arguments,
	}, nil
}
