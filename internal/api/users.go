package api

import (
	"net/http"

	"iqnect.ai/api/internal/service/dto"

	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/service"
)

// This is the placeholder in the API path for the `:user_id` parameter
const userIDPathParam = "user_id"

func GetUser(userService *service.UserService, _ Endpoint) http.Handler {

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		userID, err := getAndResolveUserPathParamByName(userIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		resp, serr := userService.GetUser(ctx, userID)
		writeJSONResponse(w, r, http.StatusOK, resp, "GetUser", serr)
	})
}

func UpdateUser(userService *service.UserService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		userID, err := getAndResolveUserPathParamByName(userIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		var req dto.UpdateUserRequest
		if err := parseAndValidateJSON(r.Body, &req); err != nil {
			logger.Error("failed to read request body", "error", err)
			writeError(w, r, err)
			return
		}

		// Update the user
		serr := userService.UpdateUser(ctx, userID, &req)
		if serr != nil {
			logger.Error("service error", "error", serr)
			writeError(w, r, serr)
			return
		}

		newUserDetails, err := userService.GetUser(ctx, userID)
		writeJSONResponse(w, r, http.StatusOK, newUserDetails, "UpdateUser", err)
	})
}

func DeleteUser(userService *service.UserService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		userID, err := getAndResolveUserPathParamByName(userIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		serr := userService.DisableUser(ctx, userID)
		writeNoContentResponse(w, r, "DeleteUser", serr)
	})
}

func CreateUser(userService *service.UserService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		var req dto.NewUserRequest
		if err := parseAndValidateJSON(r.Body, &req); err != nil {
			logger.Error("failed to read request body", "error", err)
			writeError(w, r, err)
			return
		}

		resp, serr := userService.CreateUser(ctx, &req)
		writeJSONResponse(w, r, http.StatusCreated, resp, "CreateUser", serr)
	})
}

func CreateUserBulk(userService *service.UserService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		var req dto.UserBulkRequestCreationDTO
		if err := parseAndValidateJSON(r.Body, &req); err != nil {
			logger.Error("failed to read request body", "error", err)
			writeError(w, r, err)
			return
		}

		resp, serr := userService.CreateUsersBulk(ctx, &req)
		writeJSONResponse(w, r, http.StatusCreated, resp, "CreateUserBulk", serr)
	})
}

func ListUsers(s *service.UserService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		query, err := parseQueryWithDefault(r)
		if err != nil {
			writeError(w, r, err)
			return
		}

		users, serr := s.GetAllUsers(ctx, *query)
		if serr != nil {
			logger.Error("service error", "error", serr)
			writeError(w, r, serr)
			return
		}

		writeJSONResponse(w, r, http.StatusOK, envelope{"data": users}, "ListUsers", nil)
	})
}

func GetUserSettings(userService *service.UserService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		userID, err := getAndResolveUserPathParamByName(userIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		settings, serr := userService.GetUserSettings(ctx, userID)
		if serr != nil {
			logger.Error("service error", "error", serr)
			writeError(w, r, serr)
			return
		}

		writeJSONResponse(w, r, http.StatusOK, settings, "GetUserSettings", nil)
	})
}

func UpdateUserSettings(userService *service.UserService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		userID, err := getAndResolveUserPathParamByName(userIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		changes := make(map[string]interface{})
		serr := parseAndValidateJSON(r.Body, &changes)
		if serr != nil {
			logger.Error("failed to parse request body", "error", serr)
			writeError(w, r, serr)
			return
		}

		updated, sErr := userService.UpdateUserSettings(ctx, userID, changes)
		if sErr != nil {
			logger.Error("service error", "error", sErr)
			writeError(w, r, sErr)
			return
		}

		writeJSONResponse(w, r, http.StatusOK, updated, "UpdateUserSettings", nil)
	})
}
