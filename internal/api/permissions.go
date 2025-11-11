package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/authz"
	"iqnect.ai/api/internal/service"
	"iqnect.ai/api/internal/service/dto"
)

func ListPermissions(permissionService *service.PermissionService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		entityType, entityID, err := getEntityTypeAndEntityIDFromPath(r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		// Call the service
		resp, err := permissionService.ListPermissions(ctx, authz.EntityType(entityType), entityID)
		writeJSONResponse(w, r, http.StatusOK, resp, "ListPermissions", err)
	})
}

func GetPermission(permissionService *service.PermissionService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		entityType, entityID, err := getEntityTypeAndEntityIDFromPath(r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		permissionID, err := getAndValidateUUIDPathParamByName("permission_id", r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		// Call the service
		resp, err := permissionService.GetPermission(ctx, authz.EntityType(entityType), entityID, permissionID)
		writeJSONResponse(w, r, http.StatusOK, resp, "GetPermission", err)
	})
}

func CreatePermission(permissionService *service.PermissionService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		// Validate entity type
		entityType, entityID, err := getEntityTypeAndEntityIDFromPath(r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		// Parse request body
		var req dto.CreateEntityPermissionRequest
		if err := parseAndValidateJSON(r.Body, &req); err != nil {
			logger.Error("failed to parse request body", "error", err)
			writeError(w, r, err)
			return
		}

		// Call the service
		resp, err := permissionService.CreatePermission(ctx, authz.EntityType(entityType), entityID, &req)
		writeJSONResponse(w, r, http.StatusCreated, resp, "CreatePermission", err)
	})
}

func UpdatePermission(permissionService *service.PermissionService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		entityType, entityID, err := getEntityTypeAndEntityIDFromPath(r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}
		permissionID, err := getAndValidateUUIDPathParamByName("permission_id", r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		// Parse request body
		var req dto.UpdateEntityPermissionRequest
		if err := parseAndValidateJSON(r.Body, &req); err != nil {
			logger.Error("failed to parse request body", "error", err)
			writeError(w, r, err)
			return
		}

		// Call the service
		resp, err := permissionService.UpdatePermission(ctx, entityType, entityID, permissionID, &req)
		writeJSONResponse(w, r, http.StatusOK, resp, "UpdatePermission", err)
	})
}

func DeletePermission(permissionService *service.PermissionService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		// Validate entity type
		entityType, entityID, err := getEntityTypeAndEntityIDFromPath(r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		permissionID, perr := getAndValidateUUIDPathParamByName("permission_id", r)
		if perr != nil {
			logger.Error("failed to parse path parameters", "error", perr)
			writeError(w, r, perr)
			return
		}

		// Call the service
		err = permissionService.DeletePermission(ctx, authz.EntityType(entityType), entityID, permissionID)
		writeNoContentResponse(w, r, "DeletePermission", err)
	})
}

func GetValidActions(permissionService *service.PermissionService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		entityType, entityID, err := getEntityTypeAndEntityIDFromPath(r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		// Call the service
		resp, err := permissionService.GetValidActions(ctx, entityType, entityID)
		writeJSONResponse(w, r, http.StatusOK, resp, "GetValidActions", err)
	})
}

func GetValidEntityTypes(permissionService *service.PermissionService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		resp, err := permissionService.GetValidEntityTypes(ctx)
		writeJSONResponse(w, r, http.StatusOK, resp, "GetValidEntityTypes", err)
	})
}

func GetPermissionsForUser(permissionService *service.PermissionService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		userID, err := getAndValidateUUIDPathParamByName("user_id", r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		// Call the service
		resp, err := permissionService.GetPermissionsForUser(ctx, userID)
		writeJSONResponse(w, r, http.StatusOK, resp, "GetPermissionsForUser", err)
	})
}

func GetPermissionsForGroup(permissionService *service.PermissionService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		groupID, err := getAndValidateUUIDPathParamByName("group_id", r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		// Call the service
		resp, err := permissionService.GetPermissionsForGroup(ctx, groupID)
		writeJSONResponse(w, r, http.StatusOK, resp, "GetPermissionsForGroup", err)
	})
}

func CanPerformAction(permissionService *service.PermissionService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		userID, err := getAndResolveUserPathParamByName(userIDPathParam, r)

		// Parse request body
		var req dto.CanPerformActionRequest
		if err := parseAndValidateJSON(r.Body, &req); err != nil {
			logger.Error("failed to parse request body", "error", err)
			writeError(w, r, err)
			return
		}

		resp, err := permissionService.CanPerformAction(ctx, userID, req)
		writeJSONResponse(w, r, http.StatusOK, resp, "CanPerformAction", err)
	})
}

// getEntityTypeAndEntityIDFromPath extracts entity type and entity ID from the request path,
// and returns an error if any of the values are invalid.
func getEntityTypeAndEntityIDFromPath(r *http.Request) (authz.EntityType, string, dto.ProblemError) {
	entityType := chi.URLParam(r, "entity_type")
	if entityType == "global" {
		entityType = "*"
	}
	if !authz.IsEntityTypeValid(entityType) {
		return "", "", dto.Error404NotFound("Invalid 'entity_type'")
	}

	entityID := chi.URLParam(r, "entity_id")
	// If entityID is set to "all", or is empty, it should be "*"
	if entityID == "all" || entityID == "" {
		entityID = "*"
	}
	// If entity_type is global, entity ID should be "*"
	if entityType == "*" && entityID != "*" {
		return "", "", dto.Error400BadRequest(dto.ErrorValidationType, "entity_id must be '*' for global entity type")
	}
	return authz.EntityType(entityType), entityID, nil
}
