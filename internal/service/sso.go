package service

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"iqnect.ai/api/internal/authz"
	"iqnect.ai/api/internal/constants"
	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/service/dto"

	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/crypto"
	"iqnect.ai/api/internal/repository"

	"github.com/crewjam/saml"
	"github.com/crewjam/saml/samlsp"
	"github.com/google/uuid"

	"golang.org/x/oauth2"
)

type SSOService struct {
	rootDomain      *url.URL
	samlRedirectURL *url.URL
	oidcRedirectURL *url.URL

	httpClient *http.Client

	encryptor crypto.Encryptor
	jwt       crypto.JWTService

	repo repository.EntitiesRepository
}

func NewSSOService(rootDomain *url.URL, httpClient *http.Client, encryptor crypto.Encryptor, jwt crypto.JWTService, repo repository.EntitiesRepository) *SSOService {
	return &SSOService{
		rootDomain:      rootDomain,
		samlRedirectURL: rootDomain.JoinPath("sso", "callback", "saml"),
		oidcRedirectURL: rootDomain.JoinPath("sso", "callback", "oidc"),
		httpClient:      httpClient,
		encryptor:       encryptor,
		jwt:             jwt,
		repo:            repo,
	}
}

func (s *SSOService) SSOEntitled(ctx context.Context, request *dto.SSOEntitledRequest) (bool, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "SSOEntitled")

	if _, err := url.ParseRequestURI(request.Origin); err != nil {
		log.Error("invalid origin", "origin", request.Origin, "error", err.Error())
		return false, dto.Error400BadRequest(dto.ErrorAuthType, "Invalid request submitted")
	}

	// the user is not logged in at this point check to see if they're coming form a system we know
	system, err := s.repo.GetSystemForOrigin(ctx, request.Origin)
	if err != nil {
		log.Error("failed to get system from db based on origin", "error", err.Error(), "origin", request.Origin)
		return false, dto.Error403Forbidden("not authorized")
	}

	// Now get the tenant and check if auto create users is enabled.
	tenant, err := s.repo.GetTenant(ctx, system.TenantID)
	if err != nil {
		log.Error("failed to get tenant from db", "error", err.Error(), "tenant_id", system.TenantID)
		return false, dto.Error500AuthInternalServerError()
	}

	// If the tenant is active and auto create users is enabled, the user is entitled.
	// Note that they will still receive an error later after login if since they won't be part of the system user group.
	// TODO: Figure out a way to specify that a non-existing user should be added in the system user group.
	// One way we could check it is to check if the Everyone group has login permission into the system
	// That way, when nested groups would be added, and Everyone is in the system group, it would inherit the permissions from it.
	// That remains an exercise for when nested permissions are added.
	if tenant.State == model.TenantStateActive && tenant.AutoCreateUsers {
		return true, nil
	} else {
		// Check if the user exists with the sso id or email matching the system user id.
		user, err := s.repo.GetUserForTenantWithEmailOrSSO(ctx, system.TenantID, request.SystemUserID, request.EmailAddress)
		if err != nil {
			if errors.Is(err, repository.ErrNotExist) {
				log.Debug("user not found", "tenant_id", system.TenantID, "sso_id", request.SystemUserID)
				return false, nil
			}
			log.Error("failed to get user from db", "error", err.Error(), "tenant_id", system.TenantID, "sso_id", request.SystemUserID)
			return false, dto.Error500AuthInternalServerError()
		} else if !user.Enabled() {
			// If the user is not enabled, we don't want to allow them to log in.
			return false, nil
		} else {
			// Finally this means that the user is enabled. Just check if they have the login permission on this system
			repo, err := s.repo.GetAllActionsForUser(ctx, user.ID)
			if err != nil {
				log.Error("failed to get user actions", "error", err.Error())
				return false, dto.Error500AuthInternalServerError()
			}
			principal := dto.NewPrincipal(user.ID, user.TenantID, system.ID, repo)
			if err := principal.AssertCanDoAction(authz.SystemLogin, authz.Entity{
				ID:       system.ID.String(),
				Type:     authz.SystemEntity,
				TenantID: user.TenantID,
			}, log); err != nil {
				log.Info("User is not authorized to login from that system", "error", err.Error())
				return false, dto.Error403Forbidden("User not authorized to log in")
			}
			return true, nil
		}
	}
}

func (s *SSOService) SSOLogin(ctx context.Context, request *dto.SSOLoginRequest) (*dto.SSOLoginResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "SSOLogin")

	if _, err := url.ParseRequestURI(request.Origin); err != nil {
		log.Error("invalid origin", "origin", request.Origin, "error", err.Error())
		return nil, dto.Error400BadRequest(dto.ErrorAuthType, "Invalid request submitted")
	}

	// The user may already be logged in, check to see if they have a valid JWT.
	existingUserJWTID := s.getAuthHeaderActiveUserJWT(ctx, request.AuthorizationHeader)
	if existingUserJWTID != "" {
		return nil, nil
	}

	// the user is not logged in at this point check to see if they're coming form a system we know
	system, err := s.repo.GetSystemForOrigin(ctx, request.Origin)
	if err != nil {
		log.Error("failed to get system from db based on origin", "error", err.Error(), "origin", request.Origin)
		return nil, dto.Error500AuthInternalServerError()
	}

	// check to make sure the user isn't trying to redirect somewhere but our "approved" origin
	if !system.IsAllowedOrigin(request.RedirectURL) {
		log.Error("redirect url does not start with received origin", "origins", system.AllowedOrigins, "redirect_url", request.RedirectURL)
		return nil, dto.Error400BadRequest(dto.ErrorAuthType, "Invalid request submitted")
	}

	targetTenantID := system.TenantID
	if system.Software == model.SupportedSystemIQNECTFrontend && request.EmailAddress != "" {
		email := strings.TrimSpace(request.EmailAddress)

		domain, serr := extractDomainFromEmail(email)
		if serr != nil {
			log.Warn("invalid email address for IQNECT frontend login", "email", email, "error", serr.Error())
			return nil, serr
		}

		tenants, err := s.repo.GetTenantsForSSOEmailDomain(ctx, domain)
		if err != nil {
			log.Error("failed to fetch tenants for email domain", "domain", domain, "error", err)
			return nil, dto.Error500AuthInternalServerError()
		}
		if len(tenants) == 0 {
			log.Warn("no tenants found for email domain", "domain", domain)
			return nil, dto.Error404NotFound("No tenants configured for the provided email domain")
		}

		if request.TenantID != nil {
			found := false
			for _, tenant := range tenants {
				if tenant.ID == *request.TenantID {
					targetTenantID = tenant.ID
					found = true
					break
				}
			}
			if !found {
				log.Warn("tenant id not associated with email domain", "tenant_id", request.TenantID.String(), "domain", domain)
				return nil, dto.Error404NotFound("Tenant not found for the provided email domain")
			}
		} else if len(tenants) == 1 {
			targetTenantID = tenants[0].ID
		} else {
			log.Info("multiple tenants found for email domain", "domain", domain, "count", len(tenants))
			options := make([]dto.SSOTenantOption, len(tenants))
			for i := range tenants {
				options[i] = dto.SSOTenantOption{
					ID:   tenants[i].ID,
					Name: tenants[i].Name,
					Logo: tenants[i].Logo,
				}
			}
			return &dto.SSOLoginResponse{Tenants: options}, nil
		}
	}

	// system is valid, user needs to log in check in order SAML then OIDC
	activeSSO, err := s.repo.GetActiveSSOConfiguration(ctx, targetTenantID)
	if err != nil {
		log.Error("no sso configuration found", "tenant_id", targetTenantID, "error", err.Error())
		return nil, dto.Error500AuthInternalServerError()
	}

	ssoCfg, err := activeSSO.GetConfig()
	if err != nil {
		log.Error("error getting sso config", "tenant_id", targetTenantID, "error", err.Error())
		return nil, dto.Error500AuthInternalServerError()
	}
	err = ssoCfg.Decrypt(ctx, s.encryptor)
	if err != nil {
		log.Error("failed to decrypt sso config", "error", err.Error(), "tenant_id", targetTenantID)
		return nil, dto.Error500AuthInternalServerError()
	}

	response := &dto.SSOLoginResponse{}
	redirectState := model.RedirectState{
		TenantID:    targetTenantID,
		SystemID:    system.ID,
		RequestID:   request.RequestID,
		RedirectURL: request.RedirectURL,
	}

	switch sso := ssoCfg.(type) {
	case *model.TenantSAMLConfig:
		// If the entity ID is set in the config, use it, otherwise use the root domain.
		if sso.EntityID == "" {
			sso.EntityID = s.rootDomain.String()
		}
		var idpMetadata *saml.EntityDescriptor
		if sso.IDPMetadata == nil {
			// Treat nil the same as parse error: try to fetch from URL
			err = errors.New("IDPMetadata is nil")
		} else {
			idpMetadata, err = samlsp.ParseMetadata([]byte(*sso.IDPMetadata))
		}
		if err != nil || idpMetadata == nil || time.Now().After(idpMetadata.ValidUntil) {
			idpMetadataURL, err := url.Parse(sso.IDPMetadataURL)
			if err != nil {
				log.Error(
					"invalid saml idp metadata url",
					"tenant_id", system.TenantID,
					"idp_metadata_url", sso.IDPMetadataURL,
					"error", err.Error(),
				)
				return nil, dto.Error500AuthInternalServerError()
			}

			idpMetadata, err = samlsp.FetchMetadata(ctx, s.httpClient, *idpMetadataURL)
			if err != nil {
				log.Error(
					"failed to fetch idp saml metadata",
					"tenant_id", system.TenantID,
					"idp_metadata_url", sso.IDPMetadataURL,
					"error", err.Error(),
				)
				return nil, dto.Error500AuthInternalServerError()
			}
		}

		if len(idpMetadata.IDPSSODescriptors) == 0 {
			log.Error("no idp sso descriptors found in idp metadata", "tenant_id", system.TenantID)
			return nil, dto.Error500AuthInternalServerError()
		}

		var loginUrl string
		for _, i := range idpMetadata.IDPSSODescriptors[0].SingleSignOnServices {
			if i.Binding == sso.RedirectBinding {
				loginUrl = i.Location
			}
		}
		if loginUrl == "" {
			log.Error("unable to find saml sign on url", "tenant_id", system.TenantID)
			return nil, dto.Error500AuthInternalServerError()
		}

		block, rest := pem.Decode([]byte(sso.SPPrivateKey))
		if block == nil {
			log.Error("failed to decode sp private key, invalid PEM format for private key", "tenant_id", system.TenantID)
			return nil, dto.Error500AuthInternalServerError()
		}
		if len(rest) > 0 {
			log.Error("failed to decode sp private key, unexpected data after private key", "tenant_id", system.TenantID)
			return nil, dto.Error500AuthInternalServerError()
		}

		privateKey, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			log.Error("failed to parse sp private key", "error", err.Error(), "tenant_id", system.TenantID)
			return nil, dto.Error500AuthInternalServerError()
		}

		certPem, certRest := pem.Decode([]byte(sso.SPCertificate))
		if certPem == nil {
			log.Error("failed to decode sp certificate, invalid PEM format for certificate", "tenant_id", system.TenantID)
			return nil, dto.Error500AuthInternalServerError()
		}
		if len(certRest) > 0 {
			log.Error("failed to decode sp certificate, unexpected data after certificate", "tenant_id", system.TenantID)
			return nil, dto.Error500AuthInternalServerError()
		}

		certificate, err := x509.ParseCertificate(certPem.Bytes)
		if err != nil {
			log.Error("failed to parse sp certificate", "error", err.Error(), "tenant_id", system.TenantID)
			return nil, dto.Error500AuthInternalServerError()
		}

		rsaKey, ok := privateKey.(*rsa.PrivateKey)
		if !ok {
			log.Error("private key is not RSA", "type", fmt.Sprintf("%T", privateKey), "tenant_id", system.TenantID)
			return nil, dto.Error500AuthInternalServerError()
		}

		sp := &saml.ServiceProvider{
			EntityID:        sso.EntityID,
			IDPMetadata:     idpMetadata,
			AcsURL:          *s.samlRedirectURL,
			Key:             rsaKey,
			Certificate:     certificate,
			SignatureMethod: RSASHA256SignatureMethod,
		}
		redirectBinding := saml.HTTPPostBinding
		if sso.RedirectBinding == "HTTP-Redirect" {
			redirectBinding = saml.HTTPRedirectBinding
		}
		authRequest, err := sp.MakeAuthenticationRequest(loginUrl, redirectBinding, saml.HTTPPostBinding)
		if err != nil {
			log.Error("failed to make auth request", "error", err.Error())
			return nil, dto.Error500AuthInternalServerError()
		}
		redirectState.Verifier = authRequest.ID

		redirectStateBytes, err := json.Marshal(&redirectState)
		if err != nil {
			log.Error("failed to marshal redirect state to json", "error", err.Error())
			return nil, dto.Error500AuthInternalServerError()
		}
		encodedRedirectState := b64.EncodeToString(redirectStateBytes)

		redirectURL, err := authRequest.Redirect(encodedRedirectState, sp)
		if err != nil {
			log.Error("failed to generate redirect url", "error", err.Error())
			return nil, dto.Error500AuthInternalServerError()
		}
		response.RedirectURL = redirectURL.String()
	case *model.TenantOIDCConfig:
		oauth2Config := &oauth2.Config{
			ClientID:    sso.ClientID,
			RedirectURL: s.oidcRedirectURL.String(),
			Scopes:      sso.Scopes,
			Endpoint: oauth2.Endpoint{
				AuthURL:  sso.AuthURL,
				TokenURL: sso.TokenURL,
			},
		}

		redirectState.Verifier = oauth2.GenerateVerifier()
		redirectStateBytes, err := json.Marshal(&redirectState)
		if err != nil {
			log.Error("failed to marshal redirect state to json", "error", err.Error())
			return nil, dto.Error500AuthInternalServerError()
		}
		encodedRedirectState := b64.EncodeToString(redirectStateBytes)
		response.RedirectURL = oauth2Config.AuthCodeURL(encodedRedirectState, oauth2.S256ChallengeOption(redirectState.Verifier))
	}

	tempJWT, err := s.jwt.NewExpiresIn(ctx, temporaryJWTPayload(request.Origin, request.RequestID), 10*time.Minute)
	jwtId := tempJWT.GetID()
	if err != nil {
		log.Error("failed to generate temporary jwt", "error", err.Error())
		return nil, dto.Error500AuthInternalServerError()
	}
	// this allows us on the SSO callbacks generate the regular JWT and store it for the later /sso/vend call.
	redirectState.TemporaryJWTID = jwtId

	if err = s.repo.CreateVendableJWT(ctx, &model.VendableJWT{ID: jwtId}); err != nil {
		log.Error("error creating place holder vendable jwt", "error", err.Error())
		return nil, dto.Error500AuthInternalServerError()
	}

	if err = s.repo.CreateRedirectState(ctx, &redirectState); err != nil {
		log.Error("error saving redirect state", "error", err.Error())
		return nil, dto.Error500AuthInternalServerError()
	}

	response.TemporaryJWT = tempJWT.String()

	return response, nil

}

func extractDomainFromEmail(email string) (string, dto.ProblemError) {
	atIndex := strings.LastIndex(email, "@")
	if atIndex <= 0 || atIndex == len(email)-1 {
		return "", dto.Error422UnprocessableEntity("invalid email address")
	}

	domain := strings.TrimSpace(email[atIndex+1:])
	if domain == "" {
		return "", dto.Error422UnprocessableEntity("invalid email address")
	}

	return strings.ToLower(domain), nil
}

// getAuthHeaderActiveUserJWT checks to see if the user is already logged in, by checking the Authorization header and the active user table.
// Returns the JWT ID if the user is logged in, otherwise an empty string.
func (s *SSOService) getAuthHeaderActiveUserJWT(ctx context.Context, AuthorizationHeader string) string {
	log := internal.GetLoggerFromContext(ctx)

	jwtToCheck := ""
	if AuthorizationHeader == "" {
		log.Debug("no authorization header to check")
	} else {
		authHeaderParts := strings.Split(AuthorizationHeader, " ")
		if len(authHeaderParts) != 2 {
			log.Warn("authorization header invalid format")
		} else {
			jwtToCheck = authHeaderParts[1]
		}
	}

	if jwtToCheck != "" {
		jwt, err := s.jwt.ValidJWTString(jwtToCheck)
		if err != nil {
			// We're not aborting here, as this case is expected if the user is not logged in.
			log.Warn("invalid jwt", "error", err.Error())
		}

		// if the jwt is valid (cryptographically and hasn't expired), check to see if it's tied to an active session and the user is enabled.
		if jwt != nil {
			jwtId := jwt.GetID()
			user, err := s.repo.GetUserForActiveJWT(ctx, jwtId)
			if err != nil {
				log.Warn("couldn't get user for jwt", "error", err.Error())
			} else {
				if user.Enabled() {
					return jwtId
				}
			}
		}
	}
	return ""
}

func (s *SSOService) SSORedeem(ctx context.Context, request *dto.SSORedeemRequest) (*dto.SSORedeemResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "SSORedeem")

	if _, err := url.ParseRequestURI(request.Origin); err != nil {
		log.Error("invalid origin", "origin", request.Origin, "error", err.Error())
		return nil, dto.Error400BadRequest(dto.ErrorAuthType, "Invalid request submitted")
	}

	if request.AuthorizationHeader == "" {
		log.Error("missing auth header")
		return nil, dto.Error403Forbidden("Missing auth header")
	}

	authHeaderParts := strings.Split(request.AuthorizationHeader, " ")
	if len(authHeaderParts) != 2 {
		log.Error("invalid authorization header format")
		return nil, dto.Error403Forbidden("Invalid auth header")
	}

	jwt, err := s.jwt.ValidJWTString(authHeaderParts[1])
	if err != nil {
		log.Error("invalid jwt", "error", err.Error())
		return nil, dto.Error401Unauthorized("Invalid JWT")
	}

	// we have a valid temporary jwt vend the regular one.
	jwtID := jwt.GetID()
	regularJWT, err := s.repo.RedeemVendableJWT(ctx, jwtID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			log.Warn("temporary jwt has already been used")
			return nil, dto.Error403Forbidden("Could not process your request")
		}
		log.Error("db error pulling regular jwt", "error", err.Error())
		return nil, dto.Error500AuthInternalServerError()
	}

	if regularJWT.UserID == nil {
		log.Warn("vendable jwt has no user id associated, expected ", "jwtID", jwtID)
		return nil, dto.Error403Forbidden("user is not authorized")
	}
	// Now that we have the regular JWT, we can decrypt it and send it back to the user.
	ssoJWT, err := s.encryptor.Decrypt(ctx, *regularJWT.JWT)
	if err != nil {
		log.Warn("failed to decrypt regular jwt", "error", err.Error())
		return nil, dto.Error403Forbidden("user is not authorized")
	}
	// parse the jwt to get the expiration time
	ssoParsedJwt, err := s.jwt.ValidJWTString(ssoJWT)
	if err != nil {
		log.Warn("failed to parse regular jwt", "error", err.Error())
		return nil, dto.Error403Forbidden("user is not authorized")
	}

	// add to active users
	jwtExpiresOn, err := ssoParsedJwt.GetExpiration()
	if err != nil {
		log.Warn("failed to get expiration from jwt", "error", err.Error())
		return nil, dto.Error500AuthInternalServerError()
	}

	// update the table of active users, so the jwt can be invalidated if needed
	err = s.repo.CreateActiveJWT(ctx, ssoParsedJwt.GetID(), *regularJWT.UserID, jwtExpiresOn)
	// if the user is already logged in, we'll get a duplicate error, which is fine.
	if err != nil && !errors.Is(err, repository.ErrDuplicate) {
		log.Error("failed to create active jwt", "error", err.Error())
		return nil, dto.Error500AuthInternalServerError()
	}

	return &dto.SSORedeemResponse{JWT: ssoJWT}, nil
}

// AuthCheckJWT checks the JWT in the Authorization header and returns the user if the JWT is valid.
// The forcedTenantId is used to override the tenant ID in the JWT. This enables users to do actions on behalf of other tenants.
func (s *SSOService) AuthCheckJWT(ctx context.Context, strJWT string, forcedTenantId *uuid.UUID) (*dto.Principal, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)

	jwt, err := s.jwt.ValidJWTString(strJWT)
	if err != nil {
		log.Error("invalid jwt", "error", err.Error())
		return nil, dto.Error401Unauthorized("Invalid JWT")
	}

	user, err := s.repo.GetUserForActiveJWT(ctx, jwt.GetID())
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error401Unauthorized("Please authenticate")
		}
		log.Error("failed to get active user from db", "error", err.Error())
		return nil, dto.Error500AuthInternalServerError()
	}

	if user.Enabled() {
		// The user is enabled, now we need to get the actions they are authorized to perform.
		authActions, err := s.repo.GetAllActionsForUser(ctx, user.ID)
		if err != nil {
			return nil, dto.Error500AuthInternalServerError(err)
		}
		principal := dto.NewPrincipal(user.ID, user.TenantID, jwt.GetSystemID(), authActions)
		if forcedTenantId == nil || user.TenantID == *forcedTenantId {
			return principal, nil
		}
		// If the tenant ID in the JWT is different from the tenant ID in the request,
		// we need to check if the user is allowed to perform actions on behalf of the tenant.
		// Check if the user can perform read on the tenant. This would indicate that the user is allowed to act on behalf of the tenant.
		if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
			ID:       forcedTenantId.String(),
			Type:     authz.TenantEntity,
			TenantID: *forcedTenantId,
		}, log); err != nil {
			log.Info("user not authorized to perform actions on behalf of this tenant", "error", err.Error())
			return nil, dto.Error403Forbidden("Not authorized to perform actions on behalf of this tenant")
		} else {
			// Check if the tenant actually exists.
			_, err := s.repo.GetTenant(ctx, *forcedTenantId)
			if err != nil {
				if errors.Is(err, repository.ErrNotExist) {
					log.Info("tenant does not exist", "tenant_id", *forcedTenantId)
					return nil, dto.Error403Forbidden("Tenant not found")
				} else {
					log.Error("failed to get tenant", "error", err.Error())
					return nil, dto.Error500AuthInternalServerError()
				}
			}
			log.Info("user overriding tenant id", "user_id", principal.UserID, "tenant_id", *forcedTenantId)
			principal.TenantID = *forcedTenantId
			return principal, nil
		}

	}

	return nil, dto.Error403Forbidden("")
}

// Logout logs out the user by invalidating all active JWTs for the user.
// If slo is true, it will also logout the user from the IdP.
func (s *SSOService) Logout(ctx context.Context, authorizationHeader string, slo bool) dto.ProblemError {
	log := internal.GetLoggerFromContext(ctx, "function", "Logout")

	if slo {
		// for now, we don't support SLO, so just log a warning.
		log.Warn("slo not implemented")
		return dto.Error501NotImplemented("Single logout is not supported yet")
	}

	jwtID := s.getAuthHeaderActiveUserJWT(ctx, authorizationHeader)
	if jwtID == "" {
		log.Warn("no active user to logout")
		return dto.Error403Forbidden("Not logged in")
	}

	err := s.repo.DeleteActiveJWT(ctx, jwtID)
	if err != nil {
		log.Error("failed to invalidate active jwts", "error", err.Error())
		return dto.Error500AuthInternalServerError()
	}

	return nil
}

func userJWTPayload(user *model.User, systemId uuid.UUID) map[string]any {
	payload := map[string]any{
		crypto.JWTPayloadJWTIDKey:       uuid.NewString(),
		crypto.JWTPayloadTenantIdKey:    user.TenantID,
		crypto.JWTPayloadSubKey:         user.ID,
		crypto.JWTPayloadSystemIdKey:    systemId,
		crypto.JWTPayloadDisplayNameKey: user.DisplayName,
		crypto.JWTPayloadEmailKey:       user.Email,
	}
	return payload
}

func temporaryJWTPayload(origin string, requestId string) map[string]any {
	return map[string]any{crypto.JWTPayloadAudKey: origin, crypto.JWTPayloadJWTIDKey: uuid.NewString()}
}

// finishSSOCallback is called at the end of a sso login.
// It ensures that the user exists, is enabled, and has the correct metadata. If the user doesn't exist, it gets created.
// Finally, create the actual JWT for this user which can then be redeemed in a follow-up api call.
func (s *SSOService) finishSSOCallback(ctx context.Context, storedState *model.RedirectState, userAgent string, theirUser *model.User) (*dto.SSOCallbackResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "finishSSOCallback")

	theirUser.TenantID = storedState.TenantID
	theirUser.State = model.UserStateEnabled
	theirUser.ID = uuid.New()

	ourUser, err := s.repo.GetUserForTenantWithSSO(ctx, storedState.TenantID, theirUser.SSOID)
	if err != nil && errors.Is(err, repository.ErrNotExist) {
		// Get the tenant information to check if the user is allowed to log in.
		tenant, err := s.repo.GetTenant(ctx, storedState.TenantID)
		if err != nil {
			log.Error("failed to get tenant", "error", err.Error(), "tenant_id", storedState.TenantID)
			return nil, dto.Error500AuthInternalServerError()
		}
		if tenant.AutoCreateUsers {
			if err = s.repo.CreateUser(ctx, &model.UserCreateDTO{
				ID:          theirUser.ID,
				TenantID:    theirUser.TenantID,
				SSOID:       theirUser.SSOID,
				DisplayName: theirUser.DisplayName,
				Email:       theirUser.Email,
				State:       theirUser.State,
				CreatedBy:   constants.SystemUserID,
				Settings:    model.NewDefaultUserSettings(),
			}); err != nil {
				log.Error("failed to create new user", "user", theirUser, "error", err.Error())
				return nil, dto.Error500AuthInternalServerError()
			} else {
				// Also add the user to the "Everyone" group.
				err = s.repo.AddEveryoneGroupMember(ctx, theirUser.TenantID, theirUser.ID)
				if err != nil {
					log.Error("failed to add user to everyone group", "error", err.Error())
					return nil, dto.Error500AuthInternalServerError()
				}
				// set the existing user to userFromIdp, the creation SQL will return our internal user id
				ourUser = theirUser
			}
		} else {
			// Check if the user exists with the email matching the system user id.
			ourUser, err = s.repo.GetUserForTenantWithEmailOrSSO(ctx, storedState.TenantID, theirUser.SSOID, theirUser.Email)
			if err != nil {
				if errors.Is(err, repository.ErrNotExist) {
					log.Debug("user not found", "tenant_id", storedState.TenantID, "sso_id", theirUser.SSOID)
					return nil, dto.Error403Forbidden("User not found")
				}
				log.Error("failed to get user from db", "error", err.Error(), "tenant_id", storedState.TenantID, "sso_id", theirUser.SSOID)
				return nil, dto.Error500AuthInternalServerError()
			}
		}
	} else if err != nil {
		log.Error("failed to lookup user", "error", err.Error())
		return nil, dto.Error500AuthInternalServerError()
	}
	// At this point, we have a user from the db, and a user from the idp.
	// Check if the user has the login permission on this system
	repo, err := s.repo.GetAllActionsForUser(ctx, ourUser.ID)
	if err != nil {
		log.Error("failed to get user actions", "error", err.Error())
		return nil, dto.Error500AuthInternalServerError()
	}
	principal := dto.NewPrincipal(ourUser.ID, ourUser.TenantID, storedState.SystemID, repo)
	if err := principal.AssertCanDoAction(authz.SystemLogin, authz.Entity{
		ID:       storedState.SystemID.String(),
		Type:     authz.SystemEntity,
		TenantID: storedState.TenantID,
	}, log); err != nil {
		log.Info("user not authorized to log in", "error", err.Error())
		return nil, dto.Error403Forbidden("User not authorized to log in")
	}

	theirUser.ID = ourUser.ID
	// We need to make sure we're not duplicating users. Check to see if there's an SSO ID mismatch
	// can happen if a customer updates their SSO configuration on their side (i.e., changing our claim to be email instead of say guid)
	// this is generally considered a security issue, and we need to engage with a customer to figure out what's happening.
	// Note that this excludes the case where the sso id is empty, as that's a valid case for a user to not have a sso id.
	// This usually happens when a user is created manually, using only email.
	if ourUser.SSOID != "" && ourUser.SSOID != theirUser.SSOID {
		log.Error("user sso id in db doesnt match incoming sso id", "user_id", ourUser.ID)
		return nil, dto.Error500AuthInternalServerError()
	}

	// This allows us to check incoming user metadata and update our db for stuff like names/email
	// Also, when the user has no sso id, use the one from the incoming user based on the email.
	if ourUser.Different(theirUser) {
		err := s.repo.UpdateUser(ctx, &model.UserUpdateDTO{
			ID:          theirUser.ID,
			SSOID:       theirUser.SSOID,
			DisplayName: theirUser.DisplayName,
			Email:       theirUser.Email,
			State:       ourUser.State,
			ModifiedBy:  constants.SystemUserID,
			Settings:    ourUser.Settings,
		})
		if err != nil {
			log.Error("failed to sync user data", "error", err.Error(), "user_id", ourUser.ID)
			return nil, dto.Error500AuthInternalServerError()
		}
	}

	jwt, err := s.jwt.New(ctx, userJWTPayload(theirUser, storedState.SystemID))
	if err != nil {
		log.Error("failed to generate user jwt", "error", err.Error(), "user_id", ourUser.ID)
		return nil, dto.Error500AuthInternalServerError()
	}

	encryptedJWT, err := s.encryptor.Encrypt(ctx, jwt.String())
	if err != nil {
		log.Error("failed to encrypt user jwt", "error", err.Error(), "user_id", ourUser.ID)
		return nil, dto.Error500AuthInternalServerError()
	}

	// Update the temporary JWT with the actual JWT and the user ID.
	err = s.repo.UpdateVendableJWT(ctx, &model.VendableJWT{ID: storedState.TemporaryJWTID, JWT: &encryptedJWT, UserID: &theirUser.ID})
	if err != nil {
		log.Error("failed to save regular jwt", "error", err.Error())
		return nil, dto.Error500AuthInternalServerError()
	}

	err = s.repo.CreateUserLogin(
		ctx,
		&model.UserLoginHistory{
			UserID:    theirUser.ID,
			LoginOn:   time.Now(),
			SourceIP:  internal.GetClientIPFromContext(ctx),
			RequestID: internal.GetRequestIDFromContext(ctx),
			UserAgent: userAgent,
		},
	)
	if err != nil {
		log.Warn("failed to save user login", "error", err.Error())
	}

	// redirect user back so our frontends can now use the temporary JWT to call /sso/vend to get the regular JWT.
	return &dto.SSOCallbackResponse{RedirectURL: storedState.RedirectURL}, nil
}
