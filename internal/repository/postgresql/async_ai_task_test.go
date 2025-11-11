package postgresql

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"iqnect.ai/api/internal/constants"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"iqnect.ai/api/internal/model"
)

func TestAsyncAITask(t *testing.T) {
	pool, ctx := setupTest(t)
	repo := NewEntitiesRepository(pool)

	t.Run("CreateAndGetAsyncAITask", func(t *testing.T) {
		// Create a test async AI task
		request := &model.AsyncAITask{
			ID:          uuid.New(),
			Type:        model.AsyncRefactorTask,
			TenantID:    constants.SystemTenantID,
			RequestID:   "test-request-123",
			Payload:     json.RawMessage(`{"test": "request"}`),
			PayloadHash: "test-hash-abc123",
			Response:    json.RawMessage(`{"test": "response"}`),
			Model:       "gpt-4",
			Provider:    "OpenAI",
			CreatedOn:   time.Now().UTC(),
		}

		// Create the request
		err := repo.CreateAsyncAITask(ctx, request)
		require.NoError(t, err)

		// Get by ID
		retrieved, err := repo.GetAsyncAITask(ctx, request.ID)
		require.NoError(t, err)
		assert.Equal(t, request.ID, retrieved.ID)
		assert.Equal(t, request.RequestID, retrieved.RequestID)
		assert.Equal(t, request.PayloadHash, retrieved.PayloadHash)
		assert.JSONEq(t, string(request.Payload), string(retrieved.Payload))
		assert.Nil(t, retrieved.ErrorDetail)
		assert.Equal(t, request.Model, retrieved.Model)
		assert.Equal(t, request.Provider, retrieved.Provider)
		assert.False(t, retrieved.IsResolved())
		assert.True(t, retrieved.IsPending())
		assert.Equal(t, request.Status, retrieved.Status)
		assert.Equal(t, model.AsyncAITaskStatusPending, retrieved.Status)
		assert.Nil(t, retrieved.StartedOn)

		// Get by payload hash
		retrievedByHash, err := repo.GetAsyncAITaskByPayloadHash(ctx, request.Type, request.PayloadHash)
		require.NoError(t, err)
		assert.Equal(t, request.ID, retrievedByHash.ID)
	})

	t.Run("GetPendingAsyncAITasks", func(t *testing.T) {
		// Create multiple requests
		for i := 0; i < 3; i++ {
			request := &model.AsyncAITask{
				ID:          uuid.New(),
				Type:        model.AsyncRefactorTask,
				TenantID:    constants.SystemTenantID,
				RequestID:   fmt.Sprintf("test-pending-%d", i),
				Payload:     json.RawMessage(`{"request":"pending"}`),
				PayloadHash: fmt.Sprintf("pending-hash-%d", i),
				Model:       "gpt-3.5-turbo",
				Provider:    "OpenAI",
				CreatedOn:   time.Now().UTC(),
			}
			err := repo.CreateAsyncAITask(ctx, request)
			require.NoError(t, err)
		}

		// Get pending requests
		pending, err := repo.GetPendingAsyncAITasks(ctx, 10)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, len(pending), 3)

		// All should be pending
		for _, req := range pending {
			assert.True(t, req.IsPending())
		}
	})

	t.Run("MarkAsyncAITaskInProgress", func(t *testing.T) {
		request := &model.AsyncAITask{
			ID:          uuid.New(),
			Type:        model.AsyncRefactorTask,
			TenantID:    constants.SystemTenantID,
			RequestID:   "test-in-progress",
			Payload:     json.RawMessage(`{"request":"in-progress"}`),
			PayloadHash: "in-progress-hash",
			Model:       "gpt-3.5-turbo",
			Provider:    "OpenAI",
			CreatedOn:   time.Now().UTC(),
		}
		err := repo.CreateAsyncAITask(ctx, request)
		require.NoError(t, err)

		err = repo.MarkAsyncAITaskInProgress(ctx, request.ID)
		require.NoError(t, err)

		updated, err := repo.GetAsyncAITask(ctx, request.ID)
		require.NoError(t, err)
		assert.Equal(t, model.AsyncAITaskStatusInProgress, updated.Status)
		if assert.NotNil(t, updated.StartedOn) {
			assert.WithinDuration(t, time.Now().UTC(), *updated.StartedOn, 5*time.Second)
		}
		assert.NotNil(t, updated.LastCheckedOn)
	})

	t.Run("MarkAsyncAITaskResolved", func(t *testing.T) {
		// Create a pending request
		request := &model.AsyncAITask{
			ID:          uuid.New(),
			Type:        model.AsyncRefactorTask,
			TenantID:    constants.SystemTenantID,
			RequestID:   "test-resolve-123",
			Payload:     json.RawMessage(`{"request":"resolve"}`),
			PayloadHash: "resolve-hash-abc",
			Model:       "gpt-4-turbo",
			Provider:    "OpenAI",
			CreatedOn:   time.Now().UTC(),
		}
		err := repo.CreateAsyncAITask(ctx, request)
		require.NoError(t, err)

		// Mark as resolved
		response := json.RawMessage(`{"result": "completed"}`)
		err = repo.MarkAsyncAITaskResolved(ctx, request.ID, response)
		require.NoError(t, err)

		// Verify it's resolved
		resolved, err := repo.GetAsyncAITask(ctx, request.ID)
		require.NoError(t, err)
		assert.True(t, resolved.IsResolved())
		assert.False(t, resolved.IsPending())
		assert.NotNil(t, resolved.ResolvedOn)
		assert.Equal(t, model.AsyncAITaskStatusCompleted, resolved.Status)
		assert.Nil(t, resolved.ErrorDetail)
	})

	t.Run("MarkAsyncAITaskFailed", func(t *testing.T) {
		request := &model.AsyncAITask{
			ID:          uuid.New(),
			Type:        model.AsyncRefactorTask,
			TenantID:    constants.SystemTenantID,
			RequestID:   "test-failed-123",
			PayloadHash: "failed-hash-abc",
			Payload:     json.RawMessage(`{"request":"failed"}`),
			Model:       "gpt-4o",
			Provider:    "OpenAI",
			CreatedOn:   time.Now().UTC(),
		}
		err := repo.CreateAsyncAITask(ctx, request)
		require.NoError(t, err)

		errorDetail := "provider returned 500"
		err = repo.MarkAsyncAITaskFailed(ctx, request.ID, errorDetail)
		require.NoError(t, err)

		failed, err := repo.GetAsyncAITask(ctx, request.ID)
		require.NoError(t, err)
		assert.True(t, failed.IsResolved())
		assert.True(t, failed.IsFailed())
		assert.Equal(t, model.AsyncAITaskStatusFailed, failed.Status)
		if assert.NotNil(t, failed.ErrorDetail) {
			assert.Equal(t, errorDetail, *failed.ErrorDetail)
		}
		assert.Nil(t, failed.Response)
	})

	t.Run("GetPendingAsyncAITasksByProvider", func(t *testing.T) {
		provider := "Mistral"
		// Create multiple requests for different providers
		for i := 0; i < 2; i++ {
			request := &model.AsyncAITask{
				ID:          uuid.New(),
				Type:        model.AsyncRefactorTask,
				TenantID:    constants.SystemTenantID,
				RequestID:   fmt.Sprintf("mistral-request-%d", i),
				PayloadHash: fmt.Sprintf("mistral-hash-%d", i),
				Model:       "claude-3-opus",
				Provider:    provider,
				CreatedOn:   time.Now().UTC(),
			}
			err := repo.CreateAsyncAITask(ctx, request)
			require.NoError(t, err)
		}

		// Create one request for a different provider
		otherRequest := &model.AsyncAITask{
			ID:          uuid.New(),
			Type:        model.AsyncRefactorTask,
			TenantID:    constants.SystemTenantID,
			RequestID:   "openai-request-other",
			PayloadHash: "openai-hash-other",
			Model:       "gpt-4",
			Provider:    "OpenAI",
			CreatedOn:   time.Now().UTC(),
		}
		err := repo.CreateAsyncAITask(ctx, otherRequest)
		require.NoError(t, err)

		// Get pending requests by provider
		pendingByProvider, err := repo.GetPendingAsyncAITasksByProvider(ctx, provider, 10)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, len(pendingByProvider), 2)

		// All should be from the specified provider and pending
		for _, req := range pendingByProvider {
			assert.Equal(t, provider, req.Provider)
			assert.True(t, req.IsPending())
		}
	})

	t.Run("CleanupOldAsyncAITasks", func(t *testing.T) {
		// Create old requests (older than 1 day)
		oldTime := time.Now().UTC().Add(-25 * time.Hour)
		for i := 0; i < 3; i++ {
			request := &model.AsyncAITask{
				ID:          uuid.New(),
				Type:        model.AsyncRefactorTask,
				TenantID:    constants.SystemTenantID,
				RequestID:   fmt.Sprintf("old-request-%d", i),
				PayloadHash: fmt.Sprintf("old-hash-%d", i),
				Model:       "gpt-3.5-turbo",
				Provider:    "OpenAI",
				CreatedOn:   oldTime,
			}
			err := repo.CreateAsyncAITask(ctx, request)
			require.NoError(t, err)
		}

		// Create recent requests (less than 1 day old)
		for i := 0; i < 2; i++ {
			request := &model.AsyncAITask{
				ID:          uuid.New(),
				Type:        model.AsyncRefactorTask,
				TenantID:    constants.SystemTenantID,
				RequestID:   fmt.Sprintf("recent-request-%d", i),
				PayloadHash: fmt.Sprintf("recent-hash-%d", i),
				Model:       "gpt-4",
				Provider:    "OpenAI",
				CreatedOn:   time.Now().UTC().Add(-1 * time.Hour),
			}
			err := repo.CreateAsyncAITask(ctx, request)
			require.NoError(t, err)
		}

		// Cleanup requests older than 1 day
		repo.Clean(ctx)

		// Verify recent requests still exist
		pendingRecent, err := repo.GetPendingAsyncAITasks(ctx, 10)
		require.NoError(t, err)

		// Filter for only recent requests (should have at least 2)
		recentCount := 0
		for _, req := range pendingRecent {
			if req.CreatedOn.After(time.Now().UTC().Add(-2 * time.Hour)) {
				recentCount++
			}
		}
		assert.GreaterOrEqual(t, recentCount, 2)
	})
}
