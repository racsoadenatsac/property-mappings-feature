package api

import (
	"net/http"

	"iqnect.ai/api/internal/service/dto"

	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/service"
)

// This is the placeholder in the API path for the `:tenant_id` parameter
const tenantIDPathParam = "tenant_id"

func ListTenants(tenantService *service.TenantService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		query, err := parseQueryWithDefault(r)
		if err != nil {
			writeError(w, r, err)
			return
		}

		resp, serr := tenantService.GetAllTenants(ctx, *query)
		if serr != nil {
			logger.Error("service error", "error", serr)
			writeError(w, r, serr)
			return
		}

		writeJSONResponse(w, r, http.StatusOK, resp, "ListTenants", nil)
	})
}

func GetTenant(tenantService *service.TenantService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		tenantID, err := getAndValidateUUIDPathParamByName(tenantIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		resp, serr := tenantService.GetTenant(ctx, tenantID)
		writeJSONResponse(w, r, http.StatusOK, resp, "GetTenant", serr)
	})
}

func CreateTenant(tenantService *service.TenantService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		req := &dto.CreateTenantRequest{}
		if err := parseAndValidateJSON(r.Body, req); err != nil {
			logger.Error("failed to parse request body", "error", err)
			writeError(w, r, err)
			return
		}

		resp, serr := tenantService.CreateTenant(ctx, req)
		if serr != nil {
			logger.Error("service error", "error", serr)
			writeError(w, r, serr)
			return
		}

		writeJSONResponse(w, r, http.StatusCreated, resp, "CreateTenant", nil)
	})
}

func UpdateTenant(tenantService *service.TenantService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		tenantID, err := getAndValidateUUIDPathParamByName(tenantIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		req := &dto.UpdateTenantRequest{}
		if err := parseAndValidateJSON(r.Body, req); err != nil {
			logger.Error("failed to parse request body", "error", err)
			writeError(w, r, err)
			return
		}

		resp, serr := tenantService.UpdateTenant(ctx, tenantID, req)
		if serr != nil {
			logger.Error("service error", "error", serr)
			writeError(w, r, serr)
			return
		}

		writeJSONResponse(w, r, http.StatusOK, resp, "UpdateTenant", nil)
	})
}

func DeleteTenant(tenantService *service.TenantService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		tenantID, err := getAndValidateUUIDPathParamByName(tenantIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		serr := tenantService.DisableTenant(ctx, tenantID)
		writeNoContentResponse(w, r, "DisableTenant", serr)
	})
}

func ListSSOConfigurations(tenantService *service.TenantService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		tenantID, err := getAndValidateUUIDPathParamByName(tenantIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		resp, serr := tenantService.GetAllSSOConfigurations(ctx, tenantID)
		if serr != nil {
			logger.Error("service error", "error", serr)
			writeError(w, r, serr)
			return
		}

		writeJSONResponse(w, r, http.StatusOK, resp, "ListSSOConfigurations", nil)
	})
}

func GetSSOConfiguration(tenantService *service.TenantService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		tenantID, err := getAndValidateUUIDPathParamByName(tenantIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		ssoName, err := getAndValidateStringPathParamByName("sso_name", r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		resp, serr := tenantService.GetSSOConfiguration(ctx, tenantID, ssoName)
		if serr != nil {
			logger.Error("service error", "error", serr)
			writeError(w, r, serr)
			return
		}

		writeJSONResponse(w, r, http.StatusOK, resp, "GetSSOConfiguration", nil)
	})
}

func CreateSSOConfiguration(tenantService *service.TenantService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		tenantID, err := getAndValidateUUIDPathParamByName(tenantIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		req := &dto.CreateTenantSSOConfig{}
		if err := parseAndValidateJSON(r.Body, req); err != nil {
			logger.Error("failed to parse request body", "error", err)
			writeError(w, r, err)
			return
		}

		resp, serr := tenantService.CreateSSOConfiguration(ctx, tenantID, req)
		if serr != nil {
			logger.Error("service error", "error", serr)
			writeError(w, r, serr)
			return
		}

		writeJSONResponse(w, r, http.StatusCreated, resp, "CreateSSOConfiguration", nil)
	})
}

func UpdateSSOConfiguration(tenantService *service.TenantService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		tenantID, err := getAndValidateUUIDPathParamByName(tenantIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}
		ssoName, err := getAndValidateStringPathParamByName("sso_name", r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		// Update the validator with custom validation for UpdateTenantSSOConfig
		// Because the validator is a singleton, we need to ensure that the custom validation is only used for this request
		internal.GetValidate().RegisterStructValidation(dto.CustomUpdateTenantSSOConfigValidator, dto.UpdateTenantSSOConfig{})

		req := &dto.UpdateTenantSSOConfig{}
		if err := parseAndValidateJSON(r.Body, req); err != nil {
			logger.Error("failed to parse request body", "error", err)
			writeError(w, r, err)
			return
		}

		resp, serr := tenantService.UpdateSSOConfiguration(ctx, tenantID, ssoName, req)
		if serr != nil {
			logger.Error("service error", "error", serr)
			writeError(w, r, serr)
			return
		}

		writeJSONResponse(w, r, http.StatusOK, resp, "UpdateSSOConfiguration", nil)
	})
}

func DeleteSSOConfiguration(tenantService *service.TenantService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		tenantID, err := getAndValidateUUIDPathParamByName(tenantIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}
		ssoName, err := getAndValidateStringPathParamByName("sso_name", r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		serr := tenantService.DeleteSSOConfiguration(ctx, tenantID, ssoName)
		writeNoContentResponse(w, r, "DeleteSSOConfiguration", serr)
	})
}

func SendUsageDataReport(tenantService *service.TenantService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		tenantID, err := getAndValidateUUIDPathParamByName(tenantIDPathParam, r)
		if err != nil {
			logger.Error("failed to parse path parameters", "error", err)
			writeError(w, r, err)
			return
		}

		var req dto.UsageDataRequest
		if err := parseAndValidateJSON(r.Body, &req); err != nil {
			logger.Error("failed to parse request body", "error", err)
			writeError(w, r, err)
			return
		}

		serr := tenantService.SendUsageDataReport(ctx, tenantID, &req)
		writeNoContentResponse(w, r, "SendUsageDataReport", serr)
	})
}
