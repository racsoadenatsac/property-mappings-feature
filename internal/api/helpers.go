package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"github.com/go-chi/chi/v5"
	"iqnect.ai/api/internal/constants"
	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/service/dto"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/storage"
)

// NotFound is a handler that returns a 404 Not Found response.
func NotFound(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logger := internal.GetLoggerFromContext(ctx)
	logger.Warn("not found", "path", r.URL.Path)
	writeError(w, r, dto.Error404NotFound("Page Not Found"))
}

// RecovererWith is a custom recoverer that logs the panic and returns a 500 error to the client.
func RecovererWith(jsonMode bool) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		fn := func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				logger := internal.GetLoggerFromContext(r.Context())
				if rvr := recover(); rvr != nil {
					if rvr == http.ErrAbortHandler {
						// we don't recover http.ErrAbortHandler so the response
						// to the client is aborted, this should not be logged
						panic(rvr)
					}

					if jsonMode {
						stacktrace := string(debug.Stack())
						logger = logger.With(
							slog.Attr{
								Key:   "stacktrace",
								Value: slog.StringValue(stacktrace)},
							slog.Attr{
								Key:   "panic",
								Value: slog.StringValue(fmt.Sprintf("%+v", rvr)),
							})

						logger.Error("panic")
					} else {
						middleware.PrintPrettyStack(rvr)
					}

					if r.Header.Get("Connection") != "Upgrade" {
						writeError(w, r, dto.Error500InternalServerError(dto.ErrorEmptyType, ""))
					}
				}
			}()

			next.ServeHTTP(w, r)
		}

		return http.HandlerFunc(fn)
	}
}

// PermanentRedirectTemplate is a middleware that redirects the request to a new URL based on a template.
// The template can contain placeholders in the form of {key} which will be replaced with the corresponding URL parameter values.
func PermanentRedirectTemplate(templateURL string) http.HandlerFunc {
	re := regexp.MustCompile("{[^{}]*}")
	return func(w http.ResponseWriter, r *http.Request) {
		newPath := re.ReplaceAllStringFunc(templateURL, func(s string) string {
			key := s[1 : len(s)-1]
			value, err := url.QueryUnescape(chi.URLParam(r, key))
			if err != nil {
				ctx := r.Context()
				logger := internal.GetLoggerFromContext(ctx)
				logger.Error("error unescaping URL parameter", "templateURL", templateURL, "key", key, "error", err.Error())
				return ""
			}
			return value
		})

		// Preserve original query parameters
		query := r.URL.RawQuery
		if query != "" {
			newPath = newPath + "?" + query
		}

		http.Redirect(w, r, newPath, http.StatusMovedPermanently)
	}
}

type envelope map[string]any

// StoredRequest is used to submit requests that may be too large
// to be handled
type storedRequest struct {
	SystemID         uuid.UUID `json:"system_id" validate:"required,uuid4"`
	StorageReference string    `json:"payload_storage_reference" validate:"required"`
}

func isArrayOrSlice(input any) bool {
	kind := reflect.TypeOf(input).Kind()
	return kind == reflect.Array || kind == reflect.Slice
}

// getValidatedPayload will first try to see if this is a stored request, if so it will fetch it and
// validate it else it will parse and validate as is
func getValidatedPayload(logger *slog.Logger, storage storage.Storage, r *http.Request, req any) dto.ProblemError {

	// we need to read the payload twice so we pull it into memory and
	// pass it as a stream to the existing handlers
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return dto.Error400BadRequest(dto.ErrorParserType, "error reading body")
	}

	// first determine if this is using a payload request
	sr := &storedRequest{}
	// we're only checking if we didn't get an error which means this is a valid
	// request for something in storage
	if err := parseAndValidateJSON(io.NopCloser(bytes.NewReader(body)), sr); err == nil {
		// we need to get the request from storage
		data, err := storage.FetchAndRemoveFromStorage(sr.StorageReference)
		if err != nil {
			if data != nil {
				// this error was just on removal, don't return
				logger.Error("failed to remove payload from storage", "error", err.Error(), "stored_request", sr)
			} else {
				logger.Error("failed to retrieve payload from storage", "error", err.Error(), "stored_request", sr)
				return dto.Error500InternalServerError(dto.ErrorUpstreamType, "failed to retrieve payload from storage")
			}
		}

		err = json.Unmarshal(data, req)
		if err != nil {
			logger.Error("unable to unmarshal payload", "error", err.Error(), "stored_request", sr)
			return dto.Error500InternalServerError(dto.ErrorParserType, "error parsing payload data", err)
		}

		// validate
		serr := validateStruct(req)

		if serr != nil {
			logger.Error("error validating struct", "error", serr.Error())
			return serr
		}

	} else {
		// we load the request in as it was passed
		if err := parseAndValidateJSON(io.NopCloser(bytes.NewReader(body)), req); err != nil {
			logger.Error("error parsing analysis request", "error", err.Error())
			return err
		}
	}

	return nil
}

// writeJSON writes the data to the response writer as JSON.
// If the data is an array, it will be wrapped in a map with the key "data".
func writeJSON(w http.ResponseWriter, status int, data any, headers http.Header) error {
	// If the data is an array (or slice) then we wrap it in a map with the key "data".
	if isArrayOrSlice(data) {
		data = envelope{"data": data}
	}
	// Encode the data to JSON, returning the error if there was one.
	js, err := json.Marshal(data)
	if err != nil {
		return err
	}
	// Append a newline to make it easier to view in terminal applications.
	js = append(js, '\n')
	// Add the "Content-Type: application/json" header.
	// Note that if Content-Type is also in the headers map it will be overwritten.
	w.Header().Set("Content-Type", "application/json")
	// At this point, we know that we won't encounter any more errors before writing the
	// response, so it's safe to add any headers that we want to include. We loop
	// through the header map and add each header to the http.ResponseWriter header map.
	// Note that it's OK if the provided header map is nil. Go doesn't throw an error
	// if you try to range over (or generally, read from) a nil map.
	for key, value := range headers {
		w.Header()[key] = value
	}
	w.WriteHeader(status)
	_, err = w.Write(js)
	if err != nil {
		return err
	}
	return nil
}

func parseAndValidateJSON(body io.ReadCloser, dst any) dto.ProblemError {
	err := json.NewDecoder(body).Decode(dst)
	if err != nil {
		var syntaxError *json.SyntaxError
		var unmarshalTypeError *json.UnmarshalTypeError
		var invalidUnmarshalError *json.InvalidUnmarshalError
		switch {
		// Use the errors.As() function to check whether the error has the type
		// *json.SyntaxError. If it does, then return a plain-english error message
		// which includes the location of the problem.
		case errors.As(err, &syntaxError):
			return dto.Error400BadRequest(dto.ErrorValidationType, fmt.Sprintf("body contains badly-formed JSON (at character %d)", syntaxError.Offset), err)
		// In some circumstances Decode() may also return an io.ErrUnexpectedEOF error
		// for syntax errors in the JSON. So we check for this using errors.Is() and
		// return a generic error message. There is an open issue regarding this at
		// https://github.com/golang/go/issues/25956.
		case errors.Is(err, io.ErrUnexpectedEOF):
			return dto.Error400BadRequest(dto.ErrorValidationType, "body contains badly-formed JSON", err)
		// Likewise, catch any *json.UnmarshalTypeError errors. These occur when the
		// JSON value is the wrong type for the target destination. If the error relates
		// to a specific field, then we include that in our error message to make it
		// easier for the client to debug.
		case errors.As(err, &unmarshalTypeError):
			if unmarshalTypeError.Field != "" {
				return dto.Error400BadRequest(dto.ErrorValidationType, fmt.Sprintf("body contains incorrect JSON type for field %q", unmarshalTypeError.Field), err)
			}
			return dto.Error400BadRequest(dto.ErrorValidationType, fmt.Sprintf("body contains incorrect JSON type (at character %d)", unmarshalTypeError.Offset), err)
		// An io.EOF error will be returned by Decode() if the request body is empty. We
		// check for this with errors.Is() and return a plain-english error message
		// instead.
		case errors.Is(err, io.EOF):
			return dto.Error400BadRequest(dto.ErrorValidationType, "body must not be empty", err)
		// A json.InvalidUnmarshalError error will be returned if we pass something
		// that is not a non-nil pointer to Decode(). We catch this and panic,
		// rather than returning an error to our handler.
		case errors.As(err, &invalidUnmarshalError):
			panic(err)
		// For anything else, return the error message as-is.
		default:
			return dto.Error400BadRequest(dto.ErrorValidationType, "body must be a JSON object", err)
		}
	}
	// Only do the validation if dst is a struct or a pointer to a struct
	dstType := reflect.TypeOf(dst)
	if dstType.Kind() == reflect.Ptr {
		dstType = dstType.Elem()
	}
	if dstType.Kind() != reflect.Struct {
		return nil
	}
	// Validate the request body using the validator package.
	return validateStruct(dst)
}

func validateStruct(dst any) dto.ProblemError {
	err := internal.GetValidate().Struct(dst)
	if err != nil {
		// Check if the error is a validation error
		var invalidValidationError *validator.InvalidValidationError
		if errors.As(err, &invalidValidationError) {
			return dto.Error422UnprocessableEntity("invalid request body", err)
		}
		return dto.Error422UnprocessableEntity("invalid request body", err)
	}
	return nil
}

func paramsToMap(r *http.Request) map[string]string {
	params := make(map[string]string)

	queryParams := r.URL.Query()
	for k, v := range queryParams {
		if len(v) > 0 {
			params[k] = v[0] // we only use the first value
		}
	}
	return params
}

// writeError writes an error response with the given context, using the
// configured error type and with the given status code and message.
func writeError(w http.ResponseWriter, r *http.Request, err dto.ProblemError) {
	// Add the request ID to the error model if it's not already set.
	err.SetRequestID(internal.GetRequestIDFromContext(r.Context()))

	headers := http.Header{}
	// If the error model has a content type set, use it.
	headers.Set("Content-Type", err.ContentType())
	e := writeJSON(w, err.GetStatus(), err, headers)
	if e != nil {
		log := internal.GetLoggerFromContext(r.Context())
		log.Error("failed to write error response", "error", e)
	}
}

// getClientIP returns the client IP address from the request, reading it from the X-Forwarded-For header if set.
func getClientIP(r *http.Request) net.IP {
	clientIP := r.Header.Get("X-Forwarded-For")
	if clientIP == "" {
		// Fall back to RemoteAddr if the header is not set
		clientIP = r.RemoteAddr
	}

	// check to see if it may contain a port
	if strings.Contains(clientIP, ":") {
		// SplitHostPort will return an error if there's no port (could be ipv6)
		// if it does return an error we just pass through and use the original
		// clientIP if no error we return the ip portion
		ip, _, err := net.SplitHostPort(clientIP)
		if err == nil {
			clientIP = ip
		}
	}
	parsedIP := net.ParseIP(clientIP)
	if parsedIP != nil {
		return parsedIP
	}

	return net.IPv6zero
}

// getOrigin returns the origin of the request, either from the Origin header or the Referer header.
// If the origin is not a valid URL, an error is returned.
// The origin is returned as a string in the format "scheme://host:port", stripped of any path.
func getOrigin(r *http.Request) (string, dto.ProblemError) {
	origin := r.Header.Get(constants.HeaderOrigin)
	if origin == "" {
		origin = r.Header.Get(constants.HeaderReferer)
	}
	if origin == "" {
		return "", dto.Error403Forbidden("missing Origin or Refer header")
	}
	parsedURL, err := url.Parse(origin)
	if err != nil {
		return "", dto.Error403Forbidden("invalid Origin/Refer header", err)
	}
	// strip the path from the origin
	origin = fmt.Sprintf("%s://%s", parsedURL.Scheme, parsedURL.Host)

	v := internal.GetValidate()
	// Validate the origin header that it's a valid URL
	err = v.Var(origin, "origin_url")
	if err != nil {
		return "", dto.Error403Forbidden("invalid Origin/Refer header", err)
	}

	return origin, nil
}

func getAndValidateUUIDPathParamByName(paramName string, r *http.Request) (uuid.UUID, dto.ProblemError) {
	param := chi.URLParam(r, paramName)
	if param == "" {
		return uuid.Nil, dto.Error400BadRequest(dto.ErrorValidationType, fmt.Sprintf("missing path parameter '%s'", paramName))
	}

	uuidParam, err := uuid.Parse(param)
	if err != nil {
		return uuid.Nil, dto.Error400BadRequest(dto.ErrorValidationType, fmt.Sprintf("invalid path parameter '%s'", paramName), err)
	}

	return uuidParam, nil
}

func getAndResolveUserPathParamByName(paramName string, r *http.Request) (uuid.UUID, dto.ProblemError) {
	param := chi.URLParam(r, paramName)
	if param == "" {
		return uuid.Nil, dto.Error400BadRequest(dto.ErrorValidationType, fmt.Sprintf("missing path parameter '%s'", paramName))
	}

	if param == "me" {
		principal := internal.GetPrincipalFromContext(r.Context())
		if principal.IsAnonymous() {
			return uuid.Nil, dto.Error401Unauthorized("anonymous user cannot use 'me'")
		}
		return principal.UserID, nil
	}

	uuidParam, err := uuid.Parse(param)
	if err != nil {
		return uuid.Nil, dto.Error400BadRequest(dto.ErrorValidationType, fmt.Sprintf("invalid path parameter '%s'", paramName), err)
	}

	return uuidParam, nil
}

func getAndValidateStringPathParamByName(paramName string, r *http.Request) (string, dto.ProblemError) {
	param := chi.URLParam(r, paramName)
	if param == "" {
		return "", dto.Error400BadRequest(dto.ErrorValidationType, fmt.Sprintf("missing path parameter '%s'", paramName))
	}

	return param, nil
}

func getAndValidateIntPathParamByName(paramName string, defaultValue int, r *http.Request) (int, dto.ProblemError) {
	param := chi.URLParam(r, paramName)
	if param == "" {
		return defaultValue, nil
	}
	intParam, err := strconv.Atoi(param)
	if err != nil {
		return defaultValue, dto.Error400BadRequest(dto.ErrorValidationType, fmt.Sprintf("invalid path parameter '%s'", paramName), err)
	}

	return intParam, nil
}

func getAndValidateTimestampURLParamByName(paramName string, r *http.Request) (*time.Time, dto.ProblemError) {
	param := r.URL.Query().Get(paramName)
	if param == "" {
		return nil, dto.Error400BadRequest(dto.ErrorValidationType, fmt.Sprintf("missing path parameter '%s'", paramName))
	}

	timestamp, err := time.Parse(time.RFC3339, r.URL.Query().Get(paramName))
	if err != nil {
		return nil, dto.Error400BadRequest(dto.ErrorValidationType, fmt.Sprintf("invalid path parameter '%s'", paramName), err)
	}

	return &timestamp, nil
}

// Retrieves a UUID query parameter by name from the request.
// If the parameter is not present, it returns uuid.Nil.
func getAndParseUUIDQueryParamByName(paramName string, r *http.Request) (uuid.UUID, dto.ProblemError) {
	param := r.URL.Query().Get(paramName)
	if param == "" {
		return uuid.Nil, nil
	}

	uuidParam, err := uuid.Parse(param)
	if err != nil {
		return uuid.Nil, dto.Error400BadRequest(dto.ErrorValidationType, fmt.Sprintf("invalid query parameter '%s'", paramName), err)
	}

	return uuidParam, nil
}

// writeNoContentResponse handles the common pattern for delete operations that return 204 No Content
func writeNoContentResponse(w http.ResponseWriter, r *http.Request, operation string, serviceErr dto.ProblemError) {
	logger := internal.GetLoggerFromContext(r.Context())

	// If there's a service error, write it instead of no content
	if serviceErr != nil {
		logger.Error("service error", "operation", operation, "error", serviceErr)
		writeError(w, r, serviceErr)
		return
	}

	// Write the successful no content response
	w.WriteHeader(http.StatusNoContent)
}

// writeJSONResponse handles the common pattern of writing JSON response with error handling
// If serviceErr is provided, it writes the error response instead of the data
func writeJSONResponse(w http.ResponseWriter, r *http.Request, statusCode int, data interface{}, operation string, serviceErr dto.ProblemError) {
	logger := internal.GetLoggerFromContext(r.Context())

	// If there's a service error, write it instead of the data
	if serviceErr != nil {
		logger.Error("service error", "error", serviceErr)
		writeError(w, r, serviceErr)
		return
	}

	// Write the successful response
	if err := writeJSON(w, statusCode, data, nil); err != nil {
		logger.Error("error writing "+operation+" response", "error", err.Error())
		writeError(w, r, dto.Error500InternalServerError(dto.ErrorMarshalType, "failed to marshal response", err))
	}
}

// parseQueryWithDefault handles the common pattern of parsing query parameter with default
func parseQueryWithDefault(r *http.Request) (*model.Query, dto.ProblemError) {
	validate := internal.GetValidate()

	var query model.Query
	hasQuery := r.URL.Query().Get("query") != ""
	if hasQuery {
		err := json.Unmarshal([]byte(r.URL.Query().Get("query")), &query)
		if err != nil {
			return nil, dto.Error400BadRequest(dto.ErrorValidationType, "invalid query parameter", err)
		}
		if err := validate.Struct(query); err != nil {
			return nil, dto.Error400BadRequest(dto.ErrorValidationType, "invalid query parameter", err)
		}
	} else {
		query = *model.NewQuery(model.NewGroupFilter("AND", []model.QueryFilter{}), []model.SortOption{}, 0, 0)
	}
	return &query, nil
}

// hasPreferToken returns true if *any* Prefer header line contains the token.
func hasPreferToken(headers []string, token string) bool {
	for _, h := range headers {
		if preferHasToken(h, token) {
			return true
		}
	}
	return false
}

// preferHasToken parses one Prefer header line for “token” or “token=value”.
func preferHasToken(header, token string) bool {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if strings.EqualFold(part, token) ||
			strings.HasPrefix(strings.ToLower(part), token+"=") {
			return true
		}
	}
	return false
}
