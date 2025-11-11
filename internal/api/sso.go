package api

import (
	"io"
	"net/http"

	"github.com/google/uuid"

	"iqnect.ai/api/internal/constants"
	"iqnect.ai/api/internal/service/dto"

	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/service"
)

func RedeemJWT(ssoService *service.SSOService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)
		origin, err := getOrigin(r)
		if err != nil {
			logger.Error("error getting origin", "error", err.Error())
			writeError(w, r, err)
			return
		}

		resp, serr := ssoService.SSORedeem(ctx, &dto.SSORedeemRequest{
			AuthorizationHeader: r.Header.Get(constants.HeaderAuthorization),
			Origin:              origin,
		})
		writeJSONResponse(w, r, http.StatusOK, resp, "RedeemJWT", serr)
	})
}

func Logout(ssoService *service.SSOService) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		slo := false
		sloParam := r.URL.Query().Get("slo")
		if sloParam == "true" {
			slo = true
		}
		serr := ssoService.Logout(ctx, r.Header.Get(constants.HeaderAuthorization), slo)
		writeNoContentResponse(w, r, "Logout", serr)
	})
}

func SSOEntitled(ssoService *service.SSOService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		// Get the origin from the request header, or use the referer if it's not set
		origin, err := getOrigin(r)
		if err != nil {
			logger.Error("error getting origin", "error", err.Error())
			writeError(w, r, err)
			return
		}

		// Parse the request body and validate it. Stop if there are any errors.
		req := &dto.SSOEntitledRequest{}
		if err := parseAndValidateJSON(r.Body, req); err != nil {
			logger.Error("error parsing SSOEntitledRequest", "error", err.Error())
			writeError(w, r, err)
			return
		}
		req.Origin = origin

		allowed, serr := ssoService.SSOEntitled(r.Context(), req)
		if serr != nil {
			logger.Error("error checking entitlement", "error", serr.Error())
			writeError(w, r, serr)
			return
		}

		if !allowed {
			logger.Info("user is not entitled", "req", req)
			writeError(w, r, dto.Error403Forbidden("user is not entitled"))
			return
		} else {
			logger.Info("user is entitled", "req", req)
		}

		// simple no content response
		w.WriteHeader(http.StatusNoContent)
	})
}

func SSOLogin(ssoService *service.SSOService, _ Endpoint) http.Handler {
	type ssoLoginRequest struct {
		RedirectURL  string     `json:"redirect_url" validate:"required,url"`
		EmailAddress string     `json:"email_address,omitempty" validate:"omitempty,email"`
		TenantID     *uuid.UUID `json:"tenant_id,omitempty" validate:"omitempty,uuid"`
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)
		requestID := internal.GetRequestIDFromContext(r.Context())

		// Get the origin from the request header, or use the referer if it's not set
		origin, err := getOrigin(r)
		if err != nil {
			logger.Error("error getting origin", "error", err.Error())
			writeError(w, r, err)
			return
		}

		// Parse the request body and validate it. Stop if there are any errors.
		body := &ssoLoginRequest{}
		if err := parseAndValidateJSON(r.Body, body); err != nil {
			logger.Error("error parsing ssoLoginRequest", "error", err.Error())
			writeError(w, r, err)
			return
		}

		// Create the request to send to the service
		ssoCheckRequest := &dto.SSOLoginRequest{
			Origin:              origin,
			RequestID:           requestID,
			AuthorizationHeader: r.Header.Get(constants.HeaderAuthorization),
			RedirectURL:         body.RedirectURL,
			EmailAddress:        body.EmailAddress,
			TenantID:            body.TenantID,
		}

		resp, serr := ssoService.SSOLogin(r.Context(), ssoCheckRequest)

		if serr != nil {
			writeError(w, r, serr)
			return
		}
		// If the response is nil, the user is already logged in, so we don't need to do anything
		if resp == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		writeJSONResponse(w, r, http.StatusOK, resp, "SSOLogin", nil)
	})
}

func OIDCCallback(ssoService *service.SSOService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := &dto.SSOOIDCCallbackRequest{
			Parameters: paramsToMap(r), // validation will happen within the service
			UserAgent:  r.UserAgent(),
		}

		resp, serr := ssoService.OIDCCallback(r.Context(), request)
		if serr != nil {
			writeError(w, r, serr)
			return
		}

		// Note that the redirect URL is already validated, so we are not facing the risk of open redirect
		http.Redirect(w, r, resp.RedirectURL, http.StatusFound)
	})
}

func SAMLCallback(ssoService *service.SSOService, _ Endpoint) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		logger := internal.GetLoggerFromContext(ctx)

		// Read the body
		bodyBytes, err := io.ReadAll(r.Body)
		if err != nil {
			logger.Error("error parsing body", "error", err.Error())
			writeError(w, r, dto.Error400BadRequest(dto.ErrorAuthType, "error parsing body"))
			return
		}

		request := &dto.SSOSAMLCallbackRequest{
			Body:      string(bodyBytes),
			UserAgent: r.UserAgent(),
		}

		response, serr := ssoService.SAMLCallback(r.Context(), request)
		if serr != nil {
			logger.Error("error in saml callback", "error", serr.Error())
			writeError(w, r, serr)
			return
		}

		// Note that the redirect URL is already validated, so we are not facing the risk of open redirect
		http.Redirect(w, r, response.RedirectURL, http.StatusFound)
	})
}
