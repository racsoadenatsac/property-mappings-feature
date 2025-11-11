import "@typespec/http";
import "@typespec/rest";
import "@typespec/openapi";

import "./decorator.js";

using TypeSpec.Http;
using TypeSpec.OpenAPI;

/**
 * The IQNECT API allows you to access the IQNECT platform.
 *
 * See the [IQNECT](https://iqnect.ai) for more information.
 */
@useAuth(BearerAuth | SystemLoginOauth | APIGWAuthorizer)
@service(#{ title: "IQNECT API" })
@OpenAPI.info(#{ version: "1.0.0" })
@server("https://api.iqnect.ai", "PROD endpoint")
@server("https://uat-api.iqnect.ai", "UAT endpoint")
@server("https://dev-api.iqnect.ai", "DEV endpoint")
@server("http://localhost:8080", "Local endpoint")
@awsGatewayResponseDEFAULT
@awsGatewayMinimumCompressionSize(20000)
namespace IQNECT;

/**
 * Used by system like Codebeamer to authenticate with the platform.
 */
alias SystemLoginOauth = OAuth2Auth<[
  {
    type: OAuth2FlowType.clientCredentials;
    tokenUrl: "/oauth/token";
  }
]>;
/**
 * The Authorizer used when running in AWS Lambda
 */
@awsAuthorizer("APIGatewayAuthorizer")
model APIGWAuthorizer {
  type: AuthType.apiKey;
  in: "header";
  name: "Authorization";
}

namespace Auth {
  /**
   * Payload for the SSO login request
   */
  @friendlyName("SSOLoginRequest")
  model SSOLoginRequest {
    /**
     * Where to redirect the user after the authentication is complete.
     */
    redirect_url: url;
    /**
     * Email address used to identify the tenant when the IQNECT frontend initiates SSO.
     * If not provided, the system will try to infer the tenant based on the origin or referer headers.
     */
    email_address?: string;
    /**
     * Selected tenant identifier when multiple tenants match the provided email domain.
     * If not provided, and multiple tenants match, the system will return a list of tenants to choose from.
     */
    tenant_id?: uuid;
  }

  /**
   * Payload for the SSO entitled request
   */
  @friendlyName("SSOEntitledRequest")
  model SSOEntitledRequest {
    /**
     * The user id from the origin system
     */
    system_user_id: string;

    /**
     * The user email from the origin system
     */
    email_address?: string;
  }

  /**
   * Tenant option presented when multiple tenants match the provided email domain.
   */
  @friendlyName("SSOTenantOption")
  model SSOTenantOption {
    /** Tenant identifier. */
    id: uuid;
    /** Tenant display name. */
    name: string;
    /** Optional logo payload. */
    logo?: bytes;
  }

  @friendlyName("SSOLoginResponse")
  model SSOLoginResponse {
    /**
     * The URL of the SSO provider to redirect the user to.
     */
    redirect_url?: url;

    /**
     * A temporary JWT token that can be used to authenticate the user after the SSO process is complete.
     * This token is only valid for 10 minutes, and must be exchanged for a permanent token.
     * The client is responsible for storing this token securely until the SSO process is complete.
     */
    temporary_jwt?: string;
    /**
     * When multiple tenants match the provided email domain, the list of tenants the user may choose from.
     */
    tenants?: SSOTenantOption[];
  }
  /**
   * Endpoints related to authentication
   */
  @tag("Authentication")
  interface Authentication {
    /**
     * Initiate the authentication process for a user. Based on the provided data, the user will be redirected to the appropriate SSO provider.
     */
    @useAuth(NoAuth)
    @post
    @route("/sso/auth")
    @awsLambdaTarget("SSOAuth")
    initAuthentication(
      /**
       * The origin of the request, describing from where the user is trying to authenticate.
       * In the case where IQNECT is embedded inside a different system, this is used to whitelist the origin.
       */
      @header("Origin") origin?: url,

      /**
       * The referer of the request, describing from where the user is trying to authenticate.
       * Alternative to the `Origin` header, this is used to whitelist the origin.
       */
      @header("Referer") referer?: url,

      /**
       * The data required to initiate the authentication process.
       */
      @body data: SSOLoginRequest,
    ):
      | void
      | SSOLoginResponse
      | ProblemDetails<404>
      | ProblemDetails<422>
      | ProblemDetails<400>
      | ProblemDetails<500>;

    @useAuth(NoAuth)
    @post
    @route("/sso/entitled")
    @awsLambdaTarget("SSOEntitled")
    initEntitled(
      /**
       * The origin of the request, describing from where the user is trying to authenticate.
       * In the case where IQNECT is embedded inside a different system, this is used to whitelist the origin.
       */
      @header("Origin") origin?: url,

      /**
       * The referer of the request, describing from where the user is trying to authenticate.
       * Alternative to the `Origin` header, this is used to whitelist the origin.
       */
      @header("Referer") referer?: url,

      /**
       * The data required to initiate the authentication process.
       */
      @body data: SSOEntitledRequest,
    ): void | ProblemDetails<403> | ProblemDetails<500>;

    /**
     * Used to exchange the temporary token received from the initial `/auth` request for a permanent JWT token,
     * after a successful SSO process.
     */
    @get
    @useAuth(NoAuth)
    @route("/sso/vend")
    @awsLambdaTarget("SSORedeem")
    vend(
      /**
       * The origin of the request, describing from where the user is trying to authenticate.
       * In the case where IQNECT is embedded inside a different system, this is used to whitelist the origin.
       */
      @header("Origin") origin: url,

      /**
       * The temporary token, received from the initial `/auth` request.
       */
      @header("Authorization") temporaryToken: string,
    ):
      | {
          /**
           * A new JWT token that can be used from now on to authenticate the user on any following requests.
           */
          jwt: string;
        }
      | ProblemDetails<401>
      | ProblemDetails<500>
      | ProblemDetails<422>
      | ProblemDetails<400>;

    /**
     * Logout the user from the system, by terminating the token that was used to authenticate the user.
     */
    @post
    @route("/sso/logout")
    @awsLambdaTarget("SSOLogout")
    logout(
      /**
       * If the logout should happen in the IdP where the user is authenticated, or just in the IQNECT system.
       */
      @query slo: false,
    ): void | ProblemDetails<501> | ProblemDetails<500>;

    /**
     * The callback endpoint that the SAML SSO provider will redirect the user to after the authentication process is complete.
     * This endpoint will create a new `jwt` token for the user can can be retrieved using the `vend` endpoint.
     * The user will be redirected to the `redirect_url` provided in the initial `/auth` request.
     */
    @useAuth(NoAuth)
    @post
    @route("/sso/callback/saml")
    @awsLambdaTarget("SSOSAMLCallback")
    samlCallback(@body data: unknown): void | ProblemDetails<500>;

    /**
     * The callback endpoint that the OIDC SSO provider will redirect the user to after the authentication process is complete.
     * This endpoint will create a new `jwt` token for the user can can be retrieved using the `vend` endpoint.
     * The user will be redirected to the `redirect_url` provided in the initial `/auth` request.
     */
    @get
    @useAuth(NoAuth)
    @route("/sso/callback/oidc")
    @awsLambdaTarget("SSOOIDCCallback")
    oidcCallback(state: string, code: string): void | ProblemDetails<500>;

    /**
     * Initiate a client credentials flow to obtain a token for the AI endpoints.
     */
    @post
    @useAuth(NoAuth)
    @route("/oauth/token")
    @awsLambdaTarget("OAuthToken")
    oauthGetToken(
      @header `Content-Type`: "application/x-www-form-urlencoded",
      grant_type: "client_credentials",
      client_id: string,
      client_secret: string,
    ):
      | {
          access_token: string;
          token_type: "bearer";
          expires_in: int32;
        }
      | ProblemDetails<400>
      | ProblemDetails<401>
      | ProblemDetails<500>;
  }
}

namespace Metrics {
  /**
   * Represents a reference to an external resource in a system.
   */
  @friendlyName("ExternalResource")
  model ExternalResource {
    /**
     * Reference to the system this resource belongs to.
     */
    system_id: systemId;

    /**
     * The way to uniquely identify this resource in the system.
     */
    system_resource_id: string;
  }

  /**
   * The types of metrics that are available.
   */
  @friendlyName("MetricType")
  enum MetricType {
    QUALITY,
    DUPLICATE,
    COVERAGE,
    OVERALL,
    ITEM_COUNT,
  }

  /**
   * Describes the metadata associated with a quality metric.
   */
  @friendlyName("QualityMetricMetadata")
  model QualityMetricMetadata {
    /**
     * The domain of the feedback, if available.
     */
    feedback: {
      domain: string;
      text: string;
    }[];

    /**
     * A suggestion to improve the quality of the resource.
     */
    suggestion?: string;
  }

  /**
   * Describes the metadata associated with a duplicates metric.
   */
  @friendlyName("DuplicatesMetricMetadata")
  model DuplicatesMetricMetadata {
    /**
     * List of nearby resources that are similar to the resource.
     */
    neighbors: {
      system_id: systemId;
      system_resource_id: string;
      distance: float64;
    }[];
  }

  /**
   * Describes the metadata associated with a coverage metric.
   */
  @friendlyName("CoverageMetricMetadata")
  model CoverageMetricMetadata {
    /**
     * A summary of what's missing
     */
    text: string;
  }

  /**
   * Describes the value of a particular metric at a specific point in time.
   */
  @friendlyName("MetricValue")
  model MetricValue {
    /**
     * The timestamp of the data point.
     */
    timestamp: utcDateTime;

    /**
     * The value of the data point.
     */
    value: float64;

    /**
     * Additional metadata about the data point.
     */
    metadata?: QualityMetricMetadata | DuplicatesMetricMetadata | CoverageMetricMetadata;
  }

  @friendlyName("MetricWithHistory")
  model MetricWithHistory {
    /**
     * The type of metric that is being reported.
     */
    type: MetricType;

    /**
     * How the metric is trending, compared to the previous data point.
     */
    trend: "UP" | "DOWN" | "NO_CHANGE";

    /**
     * The current value of the metric.
     */
    value: float64;

    /**
     * The he history of the metric values.
     */
    history: MetricValue[];
  }

  /**
   * A reference to an external resource shape in a system
   */
  @friendlyName("SystemResourceShape")
  model SystemResourceShape {
    /**
     * Unique way to identify the resource shape in the system.
     *
     * For example, in Codebeamer, this would be the ID of the tracker.
     */
    id: string;

    /**
     * Optional, the id of the project that this resource shape belongs to.
     */
    project_id?: string;

    /**
     * The name of the resource shape in the external system
     *
     * For example, in Codebeamer, this would be the name of the tracker.
     */
    name: string;

    /**
     * The type of the resource shape in the external system
     *
     * For example, in Codebeamer, this would be the type of the tracker.
     */
    type?: string;
  }

  /**
   * A resource in an external system with its data.
   * Note that the resource may be a DRAFT and not have a id set
   */
  @friendlyName("SystemResourceSnapshot")
  model SystemResourceSnapshot {
    /**
     * The way to identify the resource in the system.
     * Note that this is optional, as the resource may be a DRAFT and not have an id set
     */
    id?: string;

    /**
     * Text of the resource, that can be used for analysis
     */
    text: string;

    /**
     * The title of the resource, that can be used for analysis
     */
    title?: string;

    /**
     * The date this resource was last modified.
     */
    modified_on?: utcDateTime;

    /**
     * The type of the resource in the system
     */
    resource_shape: SystemResourceShape;

    /**
     * Additional values of fields present on a resource., presented as a key-value pair.
     *
     * Most of the time, the value is a primitive (number, date, string), or an array of primitives.
     * However, in some cases (e.g. for Test Cases), each field value can also be a complex object.
     */
    fieldValues?: Record<unknown>;
  }

  /**
   * The result of decomposing a resource into smaller resources.
   */
  @friendlyName("DecompositionResourceResult")
  model DecompositionResourceResult {
    /**
     * The title of the decomposed resource.
     */
    title: string;

    /**
     * The text of the decomposed resource.
     */
    text: string;

    /**
     * The ID of the existing resource if it already exists.
     */
    id?: string;

    /**
     * The relevance score for existing resources.
     */
    score?: float32;

    /**
     * The reason why this item fits the decomposition for existing resources.
     */
    reason?: string;
  }

  /**
   * Response model for AI analysis requests.
   */
  @friendlyName("AIAnalysisResponse")
  model AIAnalysisResponse {
    /**
     * The analysis metrics for the resource.
     */
    metrics?: {
      ...MetricValue;
      type: MetricType;
    }[];

    /**
     * The trace of the AI request, which can be used for debugging and understanding the AI's behavior.
     * Only available if the `Prefer` header is set to `ai-trace` in the request.
     */
    ai_traces?: AITrace[];

    /**
     * ID of the async request if the operation was submitted asynchronously.
     * Only present when the operation is running asynchronously.
     */
    async_task_id?: string;
  }

  /**
   * Response model for AI decompose requests.
   */
  @friendlyName("AIDecomposeResponse")
  model AIDecomposeResponse {
    /**
     * The decomposed resources.
     */
    data?: DecompositionResourceResult[];

    /**
     * Existing resources that are relevant and fit the decomposition.
     */
    existing?: DecompositionResourceResult[];

    /**
     * The trace of the AI request, which can be used for debugging and understanding the AI's behavior.
     * Only available if the `Prefer` header is set to `ai-trace` in the request.
     */
    ai_traces?: AITrace[];

    /**
     * ID of the async request if the operation was submitted asynchronously.
     * Only present when the operation is running asynchronously.
     */
    async_task_id?: string;
  }

  /**
   * Response model for AI refactor requests.
   */
  @friendlyName("AIRefactorResponse")
  model AIRefactorResponse {
    /**
     * The refactored text.
     */
    text?: string;

    /**
     * The trace of the AI request, which can be used for debugging and understanding the AI's behavior.
     * Only available if the `Prefer` header is set to `ai-trace` in the request.
     */
    ai_traces?: AITrace[];

    /**
     * ID of the async request if the operation was submitted asynchronously.
     * Only present when the operation is running asynchronously.
     */
    async_task_id?: string;
  }

  /**
   * Response model for getting async AI task status.
   */
  @friendlyName("AIAsyncTaskResponse")
  model AIAsyncTaskResponse {
    /**
     * Unique identifier for the async request.
     */
    id: string;

    /**
     * Request ID from the original request context.
     */
    request_id: string;

    /**
     * Status of the async AI task.
     * Note the state diagram:
     * ```
     * [PENDING] --> [IN_PROGRESS] --> [COMPLETED]
     *                     |
     *                     v
     *                  [FAILED]
     * ```
     */
    @visibility(Lifecycle.Read)
    status: "PENDING" | "IN_PROGRESS" | "COMPLETED" | "FAILED";

    /**
     * When the task transitioned into the `IN_PROGRESS` state.
     */
    @visibility(Lifecycle.Read)
    started_on?: utcDateTime;

    /**
     * JSON response from the AI provider when completed.
     * Only present when status is COMPLETED.
     */
    response?: unknown;

    /**
     * AI model used for the request.
     */
    ai_model: string;

    /**
     * AI provider name.
     */
    provider: string;

    /**
     * When the async request was created.
     */
    created_on: utcDateTime;

    /**
     * When the request status was last checked.
     */
    last_checked_on?: utcDateTime;

    /**
     * When the request was resolved with a response.
     */
    resolved_on?: utcDateTime;
  }

  /**
   * What type of refactoring should be done.
   */
  @friendlyName("AIRefactorType")
  enum AIRefactorType {
    /** Autocomplete the given text. */
    AUTOCOMPLETE: "AUTOCOMPLETE",

    /** Expand the given text. */
    EXPAND: "EXPAND",

    /** Summarize the given text. */
    SUMMARIZE: "SUMMARIZE",

    /** Change the tone of the given text. */
    CHANGE_TONE: "CHANGE_TONE",

    /** Add formatting to the given text. */
    ADD_FORMATTING: "ADD_FORMATTING",

    /** Fix spelling and grammar in the given text. */
    FIX_SPELLING_AND_GRAMMAR: "FIX_SPELLING_AND_GRAMMAR",

    /** Translate the given text. */
    TRANSLATE: "TRANSLATE",

    /** Ask anything about the given text or context. */
    ASK_ANYTHING: "ASK_ANYTHING",
  }

  /**
   * Configuration for translating text.
   */
  @friendlyName("AIRefactorTranslateConfig")
  model AIRefactorTranslateConfig {
    /*** The target language for translation.
     */
    language: string;
  }

  /**
   * Configuration for changing the tone of text.
   */
  @friendlyName("AIRefactorChangeToneConfig")
  model AIRefactorChangeToneConfig {
    /**
     * The desired tone for the text.
     */
    @example("friendly")
    tone: string;
  }

  /**
   * Configuration for asking anything about the text.
   */
  @friendlyName("AIRefactorAskAnythingConfig")
  model AIRefactorAskAnythingConfig {
    /**
     * A description or question to guide the AI.
     * This should provide context or specific questions about the text.
     */
    description: string;
  }

  /**
   * Additional context related to a request, describing a relationship between a resource and a related resource
   */
  @friendlyName("AIContextItem")
  model AiContextItem {
    ...SystemResourceSnapshot;

    /**
     * How the resource is related to the context resource.
     */
    relationship: "DOWNSTREAM" | "UPSTREAM" | "PEER" | "POTENTIAL_DOWNSTREAM";
  }

  /**
   * The AI trace is used to record the actions performed by the AI, the prompts that were sent to the AI, and the token usage for the request.
   */
  @friendlyName("AITrace")
  model AITrace {
    /**
     * The action that was performed by the AI, such as "analyze", "decompose", "refactor", etc.
     */
    action: string;

    /**
     * The prompts that were sent to the AI, which can be used for debugging and understanding the AI's behavior.
     * They usually include the system prompt first, followed by user messages, including any images that were sent.
     */
    prompts: {
      role: "system" | "user" | "assistant";
      content: string | {
        type: "text" | "image_url";
        text?: string;
        image_url?: {
          url: string;
        };
      };
    };

    /**
     * The token usage for the AI request, which can be used to understand the cost of the request.
     */
    token_usage: {
      /**
       * Number of tokens in the generated completion.
       */
      completion_tokens: int32;

      /**
       * Number of tokens in the prompt that was sent to the AI.
       */
      prompt_tokens: int32;

      /**
       * The model that was used for the request, such as "gpt-3.5-turbo" or "gpt-4".
       */
      `model`: string;

      /**
       * The provider that was used for the request, such as "openai" or "anthropic".
       */
      provider: string;

      /**
       * Duration of the request in milliseconds.
       */
      duration: int32;
    };

    /**
     * The prompt template that was used for the request, which can be used to understand how the AI was prompted.
     */
    prompt_template: Read<AIConfiguration.AIPromptTemplate>;

    /**
     * The raw response from the AI provider, which can be used for debugging and understanding the AI's behavior.
     */
    ai_raw_response: string;
  }

  /**
   * Endpoints related to analyzing resources and obtaining metrics
   */
  @tag("AI")
  @route("/ai")
  @useAuth(BearerAuth | SystemLoginOauth | APIGWAuthorizer)
  interface AI {
    /**
     * Submit a resource from an external system to be analyzed by the IQNECT, across all metrics
     * The analysis will be done synchronously and the results will be returned in the response.
     *
     * The system will analyze the resource and return the metrics that are available for it.
     * If a resource with the same details has been analyzed before, the system will return the cached results.
     *
     * The OVERALL metrics MUST be included in the response.
     */
    @post
    @route("/analyze")
    @awsLambdaTarget("AIAnalysis")
    analyzeResource(
      /**
       * The id of the system that the resource belongs to.
       */
      system_id: systemId,

      /**
       * The resource to analyze.
       */
      resource: SystemResourceSnapshot,

      /**
       * Additional context to help the AI understand the relationship between the resource and the context.
       */
      context: AiContextItem[],

      /**
       * The preferences for the AI request.
       * - ai-trace: Include AI traces in response for debugging
       * - ai-dry-run: Run in dry-run mode without making actual changes
       * - ai-async: Process the request asynchronously and return async_task_id
       */
      @header("Prefer")
      prefer?:
        | "ai-trace"
        | "ai-dry-run"
        | "ai-async"
        | "ai-trace, ai-dry-run"
        | "ai-trace, ai-async"
        | "ai-trace, ai-async",
    ):
      | AIAnalysisResponse
      | ProblemDetails<500>
      | ProblemDetails<422>
      | ProblemDetails<400>;

    /**
     * Queries for existing cached analysis for the specified resource.
     * If no cached analysis is found, then 404 is returned.
     *
     * Whereas the `/ai/analyze` endpoint also triggers an analysis if cached data does not exist, this endpoint just checks and returns whatever was already cached.
     */
    @post
    @route("/cached-analysis")
    @awsLambdaTarget("AICachedAnalysis")
    getResourceCachedAnalysis(
      system_id: systemId,
      resource: SystemResourceSnapshot,

      /**
       * Additional context to help the AI understand the relationship between the resource and the context.
       */
      context: AiContextItem[],
    ):
      | {
          metrics: {
            ...MetricValue;
            type: MetricType;
          }[];
        }
      | ProblemDetails<404>
      | ProblemDetails<422>
      | ProblemDetails<400>
      | ProblemDetails<500>;

    /**
     * Submits a resource from an external system to be decomposed into smaller resources.
     * The decomposition will be done synchronously and the results will be returned in the response.
     */
    @post
    @route("/decompose")
    @awsLambdaTarget("AIDecompose")
    decomposeResource(
      /**
       * The id of the system that the resources belongs to.
       */
      system_id: systemId,

      /**
       * The resource to decompose.
       */
      resource: SystemResourceSnapshot,

      /**
       * The shape of the resource to decompose to (e.g. the type of the resource in the external system).
       */
      to: SystemResourceShape,

      /**
       * Additional context to help the AI understand what other potential downstream resources may already exist.
       */
      context: AiContextItem[],

      /**
       * The preferences for the AI request.
       * - ai-trace: Include AI traces in response for debugging
       * - ai-dry-run: Run in dry-run mode without making actual changes
       * - ai-async: Process the request asynchronously and return async_task_id
       */
      @header("Prefer")
      prefer?:
        | "ai-trace"
        | "ai-dry-run"
        | "ai-async"
        | "ai-trace, ai-dry-run"
        | "ai-trace, ai-async",
    ):
      | AIDecomposeResponse
      | ProblemDetails<500>
      | ProblemDetails<422>
      | ProblemDetails<400>;

    /**
     * Submits some text to be refactored by the AI, performing actions like autocomplete or expanding the text.
     */
    @post
    @route("/refactor")
    @awsLambdaTarget("AIRefactor")
    refactor(
      /**
       * The id of the system that the resource belongs to.
       */
      system_id: systemId,

      /**
       * The resource to refactor.
       */
      resource: SystemResourceSnapshot,

      /**
       * What type of refactoring should be done.
       */
      type: AIRefactorType,

      /**
       * Configuration specific to the refactor type
       */
      config?: AIRefactorTranslateConfig | AIRefactorChangeToneConfig | AIRefactorAskAnythingConfig,

      /**
       * Additional context to help the AI understand the relationship between the provided text and the context.
       */
      context?: AiContextItem[],

      /**
       * The preferences for the AI request.
       * - ai-trace: Include AI traces in response for debugging
       * - ai-dry-run: Run in dry-run mode without making actual changes
       * - ai-async: Process the request asynchronously and return async_task_id
       */
      @header("Prefer")
      prefer?:
        | "ai-trace"
        | "ai-dry-run"
        | "ai-async"
        | "ai-trace, ai-dry-run"
        | "ai-trace, ai-async",
    ):
      | AIRefactorResponse
      | ProblemDetails<500>
      | ProblemDetails<422>
      | ProblemDetails<400>;

    /**
     * Submits a query to the AI to perform a semantic search across all indexed resources.
     * The search will be done synchronously and the results will be returned in the response.
     */
    @post
    @route("/semantic-search")
    @awsLambdaTarget("AISemanticSearch")
    semanticSearch(
      /**
       * The text to search for.
       */
      text: string,

      /**
       * Additional filters to apply to the search. Note that:
       * - Only filters on the project_id, system_resource_shape_id, and system_id fields are supported.
       * - The only type of filters are AND, OR, IN, NOT_IN and EQ.
       */
      filters: FilterGroup<"system_project_id" | "system_resource_shape_id" | "system_id">,
    ):
      | WrapArray<{
          ...ExternalResource;

          /**
           * The score of the match between the resource and the query.
           */
          match_score: float32;
        }>
      | ProblemDetails<500>
      | ProblemDetails<422>
      | ProblemDetails<400>;

    /**
     * Retrieve all the current metric values for a list of resources.
     *
     * Note that only resources that have been analyzed before will have metrics available.
     * The order of the resources in the response will match the order of the resources in the request, but only the resources that have metrics will be included in the response.
     *
     * The OVERALL metrics MUST be included in the response.
     */
    @post
    @route("/resource-metrics")
    @awsLambdaTarget("AIResourceMetrics")
    resourceMetrics(resources: ExternalResource[]):
      | WrapArray<{
          ...ExternalResource;

          /**
           * The timestamp when the resource was last modified in the external system, that the metrics correspond to.
           */
          system_last_modified: utcDateTime;

          metrics: {
            ...MetricValue;
            type: MetricType;
          }[];
        }>
      | ProblemDetails<500>
      | ProblemDetails<422>
      | ProblemDetails<400>;

    /**
     * Submit a resource from an external system to be indexed by IQNECT.
     *
     * The resource will be indexed and made available for search. If the resource has been indexed before, the system will update the existing index.
     * If the resources is part of continuous analysis, the system will also analyze the resource and store the metrics.
     */
    @post
    @route("/index")
    @awsLambdaTarget("AIIndex")
    indexResources(
      resources: {
        ...SystemResourceSnapshot;

        /**
         * The change that occurred to the resource that caused it to be indexed.
         * If not specified, the system will assume a CREATED/UPDATED action (depending on if the resource already exists in the system).
         */
        action_type?: "CREATED" | "UPDATED" | "DELETED";

        /**
         * Additional context to help the AI understand the relationship between the resource and the context.
         */
        context: AiContextItem[];
      }[],

      /**
       * The system that the resource belongs to.
       */
      system_id: systemId,
    ): void | ProblemDetails<500> | ProblemDetails<422> | ProblemDetails<400>;

    /**
     * Get the status and details of an async AI task by its ID.
     */
    @get
    @route("/task/{task_id}")
    @awsLambdaTarget("AIGetAsyncTask")
    getAsyncTask(
      /**
       * The ID of the async task to retrieve.
       */
      @path
      task_id: string,
    ): AIAsyncTaskResponse | ProblemDetails<404> | ProblemDetails<400>;
  }
}
namespace Tenants {
  /**
   * Represents a tenant in the IQNECT system.
   */
  @friendlyName("Tenant")
  model Tenant extends AuditableEntity {
    /**
     * Unique identifier for the tenant.
     */
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * Name of the tenant.
     */
    name: string;

    /**
     * Optional logo for the tenant.
     */
    logo?: bytes;

    /**
     * List of SSO email domains.
     */
    sso_email_domains: string[];

    /**
     * Expiration date of the tenant.
     */
    expires_on: utcDateTime;

    /**
     * State of the tenant.
     */
    state: "ACTIVE" | "INACTIVE";

    /**
     * Indicates if user auto-provisioning is enabled for the tenant.
     * True means that when a user logs in via SSO and does not exist in the users table, a new user account is automatically created.
     * False means that users must be pre-created manually.
     */
    auto_create_users: boolean;
  }

  /**
   * Represents the SSO configuration for a tenant.
   */
  @friendlyName("TenantSSOConfig")
  model TenantSSOConfig extends AuditableEntity {
    /**
     * Unique identifier for the tenant.
     */
    @visibility(Lifecycle.Read)
    tenant_id: uuid;

    /**
     * Name of the SSO configuration.
     */
    name: string;

    /**
     * Configuration details for SAML or OIDC.
     */
    config: TenantSAMLConfig | TenantOIDCConfig;

    /**
     * Type of the SSO configuration.
     */
    type: "SAML" | "OIDC";

    /**
     * State of the SSO configuration.
     */
    state: "ACTIVE" | "INACTIVE";
  }

  /**
   * Represents the SAML configuration for a tenant.
   */
  @friendlyName("TenantSAMLConfig")
  model TenantSAMLConfig {
    /**
     * Entity ID for the service provider. If not provided, a default will be used.
     * The default entity ID is set in the configuration of the IQNECT instance.
     */
    entity_id?: url;

    /**
     * URL for the IDP metadata.
     */
    idp_metadata_url: string;

    /**
     * Certificate for the service provider.
     * If the client does not provide this, a new self-signed certificate will be generated.
     */
    sp_certificate?: string;

    /**
     * Private key for the service provider.
     * If the client does not provide this, a new self-signed key pair will be generated.
     */
    @secret
    sp_private_key?: string;

    /**
     * Mapping of claims.
     */
    claims: TenantClaimsMapping;

    /**
     * The protocol binding to use for the SAML request.
     * See the [SAML 2.0 Bindings](https://docs.oasis-open.org/security/saml/v2.0/saml-bindings-2.0-os.pdf) for more information.
     */
    @example("urn:oasis:names:tc:SAML:2.0:bindings:HTTP-Redirect")
    redirect_binding: string;
  }

  /**
   * Represents the OIDC configuration for a tenant.
   */
  @friendlyName("TenantOIDCConfig")
  model TenantOIDCConfig {
    /**
     * Client ID for OIDC.
     */
    client_id: string;

    /**
     * Client secret for OIDC.
     */
    @secret
    client_secret: string;

    /**
     * Authorization URL for OIDC.
     */
    auth_url: string;

    /**
     * Token URL for OIDC.
     */
    token_url: string;

    /**
     * User info URL for OIDC.
     */
    user_info_url: string;

    /**
     * Scopes for OIDC.
     */
    scopes: string[];

    /**
     * Mapping of claims.
     */
    claims: TenantClaimsMapping;
  }

  /**
   * Mapping of claims from the SSO provider to the user's data.
   */
  @friendlyName("TenantClaimsMapping")
  model TenantClaimsMapping {
    /**
     * Claim for the user's email.
     */
    email: string;

    /**
     * Claim for the user's display name.
     */
    display_name: string;

    /**
     * Claim for the user's SSO ID.
     */
    sso_id: string;
  }

  /**
   * Request model for sending usage data report.
   */
  @friendlyName("UsageDataRequest")
  model UsageDataRequest {
    /**
     * Start date for the usage data report.
     */
    from: utcDateTime;

    /**
     * End date for the usage data report.
     */
    to: utcDateTime;

    /**
     * Array of email addresses to send the report to.
     */
    to_emails: string[];

    /**
     * Array of email addresses to BCC on the report (optional).
     */
    bcc_emails?: string[];
  }

  /**
   * Endpoints related to tenant management.
   */
  @tag("Tenants")
  @awsLambdaTarget("TenantManagement")
  interface Tenants {
    @get
    @route("/tenants")
    getTenants(): WrapArray<Tenant> | ProblemDetails<501>;

    @post
    @route("/tenants")
    createTenant(@body tenant: Tenant): {
      @statusCode _: 201;
      @body tenant: Tenant;
    } | ProblemDetails<501>;

    @get
    @route("/tenants/{tenant_id}")
    getTenant(@path tenant_id: uuid): Tenant | ProblemDetails<501>;

    @patch(#{ implicitOptionality: true })
    @route("/tenants/{tenant_id}")
    updateTenant(
      @path tenant_id: uuid,
      @body body: Tenant,
    ): Tenant | ProblemDetails<501>;

    @delete
    @route("/tenants/{tenant_id}")
    deleteTenant(@path tenant_id: uuid): void | ProblemDetails<501>;

    @get
    @route("/tenants/{tenant_id}/sso")
    getAllTenantSSO(
      @path tenant_id: uuid,
    ): WrapArray<TenantSSOConfig> | ProblemDetails<501>;

    @post
    @route("/tenants/{tenant_id}/sso")
    createTenantSSO(@path tenant_id: uuid, @body body: TenantSSOConfig): {
      @statusCode _: 201;
      @body config: TenantSSOConfig;
    } | ProblemDetails<501>;

    @get
    @route("/tenants/{tenant_id}/sso/{sso_name}")
    getTenantSSO(
      @path tenant_id: uuid,
      @path sso_name: string,
    ): TenantSSOConfig | ProblemDetails<501>;

    @patch(#{ implicitOptionality: true })
    @route("/tenants/{tenant_id}/sso/{sso_name}")
    updateTenantSSO(
      @path tenant_id: uuid,
      @path sso_name: string,
      @body body: TenantSSOConfig,
    ): TenantSSOConfig | ProblemDetails<501>;

    @delete
    @route("/tenants/{tenant_id}/sso/{sso_name}")
    deleteTenantSSO(
      @path tenant_id: uuid,
      @path sso_name: string,
    ): void | ProblemDetails<501>;

    /**
     * Send usage data report for a tenant.
     * This endpoint sends a usage data report containing tenant statistics to specified email addresses.
     */
    @post
    @route("/tenants/{tenant_id}/send-usage-data-report")
    @awsLambdaTarget("UsageData")
    sendUsageDataReport(
      /**
       * The ID of the tenant to send the usage data report for.
       */
      @path tenant_id: uuid,

      /**
       * The usage data report request.
       */
      @body data: UsageDataRequest,
    ): void | ProblemDetails<400> | ProblemDetails<404> | ProblemDetails<500>;
  }
}

namespace Users {
  /**
   * Describes a user, that already exists
   */
  @friendlyName("UserReference")
  model UserReference {
    /**
     * The ID of the user.
     */
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * The ID of the tenant that the user belongs to.
     */
    tenantId: uuid;

    /**
     * The ID of the user in the SSO system.
     */
    sso_id: string;

    /**
     * The email address of the user.
     */
    email: string;

    /**
     * The name of the user, as advertised from the SSO system
     */
    display_name: string;

    /**
     * Capabilities of the user to access the system.
     */
    state: "ENABLED" | "DISABLED";
  }
  /**
   * Describes a user in the system.
   */
  @friendlyName("User")
  model User extends AuditableEntity {
    ...UserReference;

    /**
     * When the user last logged in
     */
    @visibility(Lifecycle.Read)
    last_login_on: utcDateTime;

    /**
     * The settings for the user, stored as arbitrary key/value pairs.
     */
    @visibility(Lifecycle.Read)
    settings?: UserSettings;
  }

  /**
   * Arbitrary key/value preferences stored for the current user.
   */
  alias UserSettings = Record<unknown>;

  /**
   * Path identifier that may refer to a specific user or the current authenticated user.
   */
  alias UserPathIdentifier = uuid | "me";

  /**
   * Endpoints related to managing users
   */
  @tag("Users")
  @route("/users")
  @awsLambdaTarget("UserManagement")
  interface Users {
    /**
     * Get a list of all users in the system.
     */
    @get
    @route("")
    getUsers(
      /**
       * Describes the filters and sorting options to apply to the query.
       * Note that the default sorting is based on the creation date of the user.
       */
      @query query?: FilterAndSorterParams<
        Rest.Resource.KeysOf<User>,
        Rest.Resource.KeysOf<User>
      >,
    ): WrapArray<User> | ProblemDetails<500> | ProblemDetails<501>;

    /**
     * Get a specific user by ID.
     */
    @get
    @route("{user_id}")
    getUser(
      /**
       * The ID of the user to retrieve.
       */
      @path user_id: UserPathIdentifier,
    ): User | ProblemDetails<404> | ProblemDetails<500> | ProblemDetails<501>;

    /**
     * Update a user's information.
     */
    @patch(#{ implicitOptionality: true })
    @route("{user_id}")
    updateUser(
      /**
       * The ID of the user to update.
       */
      @path user_id: UserPathIdentifier,

      /**
       * The new information for the user.
       */
      @body user: User,
    ):
      | User
      | ProblemDetails<404>
      | ProblemDetails<422>
      | ProblemDetails<500>
      | ProblemDetails<501>;

    /**
     * Create a new user in the system.
     */
    @post
    @route("")
    createUser(
      /**
       * Information about the user
       */
      @body user: User,
    ):
      | {
          @statusCode _: 201;
          @body user: User;
        }
      | ProblemDetails<404>
      | ProblemDetails<422>
      | ProblemDetails<500>
      | ProblemDetails<501>;

    /**
     * Create multiple users in the system.
     */
    @post
    @route("bulk")
    createUserBulk(
      /**
       * An array of the users to be created
       */
      @body data: {
        users: User[];
      },
    ):
      | {
          @statusCode _: 201;
          success: User[];
          failed: {
            request: User;
            error: string;
          };
        }
      | ProblemDetails<404>
      | ProblemDetails<422>
      | ProblemDetails<500>
      | ProblemDetails<501>;

    /**
     * Delete a user from the system.
     */
    @delete
    @route("{user_id}")
    deleteUser(
      /**
       * The ID of the user to delete.
       */
      @path user_id: UserPathIdentifier,
    ): void | ProblemDetails<404> | ProblemDetails<500> | ProblemDetails<501>;

    @get
    @route("{user_id}/permissions")
    getUserPermissions(
      /**
       * The ID of the user to retrieve permissions for.
       * Returns both the permissions granted to the user and the permissions inherited from groups.
       */
      @path user_id: UserPathIdentifier,
    ):
      | Permissions.UserGroupAccessList
      | ProblemDetails<404>
      | ProblemDetails<500>
      | ProblemDetails<501>;

    /**
     * Retrieve the preferences stored for the specified user. Use `me` to target the current user.
     */
    @get
    @route("{user_id}/settings")
    getUserSettings(
      /**
       * The ID of the user whose settings to retrieve.
       */
      @path user_id: UserPathIdentifier,
    ):
      | UserSettings
      | ProblemDetails<404>
      | ProblemDetails<500>
      | ProblemDetails<501>;

    /**
     * Update the preferences stored for the specified user. Only provided keys are changed.
     */
    @patch(#{ implicitOptionality: true })
    @route("{user_id}/settings")
    updateUserSettings(
      /**
       * The ID of the user whose settings to update.
       */
      @path user_id: UserPathIdentifier,

      @body changes: UserSettings,
    ):
      | UserSettings
      | ProblemDetails<400>
      | ProblemDetails<404>
      | ProblemDetails<500>
      | ProblemDetails<501>;

    /**
     * Evaluates whether the currently logged in user is authorized to perform the specified action on a given entity.
     * It considers both direct permissions assigned to the user and permissions inherited from their groups.
     * The function returns a Result indicating whether the action is allowed and any reasons for the decision,
     * as well as the permissions that were evaluated.
     */
    @post
    @route("{user_id}/can-perform-action")
    evaluatePolicy(
      /**
       * The ID of the user whose permissions should be evaluated.
       */
      @path user_id: UserPathIdentifier,

      @body data: {
        entity: {
          /**
           * The unique identifier of the entity, or "*" to indicate all entities.
           */
          id: Permissions.permission_entity_id;

          /**
           * The type of entity the action is being performed on, e.g., "system", "tenant", "project", "user", or "global".
           */
          type: Permissions.entity_type;

          /**
           * The ID of the tenant that the entity belongs to.
           */
          tenant_id?: uuid;
        };

        /**
         * The action that the user is trying to perform, e.g., "read", "update", etc.
         * This would be one of the actions listed by the `valid-actions` endpoint.
         */
        action: string;
      },
    ):
      | Permissions.PolicyEvaluationResult
      | ProblemDetails<400>
      | ProblemDetails<404>
      | ProblemDetails<500>;
  }
}

namespace Systems {
  /**
   * Represents the configuration for the Codebeamer system.
   */
  @friendlyName("SystemCodebeamerConfig")
  model CodebeamerConfig {
    /**
     * Number of results per page.
     * Currently unused.
     */
    results_per_page: int32;

    /**
     * Threshold for search score to be considered a match in semantic search.
     */
    search_score_threshold: float64;

    /**
     * Describes how the OVERALL metric is calculated.
     */
    metric_weights: {
      @minValue(0)
      @maxValue(1)
      quality: float64;

      @minValue(0)
      @maxValue(1)
      coverage: float64;

      @minValue(0)
      @maxValue(1)
      duplicate: float64;
    };

    /**
     * Configuration of the support button.
     */
    support_config: {
      /**
       * What should happen when the button is clicked.
       * - `EMBEDDED` will open a chat in our embedded support tool.
       * - `LINK` will open the provided link in a new tab.
       * - `DISABLED` will hide the support button fully
       */
      behaviour: "EMBEDDED" | "LINK" | "DISABLED";

      /**
       * The link to open when the button is clicked, if the behaviour is set to `LINK`.
       */
      link?: string;

      /**
       * The text to show on the button. If not provided, the default text will be used.
       */
      text?: string;
    };
  }

  /**
   * Represents the credentials for the system, that allow it to authenticate with the platform.
   */
  @friendlyName("SystemIntegrationCredentials")
  model SystemIntegrationCredentials {
    /**
     * The client ID for the system.
     */
    client_id: string;

    /**
     * The client secret for the system.
     */
    @secret
    client_secret: string;
  }

  /**
   * Represents the credentials for the Codebeamer system.
   * Note that the password is stored encrypted in the database, and is never returned in the API responses.
   */
  @friendlyName("SystemCodebeamerCredentials")
  model CodebeamerCredentials {
    /**
     * The base URL for the Codebeamer system, including the protocol and port.
     * Used by the polling service to access the system.
     */
    api_base_path: url;

    /**
     * The username for the Codebeamer system.
     * Used by the polling service to authenticate with the system.
     */
    username: string;

    /**
     * The password for the Codebeamer system.
     * Used by the polling service to authenticate with the system.
     */
    @secret
    password: string;
  }

  /**
   * Represents a system integrated with the platform.
   *
   * This model includes details about the system's configuration, credentials, and metadata such as creation and modification timestamps.
   */
  @friendlyName("System")
  model System extends AuditableEntity {
    /**
     * Unique identifier for each system.
     */
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * Name of the system.
     */
    name: string;

    /**
     * Identifier of the tenant to which the system belongs.
     */
    @visibility(Lifecycle.Read)
    tenant_id: uuid;

    /**
     * Origins of the system, when accessing it via the browser.
     */
    allowed_origins: string[];

    /**
     * Software used by the system.
     */
    software: "CODEBEAMER" | "IQNECT_FRONTEND";

    /**
     * Version of the software.
     */
    software_version: string;

    /**
     * Configuration for the system, specific to the software used.
     */
    config: CodebeamerConfig;

    /**
     * Credentials for the system, specific to the software used.
     */
    credentials: CodebeamerCredentials;

    /**
     * Timestamp when the system was last polled.
     */
    @visibility(Lifecycle.Read)
    last_polled_on?: utcDateTime;
  }

  @tag("Systems")
  @route("systems")
  @awsLambdaTarget("SystemManagement")
  interface Systems {
    /**
     * Create a new system.
     *
     * This operation allows creating a new system with the specified details.
     */
    @get
    @route("")
    listSystems(): WrapArray<System> | ProblemDetails<501>;

    /**
     * Create a new system.
     *
     * This operation allows creating a new system with the specified details.
     */
    @post
    @route("")
    createSystem(@body body: System):
      | {
          @statusCode _: 201;
          @body system: System;
        }
      | ProblemDetails<400>
      | ProblemDetails<500>
      | ProblemDetails<501>;

    /**
     * Get a specific system by ID.
     *
     * This operation retrieves the details of a system by its unique identifier.
     */
    @get
    @route("{system_id}")
    getSystem(@path system_id: uuid):
      | System
      | ProblemDetails<404>
      | ProblemDetails<500>
      | ProblemDetails<501>;

    /**
     * Get specific details about the configuration of a system.
     *
     * Note that the `login` permission is required for this operation.
     */
    @get
    @route("{system_id}/configuration")
    getSystemConfiguration(@path system_id: uuid):
      | CodebeamerConfig
      | ProblemDetails<404>
      | ProblemDetails<500>
      | ProblemDetails<501>;

    /**
     * **Deprecated**: Use {system_id}/integration-credentials instead.
     * Get the credentials that a system can use to authenticate with the platform,
     * using OAuth2 client credentials flow.
     */
    #deprecated "Use {system_id}/integration-credentials instead."
    @route("{system_id}/integration_credentials")
    @get
    getSystemIntegrationCredentialsDeprecated(
      @path system_id: uuid,
    ): PermanentlyMovedResponse<"{system_id}/integration-credentials">;

    /**
     * Get the credentials that a system can use to authenticate with the platform,
     * using OAuth2 client credentials flow.
     */
    @get
    @route("{system_id}/integration-credentials")
    getSystemIntegrationCredentials(@path system_id: uuid):
      | SystemIntegrationCredentials
      | ProblemDetails<404>
      | ProblemDetails<500>
      | ProblemDetails<501>;

    /**
     * Update a specific system by ID.
     *
     * This operation updates the details of a system by its unique identifier.
     */
    @patch(#{ implicitOptionality: true })
    @route("{system_id}")
    updateSystem(@path system_id: uuid, @body body: System):
      | System
      | ProblemDetails<404>
      | ProblemDetails<400>
      | ProblemDetails<500>
      | ProblemDetails<501>;

    /**
     * Delete a specific system by ID.
     *
     * This operation deletes a system by its unique identifier.
     */
    @delete
    @route("{system_id}")
    deleteSystem(@path system_id: uuid):
      | void
      | ProblemDetails<404>
      | ProblemDetails<500>
      | ProblemDetails<501>;
  }
}

namespace Analytics {
  /**
   * Describes information about a resource shape, including the metrics that are available for it.
   */
  @friendlyName("ResourceShapeWithMetrics")
  model ResourceShapeWithMetrics extends ProjectResourceShape {
    /**
     * The metrics that are available for this resource shape. This include statistical based on the metrics of the resources that are associated with this resource shape.
     */
    metrics: Metrics.MetricWithHistory[];
  }

  /**
   * Describes information about a project, including the metrics that are available for it.
   */
  @friendlyName("ProjectWithMetrics")
  model ProjectWithMetrics extends Project {
    /**
     * The metrics that are available for this project. This include statistical based on the metrics of the resources that are associated with this project.
     */
    metrics: {
      ...Metrics.MetricWithHistory;

      /**
       * The shape that has the biggest impact on the overall metrics of the project.
       */
      biggest_impact_resource_shape?: ProjectResourceShape;
    }[];
  }

  @friendlyName("ExternalProject")
  model ExternalProject {
    /**
     * The unique identifier of the project.
     */
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * Id of the system that the project belongs to.
     */
    @visibility(Lifecycle.Read, Lifecycle.Create, Lifecycle.Update)
    system_id: systemId;

    /**
     * The ID of the project in the external system.
     */
    @visibility(Lifecycle.Read, Lifecycle.Create, Lifecycle.Update)
    system_project_id: string;

    /**
     * List of resource shapes that are associated with this project.
     */
    @visibility(Lifecycle.Read, Lifecycle.Create, Lifecycle.Update)
    resource_shapes: ProjectResourceShape[];
  }

  @friendlyName("Project")
  model Project {
    /**
     * The ID of the project.
     */
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * The name of the project.
     */
    name: string;

    /**
     * The external project that are associated with this IQNECT project
     */
    external_projects: ExternalProject[];
  }

  @friendlyName("ProjectResourceShape")
  model ProjectResourceShape {
    /**
     * The ID of the resource shape.
     */
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * The system this resource shape belongs to.
     */
    @visibility(Lifecycle.Read)
    system_id: systemId;

    /**
     * A descriptor to uniquely identify this resource shape in the system.
     */
    @visibility(Lifecycle.Read, Lifecycle.Create, Lifecycle.Update)
    system_resource_shape_id: string;

    /**
     * The id of the normalized resource shape.
     */
    @visibility(Lifecycle.Read)
    resource_shape_id?: uuid;

    /**
     * A human-readable name for the resource shape.
     */
    @visibility(Lifecycle.Read, Lifecycle.Create, Lifecycle.Update)
    name: string;
  }

  /**
   * Endpoints related to managing the analysis dashboards
   */
  @tag("Analysis Dashboards")
  @route("/dashboards/analysis")
  @awsLambdaTarget("AnalysisDashboards")
  interface Dashboards {
    /**
     * Get a list of projects that the user has configured to monitor.
     *
     * Note that the user must be authenticated to access this endpoint, and the projects returned will be based on the user's configuration.
     */
    @get
    @route("projects")
    getProjects(): WrapArray<Project> | ProblemDetails<500>;

    /**
     * Get a list of projects that the user has configured to monitor.
     *
     * Note that the user must be authenticated to access this endpoint, and the projects returned will be based on the user's configuration.
     */
    @get
    @route("projects/{project_id}")
    getProject(
      /**
       * The ID of the project to retrieve.
       */
      @path project_id: uuid,
    ): Project | ProblemDetails<500> | ProblemDetails<404>;

    /**
     * Deletes a project from the user's configuration.
     *
     * Note that only if all users have deleted a project, continuous analysis on it will be disabled.
     */
    @delete
    @route("projects/{project_id}")
    deleteProject(
      /**
       * The ID of the project to delete.
       */
      @path project_id: uuid,
    ): void | ProblemDetails<404> | ProblemDetails<500>;

    /**
     * Create a new project to monitor.
     *
     * This will create a new project with the provided name and return the project object.
     * If the project already exists, it will return the existing project.
     */
    @post
    @route("projects")
    createProject(
      /**
       * The name of the project.
       */
      @body project: Project,
    ):
      | {
          @statusCode _: 201;
          @body project: Project;
        }
      | ProblemDetails<422>
      | ProblemDetails<400>
      | ProblemDetails<500>;

    /**
     * Update the configuration of a project, including the resource shapes that are associated with it.
     */
    @patch(#{ implicitOptionality: true })
    @route("projects/{project_id}")
    updateProject(@path project_id: uuid, @body project: Project):
      | {
          @body project: Project;
        }
      | ProblemDetails<422>
      | ProblemDetails<400>
      | ProblemDetails<404>
      | ProblemDetails<500>;

    /**
     * **Deprecated**: Use projects/{project_id}/resource-shapes/{resource_shape_id}/metrics instead.
     * Retrieve the metrics associated with a resource shape in a project
     */
    #deprecated "Use projects/{project_id}/resource-shapes/{resource_shape_id}/metrics instead."
    @route("projects/{project_id}/resource_shapes/{resource_shape_id}/metrics")
    @get
    getResourceShapeMetricsDeprecated(
      @path project_id: uuid,
      @path resource_shape_id: uuid,
    ): PermanentlyMovedResponse<"projects/{project_id}/resource-shapes/{resource_shape_id}/metrics">;

    /**
     * Retrieve the metrics associated with a resource shape in a project
     */
    @get
    @route("projects/{project_id}/resource-shapes/{resource_shape_id}/metrics")
    getResourceShapeMetrics(
      @path project_id: uuid,
      @path resource_shape_id: uuid,

      /**
       * The start of the time interval to query metrics for.
       */
      @query interval_start: utcDateTime,

      /**
       * The end of the time interval to query metrics for.
       */
      @query interval_end: utcDateTime,
    ): ResourceShapeWithMetrics | ProblemDetails<404> | ProblemDetails<500>;

    /**
     * Retrieve the metrics associated with a project.
     * Note that this will include the metrics of all the resource shapes associated with the project that the user has selected.
     */
    @get
    @route("projects/{project_id}/metrics")
    getProjectMetrics(
      @path project_id: uuid,

      /**
       * The start of the time interval to query metrics for.
       */
      @query interval_start: utcDateTime,

      /**
       * The end of the time interval to query metrics for.
       */
      @query interval_end: utcDateTime,
    ): ProjectWithMetrics | ProblemDetails<404> | ProblemDetails<500>;

    /**
     * **Deprecated**: Use projects/{project_id}/resource-shapes/{resource_shape_id}/resources instead.
     * Get a list of resources that match the provided filters and sorting options.
     * Note that this is a POST request in order to avoid issues with URL length, but it's not doing any changes on the data.
     */
    #deprecated "Use projects/{project_id}/resource-shapes/{resource_shape_id}/resources instead."
    @route("projects/{project_id}/resource_shapes/{resource_shape_id}/resources")
    @get
    queryResourcesDeprecated(
      @path project_id: uuid,
      @path resource_shape_id: uuid,
    ): PermanentlyMovedResponse<"projects/{project_id}/resource-shapes/{resource_shape_id}/resources">;

    /**
     * Get a list of resources that match the provided filters and sorting options.
     * Note that this is a POST request in order to avoid issues with URL length, but it's not doing any changes on the data.
     */
    @post
    @route("projects/{project_id}/resource-shapes/{resource_shape_id}/resources")
    queryResources(
      /**
       * The ID of the project to query resources for.
       */
      @path project_id: uuid,

      /**
       * The ID of the resource shape to query resources for.
       * Note that this represents an external resource shape id, containing implicitly the system id.
       */
      @path resource_shape_id: uuid,

      @body data: {
        /**
         * The start of the time interval to query metrics for.
         */
        interval_start: utcDateTime;

        /**
         * The end of the time interval to query metrics for.
         */
        interval_end: utcDateTime;

        /**
         * List of resources (comma separated) for which to get the metrics for
         */
        resources?: Metrics.ExternalResource[];
      },
    ): WrapArray<{
      ...Metrics.ExternalResource;
      metrics: Metrics.MetricWithHistory[];
    }> | ProblemDetails<500> | ProblemDetails<404>;
  }
}

namespace Others {
  /**
   * Default route for the OPTIONS method, used
   * by the AWS API Gateway to handle CORS requests.
   */
  @options
  @route("{proxy+}")
  @awsLambdaTarget("CORSOPTIONS")
  @tag("Others")
  @useAuth(NoAuth)
  op CORSOptions(@path `proxy+`: string): {
    @header `Access-Control-Allow-Origin`: string;
    @header `Access-Control-Allow-Methods`: string;
    @header `Access-Control-Allow-Headers`: string;
  };

  /**
   * Used generate an url that the client can use to upload a file to the storage.
   * This can later be used to specify the file instead of the actual content of a request.
   * A signed URL is returned that can be used to upload a file to the storage.
   * This URL is valid for a limited time and can only be used to upload a single file.
   */
  @post
  @route("/storage/upload-url")
  @awsLambdaTarget("StorageManagement")
  @tag("Others")
  op generateUploadUrl(): {
    /**
     * Unique identifier for the file, that is used to later reference the it.
     */
    key: uuid;

    /**
     * The signed URL that can be used to upload the file.
     */
    url: string;
  } | ProblemDetails<500>;

  /**
   * Used to download a file from the storage.
   * A signed URL is returned that can be used to download a file from the storage.
   * This URL is valid for a limited time and can only be used to download a single file.
   */
  @get
  @route("/storage/download-url")
  @awsLambdaTarget("StorageManagement")
  @tag("Others")
  op generateDownloadUrl(
    /**
     * The unique identifier for the file, that was used to upload the it.
     */
    @query key: string,
  ): {
    /**
     * The signed URL that can be used to download the file.
     */
    url: string;
  } | ProblemDetails<404> | ProblemDetails<500>;
}

namespace Permissions {
  alias entity_type =
    | "*"
    | "tenant"
    | "system"
    | "user"
    | "project"
    | "group"
    | "vocabulary_term"
    | "ResourceShape"
    | "ResourceShapeExternalMapping"
    | "AIPromptTemplate"
    | "AISnippet";

  /**
   * An entity for the permission management.
   * If the entity is `all`, it means that the permission applies to all entities.
   */
  alias permission_entity_id = uuid | "all" | "*" | "";

  /**
   * EntityPermission represents a permission for a user or group to perform an action on a entity.
   **/
  @friendlyName("EntityPermission")
  model EntityPermission {
    /**
     * Unique identifier for the action, used for logging and auditing.
     **/
    @key
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * Optional identifier of the user this action is assigned to. Either userId or groupId must be set.
     **/
    @visibility(Lifecycle.Read)
    user?: Users.UserReference;

    /**
     * Optional identifier of the group this action is assigned to. Either userId or groupId must be set.
     **/
    @visibility(Lifecycle.Read)
    group?: Groups.GroupReference;

    /**
     * Optional identifier of the user this action is assigned to. Either userId or groupId must be set.
     **/
    @visibility(Lifecycle.Create)
    user_id?: string;

    /**
     * Optional identifier of the group this action is assigned to. Either userId or groupId must be set.
     **/
    @visibility(Lifecycle.Create)
    group_id?: string;

    /**
     * The specific action the user or group is authorized to perform, e.g., 'read', 'update'. Supports '*' as a wildcard.
     **/
    @visibility(Lifecycle.Read, Lifecycle.Create)
    action: string;

    /**
     * The type of entity the action is being performed on, e.g., "system", "tenant", "project", "user", or "global".
     * This is used to determine the scope of the permission.
     **/
    @visibility(Lifecycle.Read, Lifecycle.Create)
    entity_type: entity_type;

    /**
     * The unique identifier of the entity the action is being performed on.
     * If the entity is "*", it means that the permission applies to all entities of this type.
     **/
    @visibility(Lifecycle.Read, Lifecycle.Create)
    entity_id: permission_entity_id;

    /**
     * The tenant ID that this permission applies to.
     **/
    @visibility(Lifecycle.Read)
    tenant_id: uuid;

    /**
     * Timestamp indicating when this action was created.
     **/
    @visibility(Lifecycle.Read)
    created_on: utcDateTime;

    /**
     * Reference to the user who created this action.
     **/
    @visibility(Lifecycle.Read)
    created_by: Users.UserReference;

    /**
     * Optional expiration date for this action. Null means it never expires.
     **/
    @visibility(Lifecycle.Read, Lifecycle.Create, Lifecycle.Update)
    expires_on?: utcDateTime;

    /**
     * Specifies if this permission was in fact inherited from an upper level (via a wildcard)
     */
    @visibility(Lifecycle.Read)
    inherited?: boolean;
  }

  /**
   * Represents a list of permissions for a user or group.
   */
  @friendlyName("UserGroupAccessList")
  model UserGroupAccessList {
    /**
     * The permissions that apply to the user or group directly.
     */
    self: EntityPermission[];

    /**
     * The permissions that apply to the user or group through a group that the user or group is a member of.
     */
    inherited: {
      group: Groups.GroupReference;
      permissions: EntityPermission[];
    }[];
  }

  /**
   * Holds the outcome of an authorization check, including whether access
   * is allowed and the reasons for allowing or denying access, useful for logging.
   */
  @friendlyName("PolicyEvaluationResult")
  model PolicyEvaluationResult {
    /**
     * Indicates whether the user is authorized to perform the action on the entity.
     */
    allow: boolean;

    /**
     * If the action is not allowed, this field contains the reason for the denial.
     */
    reason?: string;

    /**
     * The permissions that were evaluated to make this decision.
     */
    permissions: UserGroupAccessList;
  }

  @route("/permissions")
  @tag("Permissions")
  @awsLambdaTarget("ManageEntityPermissions")
  interface RestEntityWithPermissions {
    /**
     * Redirect to the users endpoint for evaluating the current user's access.
     */
    @post
    @route("can-perform-action")
    canCurrentUserPerformAction(
    ): PermanentlyMovedResponse<"/users/me/can-perform-action"> | ProblemDetails<500> | ProblemDetails<501>;

    /**
     * Retrieves the list of entity types that support permissions.
     * Use these entity type names when interacting with the permissions APIs.
     */
    @route("valid-entity-types")
    @get
    getValidEntityTypes(): WrapArray<{
      /**
       * Entity type name that can be used inside the permissions APIs.
       */
      name: string;
    }>;

    /**
     * Retrieves a list of permissions for a specified entity.
     *
     * @param entity_id The unique identifier of the entity for which permissions are being requested. If the entity is "*", it means get the permissions for that apply to this entity collection.
     *
     * @returns An array containing all permissions that apply to the specified entity.
     */
    @route("/{entity_type}/{entity_id}")
    @get
    getPermissions(
      entity_type: entity_type,
      entity_id: permission_entity_id,
    ): WrapArray<EntityPermission>;

    /**
     * Retrieves a specific permission for a specified entity.
     *
     * @param entity_id The unique identifier of the entity associated with the permission.
     * @param permission_id The unique identifier of the specific permission to retrieve.
     *
     * @returns The details of the permission.
     * If the specified permission does not exist, an appropriate error is returned.
     */
    @route("/{entity_type}/{entity_id}/{permission_id}")
    @get
    getPermission(
      entity_type: entity_type,
      entity_id: permission_entity_id,
      permission_id: uuid,
    ): EntityPermission;

    /**
     * Creates a new permission for a user or group.
     **/
    @route("/{entity_type}/{entity_id}")
    @post
    createPermission(
      entity_type: entity_type,
      entity_id: permission_entity_id,
      @body data: EntityPermission,
    ): EntityPermission;

    /**
     * Updates an existing permission, specifically the expiration date.
     * Requires an `id` for the action and an `expiresOn` date.
     **/
    @route("/{entity_type}/{entity_id}/{permission_id}")
    @patch(#{ implicitOptionality: true })
    updatePermission(
      entity_type: entity_type,
      entity_id: permission_entity_id,
      permission_id: uuid,
      @body data: EntityPermission,
    ): EntityPermission;

    /**
     * Deletes a permission by its identifier.
     * Requires a `permission_id` for the action to delete.
     **/
    @route("/{entity_type}/{entity_id}/{permission_id}")
    @delete
    deletePermission(
      entity_type: entity_type,
      entity_id: permission_entity_id,
      permission_id: uuid,
    ): void;

    /**
     * Gets what are all the available actions that can be assigned to a user or group on this entity.
     *
     * @param entity_id The unique identifier of the entity for which permissions are being requested.
     * If the entity is `*`, it means get the actions for that apply to this entity collection.
     **/
    @route("/{entity_type}/{entity_id}/valid-actions")
    @get
    getValidActions(
      entity_type: entity_type,
      entity_id: permission_entity_id,
    ): WrapArray<{
      /**
       * Action name that can be used inside the Permission `action` field.
       **/
      name: string;
    }>;
  }
}

namespace Groups {
  /**
   * Describes a group, that already exists
   */
  @friendlyName("GroupReference")
  model GroupReference {
    /**
     * The ID of the group.
     */
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * The ID of the tenant that the group belongs to.
     */
    @visibility(Lifecycle.Read)
    tenantId: uuid;

    /**
     * The name of the group.
     */
    @visibility(Lifecycle.Read, Lifecycle.Create, Lifecycle.Update)
    name: string;
  }

  /**
   * Describes a group in the system.
   */
  @friendlyName("Group")
  model Group extends AuditableEntity {
    ...GroupReference;

    /**
     * The users that are part of this group.
     */
    @visibility(Lifecycle.Read)
    members: Users.UserReference[];

    @visibility(Lifecycle.Create, Lifecycle.Update)
    member_ids: uuid[];
  }

  /**
   * Endpoints related to managing groups
   */
  @tag("Groups")
  @route("/groups")
  @awsLambdaTarget("GroupManagement")
  interface Groups {
    /**
     * Get a list of all groups in the system.
     */
    @get
    @route("")
    getGroups(): WrapArray<Group> | ProblemDetails<500> | ProblemDetails<501>;

    /**
     * Get a specific group by ID.
     */
    @get
    @route("{group_id}")
    getGroup(
      /**
       * The ID of the group to retrieve.
       */
      @path group_id: uuid,
    ): Group | ProblemDetails<404> | ProblemDetails<500> | ProblemDetails<501>;

    /**
     * Update a group's information.
     */
    @patch(#{ implicitOptionality: true })
    @route("{group_id}")
    updateGroup(
      /**
       * The ID of the group to update.
       */
      @path group_id: uuid,

      /**
       * The new information for the group.
       */
      @body group: Group,
    ):
      | Group
      | ProblemDetails<404>
      | ProblemDetails<422>
      | ProblemDetails<500>
      | ProblemDetails<501>;

    /**
     * Create a new group in the system.
     */
    @post
    @route("")
    createGroup(
      /**
       * Information about the group
       */
      @body group: Group,
    ):
      | {
          @statusCode _: 201;
          @body group: Group;
        }
      | ProblemDetails<404>
      | ProblemDetails<422>
      | ProblemDetails<500>
      | ProblemDetails<501>;

    /**
     * Delete a group from the system.
     */
    @delete
    @route("{group_id}")
    deleteGroup(
      /**
       * The ID of the group to delete.
       */
      @path group_id: uuid,
    ): void | ProblemDetails<404> | ProblemDetails<500> | ProblemDetails<501>;

    @get
    @route("{group_id}/permissions")
    getGroupPermissions(
      /**
       * The ID of the group to retrieve permissions for.
       * Note that this only returns the permissions granted to the group directly,
       * as group nesting is not yet supported by the system.
       */
      @path group_id: uuid,
    ):
      | Permissions.UserGroupAccessList
      | ProblemDetails<404>
      | ProblemDetails<500>
      | ProblemDetails<501>;
  }
}
namespace ResourceShapes {
  /**
   * Represents a resource shape in the system.
   */
  @friendlyName("ResourceShape")
  model ResourceShape extends AuditableEntity {
    ...EffectiveResourceShape;

    /**
     * Unique identifier for the resource shape.
     */
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * The name of the resource shape.
     */
    name: string;

    /**
     * The id of the resource shape that represents the parent resource shape in the hierarchy.
     * This is used to create a hierarchy of resource shapes, where each resource shape can have a parent resource shape.
     * If this is not set, the resource shape is considered a root.
     *
     * During POST operations, these are the values:
     * - If the `parent_id` is set to null or missing from the request, the resource shape will be created as a root resource shape.
     * - If the `parent_id` is set to an existing resource shape, the resource shape will be created to have that resource shape as its parent.
     *
     * During PATCH operations, these are the values that are allowed:
     * - If the `parent_id` is set to null, the resource shape will be updated to be a root resource shape.
     * - If the `parent_id` is set to an existing resource shape, the resource shape will be updated to have that resource shape as its parent.
     * - If the `parent_id` is missing from the request, it will not be changed.
     */
    @visibility(Lifecycle.Create, Lifecycle.Update)
    parent_id?: uuid;

    /**
     * A list of resource shapes that are considered parents of this resource shape.
     * Ordered by hierarchy, where the first element is the root parent, descending to the immediate parent.
     */
    @visibility(Lifecycle.Read)
    parents: ResourceShapeReference[];

    /**
     * Short summary for the resource shape, usually expressed a single sentence.
     */
    title: string;

    /**
     * A longer description of the resource shape, which can include multiple paragraphs.
     */
    description: string;

    @visibility(Lifecycle.Read)
    effective_shape: EffectiveResourceShape;
  }

  /**
   * Represents the union of "local" declarations on a ResourceShape *plus* everything inherited from its ancestors.
   * Only the fields that are subject to inheritance live here. All other metadata (id, name, tenant, etc.) remain on the enclosing ResourceShape.
   */
  @friendlyName("EffectiveResourceShape")
  model EffectiveResourceShape {
    /**
     * Authoring / style rules that are applied to resources with this resource shape.
     */
    writing_rules: string;

    /**
     * List of properties that this shape has.
     */
    properties: ResourceShapeProperty[];
  }

  /**
   * Represents the cardinality of a property, following the [OSLC specification](https://open-services.net/specification/core/resource-shape/#occurs).
   */
  @friendlyName("PropertyOccurs")
  enum PropertyOccurs {
    /**
     * Exactly one value is required.
     */
    EXACTLY_ONE,

    /**
     * One or more values are required.
     */
    ONE_OR_MANY,

    /**
     * Zero or more values are allowed.
     */
    ZERO_OR_MANY,

    /**
     * Zero or one value is allowed.
     */
    ZERO_OR_ONE,
  }

  /**
   * Represents an [OSLC property constraint](https://open-services.net/specification/core/resource-shape/#property-constraints)
   * declared on a ResourceShape. Property constraints define the structure and validation rules for properties
   * that can be attached to resources of this shape.
   */
  @friendlyName("ResourceShapeProperty")
  model ResourceShapeProperty extends AuditableEntity {
    /**
     * **Name** of the property (short identifier).
     *
     * This is typically a simple identifier like `"status"`, `"priority"`, or `"description"`.
     * The full URI of the property is specified in the `property_definition` field.
     * Must be unique within the shape.
     */
    name: string;

    /**
     * **Full URI** ([RDF predicate](https://www.w3.org/TR/rdf11-concepts/#dfn-predicate)) of the property.
     *
     * This follows the [OSLC property definition pattern](https://open-services.net/specification/core/resource-shape/#property-definition).
     * Examples:
     * - `"http://purl.org/dc/terms/title"`
     * - `"http://open-services.net/ns/core#description"`
     * - `"http://example.com/vocabulary#priority"`
     */
    property_definition: string;

    /**
     * **Human-readable title** for the property.
     *
     * This is a short, user-friendly name displayed in user interfaces.
     * Examples: `"Title"`, `"Priority Level"`, `"Due Date"`
     */
    title: string;

    /**
     * **Rich-text description** of the property.
     *
     * This provides detailed information about the property's purpose, usage, and any special considerations.
     * Supports markdown formatting for rich documentation.
     */
    description: string;

    /**
     * **Cardinality** of the property, following the [OSLC occurs specification](https://open-services.net/specification/core/resource-shape/#occurs).
     *
     * Defines how many values are allowed/required for this property:
     * - `ExactlyOne`: Property must have exactly one value
     * - `OneOrMany`: Property must have at least one value, can have multiple
     * - `ZeroOrMany`: Property can have zero or more values
     * - `ZeroOrOne`: Property can have zero or one value
     */
    occurs: PropertyOccurs;

    /**
     * **Value type** representation, following [OSLC value type patterns](https://open-services.net/specification/core/resource-shape/#value-type).
     *
     * Common values include:
     * - `"STRING"`: Text values
     * - `"INTEGER"`: Whole numbers
     * - `"DECIMAL"`: Decimal numbers
     * - `"BOOLEAN"`: True/false values
     * - `"DATETIME"`: Date and time values
     * - `"RESOURCE"`: References to other resources
     *
     * **Note**: This attribute cannot be overridden during inheritance.
     */
    value_type: string;

    /**
     * **Read-only flag** indicating if the property is server-managed.
     *
     * When `true`, the property value is managed by the server and cannot be modified by clients.
     * This is useful for computed properties, audit fields, or system-generated identifiers.
     */
    read_only: boolean;

    /**
     * **UI visibility hint** for client applications.
     *
     * When `true`, suggests that this property should be hidden from normal user interface displays.
     * This is useful for internal properties that are not relevant for typical user interactions.
     */
    hidden: boolean;

    /**
     * **Maximum character limit** for STRING value types.
     *
     * When `value_type` is `"STRING"`, this defines the maximum number of characters allowed.
     * If not specified, no length limit is enforced.
     */
    max_size?: int32;

    /**
     * **Allowed values** constraint as a JSON array.
     *
     * When specified, restricts the property to only accept values from this predefined list.
     * The format depends on the `value_type`:
     * - For STRING: `["active", "inactive", "pending"]`
     * - For INTEGER: `[1, 2, 3, 5, 8]`
     * - For RESOURCE: `[{"uri": "http://example.com/resource1"}, {"uri": "http://example.com/resource2"}]`
     */
    allowed_values?: unknown;

    /**
     * **Default value** for the property as JSON.
     *
     * When a resource is created without specifying this property, this default value will be used.
     * The format must match the `value_type`:
     * - For STRING: `"default text"`
     * - For INTEGER: `42`
     * - For BOOLEAN: `true`
     * - For RESOURCE: `{"uri": "http://example.com/default-resource"}`
     */
    default_value?: unknown;

    /**
     * **Target shape ID** for resource-valued properties.
     *
     * When `value_type` is `"RESOURCE"`, this specifies the ResourceShape that values of this property must conform to.
     * This enables type checking and validation of nested resources.
     *
     * **Note**: This attribute cannot be overridden during inheritance.
     */
    target_value_shape_id?: uuid;

    /**
     * **ID of the resource shape** that this property belongs to.
     *
     * This is used to link the property back to its parent ResourceShape.
     */
    @visibility(Lifecycle.Read)
    inherited_from?: uuid;
  }

  /**
   * Represents a reference to a resource shape, typically used in contexts where only the ID and name are needed.
   */
  @friendlyName("ResourceShapeReference")
  model ResourceShapeReference {
    /**
     * The ID of the resource shape.
     */
    id: uuid;

    /**
     * The name of the resource shape.
     */
    name: string;
  }

  /**
   * Represents a property mapping that defines how a source property
   * from an external system maps to a target property in a resource shape.
   */
  @friendlyName("PropertyMapping")
  model PropertyMapping extends AuditableEntity {
    /**
     * Unique identifier for the property mapping.
     */
    @visibility(Lifecycle.Read)
    id?: uuid;

    /**
     * The ID of the mapping rule this property mapping belongs to.
     */
    @visibility(Lifecycle.Read)
    mapping_rule_id?: uuid;

    /**
     * Name of the property in the external system (e.g., "custom_field_123", "title").
     */
    source_property_name: string;

    /**
     * Name of the property in the IQNECT resource shape (maps to resource_shape_property.name).
     */
    target_property_name: string;

    /**
     * JSON object defining the transformation rules.
     * Supported types: "one_to_one", "uppercase", "lowercase", "value_map", "concatenate".
     */
    transformation: unknown;
  }

  /**
   * Represents an external mapping rule for a resource shape.
   */
  @friendlyName("ExternalMappingRule")
  model ExternalMappingRule extends AuditableEntity {
    /**
     * Unique identifier for the mapping rule.
     */
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * The ID of the resource shape this mapping rule belongs to.
     */
    resource_shape_id: uuid;

    /**
     * The ID of the system this mapping rule applies to.
     */
    system_id: uuid;

    /**
     * The priority of the mapping rule.
     */
    priority: int32;

    /**
     * The pattern used for the mapping rule.
     */
    pattern: string;

    /**
     * Field-level mappings between external system properties and resource shape properties.
     */
    property_mappings?: PropertyMapping[];
  }

  /**
   * Endpoints related to managing resource shapes and the external resource shape mapping rules.
   */
  @tag("Resource Shapes")
  @route("/resource-shapes")
  @awsLambdaTarget("ResourceShapeManagement")
  interface ResourceShapes {
    /**
     * Create a new resource shape.
     */
    @post
    @route("")
    addResourceShape(@body shape: ResourceShape): {
      @statusCode _: 201;
      @body shape: ResourceShape;
    } | ProblemDetails<400> | ProblemDetails<500>;

    /**
     * Get all resource shapes for the current tenant
     */
    @get
    @route("")
    getResourceShapes(
    ): WrapArray<ResourceShape> | ProblemDetails<400> | ProblemDetails<500>;

    /**
     * Get a specific resource shape by ID.
     */
    @get
    @route("{resource_shape_id}")
    getResourceShape(
      @path resource_shape_id: uuid,
    ): ResourceShape | ProblemDetails<404> | ProblemDetails<500>;

    /**
     * Update an existing resource shape.
     */
    @patch(#{ implicitOptionality: true })
    @route("{resource_shape_id}")
    updateResourceShape(
      /**
       * The ID of the resource shape to update.
       */
      @path resource_shape_id: uuid,

      /**
       * The new information for the resource shape.
       */
      @body resource_shape: ResourceShape,
    ):
      | ResourceShape
      | ProblemDetails<400>
      | ProblemDetails<404>
      | ProblemDetails<500>;

    /**
     * Delete a specific resource shape by ID.
     */
    @delete
    @route("{resource_shape_id}")
    deleteResourceShape(@path resource_shape_id: uuid): {
      @statusCode _: 204;
    } | ProblemDetails<404> | ProblemDetails<500>;

    /**
     * Create a new external mapping rule.
     */
    @post
    @route("mapping-rules")
    addExternalMappingRule(@body rule: ExternalMappingRule): {
      @statusCode _: 201;
      @body rule: ExternalMappingRule;
    } | ProblemDetails<400> | ProblemDetails<500>;

    /**
     * Get a specific external mapping rule by ID.
     */
    @get
    @route("mapping-rules/{mapping_rule_id}")
    getExternalMappingRule(
      @path mapping_rule_id: uuid,
    ): ExternalMappingRule | ProblemDetails<404> | ProblemDetails<500>;

    /**
     * Search for external mapping rules.
     * This can be used to find mapping rules based on system ID, resource shape ID, and/or mapping rule ID.
     * At least one of the parameters must be provided.
     * If mapping_rule_id is provided, it will be used to filter the results and ignore the other parameters.
     */
    @get
    @route("/mapping-rules")
    searchExternalMappingRules(
      @query system_id?: uuid,
      @query resource_shape_id?: uuid,
      @query mapping_rule_id?: uuid,
    ): WrapArray<ExternalMappingRule> | ProblemDetails<400> | ProblemDetails<500>;

    /**
     * Update an existing external mapping rule.
     */
    @patch(#{ implicitOptionality: true })
    @route("mapping-rules/{mapping_rule_id}")
    updateExternalMappingRule(
      @path mapping_rule_id: uuid,
      @body rule: ExternalMappingRule,
    ):
      | ExternalMappingRule
      | ProblemDetails<400>
      | ProblemDetails<404>
      | ProblemDetails<500>;

    /**
     * Delete a specific external mapping rule by ID.
     */
    @delete
    @route("mapping-rules/{mapping_rule_id}")
    deleteExternalMappingRule(@path mapping_rule_id: uuid): {
      @statusCode _: 204;
    } | ProblemDetails<404> | ProblemDetails<500>;
  }
}

namespace AIConfiguration {
  /**
   * Defines the external resource shape that an AI prompt template applies to
   */
  @friendlyName("PromptTemplateAppliesTo")
  model PromptTemplateAppliesTo {
    /**
     * The resource shape this prompt applies to
     */
    from: string;

    /**
     * Specifies that this prompt is used to decompose the "from" to a different resource shape, if applicable
     */
    decomposeTo?: string;
  }

  /**
   * The type of AI prompt template, describing the context of the prompt
   */
  @friendlyName("AIPromptTemplateType")
  enum AIPromptTemplateType {
    // All the refactor types are also AIPromptTemplateTypes
    ...Metrics.AIRefactorType,

    /** Template for quality analysis prompts */
    QUALITY: "QUALITY",

    /** Template for coverage analysis prompts */
    COVERAGE: "COVERAGE",

    /** A decomposition template */
    DECOMPOSITION: "DECOMPOSITION",

    /** Template for image description prompts */
    DESCRIBE_IMAGES: "DESCRIBE_IMAGES",
  }

  /**
   * AI Prompt Template for storing AI prompts
   */
  @friendlyName("AIPromptTemplate")
  model AIPromptTemplate extends AuditableEntity {
    /**
     * Unique identifier for each AI prompt template
     */
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * Identifier of the tenant
     */
    @visibility(Lifecycle.Read)
    tenant_id: uuid;

    /**
     * Identifier of the AI provider to use for this template.
     * When not provided, system default provider will be used.
     */
    provider_id?: uuid;

    /**
     * Type of the prompt template, describing the context of the prompt
     */
    type: AIPromptTemplateType;

    /**
     * System prompt text to send to the AI model.
     * The system prompt text may contain tag placeholders like:
     * - `{{Type}}`: The resource shape name of the current resource being processed
     * - `{{FromType}}`: The resource shape name of the resource being decomposed, if applicable
     * - `{{ToType}}`: The resource shape name of the resource being
     * - `{{Vocabulary}}`: Where to insert the vocabulary used within the resource shape, if applicable
     *
     * Additionally, snippets can also be referenced using this format:
     * | Scope you want | Placeholder form | What happens at expand time |
     * | --- | --- | --- |
     * | **Local-only** | `[[!snippet-name]]` | Look up `snippet-name` in the current tenant **only**. If it doesn’t exist, replace with an empty string. |
     * | **Global-only** | `[[#snippet-name]]` | Look up `snippet-name` in the system tenant **only**. If it doesn’t exist, replace with an empty string. |
     * | **Fallback (local → global)** | `[[snippet-name]]` | Look up in the current tenant first; if absent, fall back to system tenant; if still absent, replace with an empty string. |
     */
    system_prompt: string;

    /**
     * Additional configuration to merge into the provider request when this template is executed.
     */
    model_config?: {
      `model`?: string;
      ...Record<unknown>;
    };

    /**
     * Comma-separated list of fields to include in the prompt context, defaults to '*' for all fields
     */
    included_fields: string;

    /**
     * The external resource shape that this template applies to
     */
    applies_to: PromptTemplateAppliesTo;
  }

  /**
   * Reference to an AI snippet, used when creating/updating prompt templates
   */
  @friendlyName("AISnippetReference")
  model AISnippetReference {
    /**
     * Unique identifier for the snippet
     */
    id: uuid;
  }

  /**
   * AI Snippet for storing AI snippets
   */
  @friendlyName("AISnippet")
  model AISnippet extends AuditableEntity {
    /**
     * Unique identifier for each AI snippet
     */
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * Identifier of the tenant
     */
    @visibility(Lifecycle.Read)
    tenant_id: uuid;

    /**
     * Snippet name
     */
    name: string;

    /**
     * Snippet description
     */
    description: string;

    /**
     * Snippet content
     */
    content: string;
  }

  /**
   * Represents the type of AI provider.
   */
  @friendlyName("AIProviderType")
  enum AIProviderType {
    OPENAI: "OPENAI",
    IQNECT: "IQNECT",
  }

  @friendlyName("AIProviderOpenAIEmbedderConfig")
  model AIProviderOpenAIEmbedderConfig {
    /**
     * The model to use for OpenAI requests.
     */
    `model`: string;

    /**
     * The dimensions of the embeddings produced by the model.
     */
    dimensions: int32;
  }

  @friendlyName("AIProviderIqnectEmbedderConfig")
  model AIProviderIqnectEmbedderConfig {
    lambda_name: string;
    dense_model: string;
    sparse_model: string;
    dense_dimensions: int32;
    late_dimensions: int32;
  }

  /**
   * Configuration for AI providers. Contains provider-specific settings.
   */
  @friendlyName("AIProviderConfig")
  model AIProviderConfig {
    api_key?: string;
    url?: string;
    embedding: {
      supported: boolean;
      config?: AIProviderIqnectEmbedderConfig | AIProviderOpenAIEmbedderConfig;
    };
    llm: {
      supported: boolean;
      default_model?: string;
      config?: Record<unknown>;
    };
  }

  /**
   * Represents an AI provider configuration for a tenant.
   */
  @friendlyName("AIProvider")
  model AIProvider extends AuditableEntity {
    /**
     * Unique identifier for the AI provider
     */
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * Tenant that owns this provider
     */
    @visibility(Lifecycle.Read)
    tenant_id: uuid;

    /**
     * Human-readable name for this provider instance
     */
    name: string;

    /**
     * Description of the AI provider
     */
    description: string;

    /**
     * Type of the AI provider
     */
    type: AIProviderType;

    /**
     * Provider-specific configuration
     */
    config: AIProviderConfig;
  }

  /**
   * Endpoints related to AI configuration
   */
  @tag("AI Configuration")
  @route("/ai-configuration")
  @awsLambdaTarget("AIConfiguration")
  @useAuth(BearerAuth | SystemLoginOauth | APIGWAuthorizer)
  interface AIConfigurationInterface {
    /**
     * Create a new AI prompt template for the tenant
     */
    @post
    @route("/prompt-templates")
    createPromptTemplate(
      /**
       * The prompt template data to create
       */
      @body template: AIPromptTemplate,
    ):
      | {
          @statusCode _: 201;
          @body template: AIPromptTemplate;
        }
      | ProblemDetails<400>
      | ProblemDetails<422>
      | ProblemDetails<500>;

    /**
     * Get a specific AI prompt template by ID
     */
    @get
    @route("/prompt-templates/{templateId}")
    getPromptTemplate(
      /**
       * The ID of the prompt template to retrieve
       */
      @path templateId: uuid,
    ): AIPromptTemplate | ProblemDetails<404> | ProblemDetails<500>;

    /**
     * Update an existing AI prompt template
     */
    @patch(#{ implicitOptionality: true })
    @route("/prompt-templates/{templateId}")
    updatePromptTemplate(
      /**
       * The ID of the prompt template to update
       */
      @path templateId: uuid,

      /**
       * The updated prompt template data
       */
      @body template: AIPromptTemplate,
    ):
      | AIPromptTemplate
      | ProblemDetails<400>
      | ProblemDetails<404>
      | ProblemDetails<422>
      | ProblemDetails<500>;

    /**
     * Delete an AI prompt template
     */
    @delete
    @route("/prompt-templates/{templateId}")
    deletePromptTemplate(
      /**
       * The ID of the prompt template to delete
       */
      @path templateId: uuid,
    ): void | ProblemDetails<404> | ProblemDetails<500>;

    /**
     * List all AI prompt templates for the current tenant
     */
    @get
    @route("/prompt-templates")
    listPromptTemplates(): WrapArray<AIPromptTemplate> | ProblemDetails<500>;

    /**
     * Get the AI prompt template that should be used for the provided item type, inside the current tenant.
     * This endpoint matches the repository interface GetTemplateForType method.
     */
    @get
    @route("/prompt-templates/for-type")
    getTemplateForType(
      /**
       * The type of template to retrieve
       */
      @query template_type: AIPromptTemplateType,

      /**
       * The resource shape this prompt applies to
       */
      @query applies_to_from: string,

      /**
       * Optional: Specifies that this prompt is used to decompose to a different resource shape
       */
      @query applies_to_decompose_to?: string,
    ): AIPromptTemplate | ProblemDetails<404> | ProblemDetails<500>;

    /**
     * Create a new AI snippet for the tenant
     */
    @post
    @route("/snippets")
    createSnippet(
      /**
       * The snippet data to create
       */
      @body snippet: AISnippet,
    ):
      | {
          @statusCode _: 201;
          @body snippet: AISnippet;
        }
      | ProblemDetails<400>
      | ProblemDetails<422>
      | ProblemDetails<500>;

    /**
     * Get a specific AI snippet by ID
     */
    @get
    @route("/snippets/{snippetId}")
    getSnippet(
      /**
       * The ID of the snippet to retrieve
       */
      @path snippetId: uuid,
    ): AISnippet | ProblemDetails<404> | ProblemDetails<500>;

    /**
     * Update an existing AI snippet
     */
    @patch(#{ implicitOptionality: true })
    @route("/snippets/{snippetId}")
    updateSnippet(
      /**
       * The ID of the snippet to update
       */
      @path snippetId: uuid,

      /**
       * The updated snippet data
       */
      @body snippet: AISnippet,
    ):
      | AISnippet
      | ProblemDetails<400>
      | ProblemDetails<404>
      | ProblemDetails<422>
      | ProblemDetails<500>;

    /**
     * Delete an AI snippet
     */
    @delete
    @route("/snippets/{snippetId}")
    deleteSnippet(
      /**
       * The ID of the snippet to delete
       */
      @path snippetId: uuid,
    ): void | ProblemDetails<404> | ProblemDetails<500>;

    /**
     * List all AI snippet for the current tenant, including system snippets
     * Note that this will return both the tenant-specific snippets and the global system snippets.
     * They can be distinguished by checking the `tenant_id` field:
     * - Tenant-specific snippets will have the `tenant_id` set to the current tenant's ID.
     * - Global system snippets will have the `tenant_id` set to the system tenant ID (`1a9e1c1e-7a5e-4a7e-8b0e-15e50a5e905e`)
     */
    @get
    @route("/snippets")
    listSnippets(): WrapArray<AISnippet> | ProblemDetails<500>;

    /**
     * List all AI providers for the authenticated tenant
     */
    @get
    @route("/providers")
    listProviders(): WrapArray<AIProvider> | ProblemDetails<500>;

    /**
     * Create a new AI provider
     */
    @post
    @route("/providers")
    createProvider(@body provider: AIProvider):
      | {
          @statusCode _: 201;
          @body provider: AIProvider;
        }
      | ProblemDetails<400>
      | ProblemDetails<409>
      | ProblemDetails<500>;

    /**
     * Get a specific AI provider by ID
     */
    @get
    @route("/providers/{provider_id}")
    getProvider(
      @path provider_id: uuid,
    ): AIProvider | ProblemDetails<404> | ProblemDetails<500>;

    /**
     * Update an existing AI provider
     */
    @patch(#{ implicitOptionality: true })
    @route("/providers/{provider_id}")
    updateProvider(@path provider_id: uuid, @body provider: AIProvider):
      | AIProvider
      | ProblemDetails<400>
      | ProblemDetails<404>
      | ProblemDetails<500>;

    /**
     * Delete an AI provider
     */
    @delete
    @route("/providers/{provider_id}")
    deleteProvider(@path provider_id: uuid):
      | void
      | ProblemDetails<404>
      | ProblemDetails<409>
      | ProblemDetails<500>;
  }
  /**
   * Complete vocabulary term data
   */
  @friendlyName("VocabularyTerm")
  model VocabularyTerm extends AuditableEntity {
    /**
     * Unique identifier for the vocabulary term
     */
    @visibility(Lifecycle.Read, Lifecycle.Update)
    id: uuid;

    /**
     * The tenant ID this term belongs to
     */
    @visibility(Lifecycle.Read)
    tenant_id: uuid;

    /**
     * The term text
     */
    term: string;

    /**
     * The definition of the term
     */
    definition: string;
  }

  /**
   * Request to add vocabulary terms
   */
  @friendlyName("AddVocabularyTermsRequest")
  model AddVocabularyTermsRequest {
    /**
     * List of terms to add
     */
    terms: VocabularyTerm[];
  }

  /**
   * Response containing vocabulary terms
   */
  @friendlyName("GetVocabularyTermsResponse")
  model GetVocabularyTermsResponse {
    /**
     * The list of vocabulary terms
     */
    terms: VocabularyTerm[];
  }

  /**
   * Endpoints related to vocabulary term management
   */
  @tag("AI Configuration")
  @route("/ai-configuration/vocabularies/default")
  @awsLambdaTarget("VocabularyManagement")
  interface Vocabulary {
    /**
     * Add new vocabulary terms to the system
     * If a term already exists, it will be updated with the new definition.
     * This endpoint is idempotent, meaning calling it multiple times with the same terms will not create duplicates.
     */
    @post
    @route("/terms")
    addVocabularyTerms(@body request: AddVocabularyTermsRequest): {
      @statusCode _: 204;
    } | ProblemDetails<400> | ProblemDetails<500>;

    /**
     * Get vocabulary terms with optional pagination
     */
    @get
    @route("/terms")
    getVocabularyTerms(
      @query limit?: int32,
      @query offset?: int32,
    ): GetVocabularyTermsResponse | ProblemDetails<400> | ProblemDetails<500>;

    /**
     * Update an existing vocabulary term
     */
    @patch(#{ implicitOptionality: true })
    @route("/terms")
    updateVocabularyTerm(@body request: VocabularyTerm):
      | {
          @statusCode _: 204;
        }
      | ProblemDetails<400>
      | ProblemDetails<404>
      | ProblemDetails<500>;
  }
}

/**
 * Endpoints related to document analysis and management.
 */
@route("/documents")
@tag("Documents")
namespace Documents {
  /**
   * Represents the parsed document structure with hierarchical elements
   */
  @friendlyName("DocumentStructureResponse")
  model DocumentStructureResponse {
    /**
     * The overall title of the document, usually the file name
     */
    title: string;

    /**
     * Total number of pages in the document
     */
    page_count: int32;

    /**
     * Describes the interval (range) of the document that was parsed.
     */
    bounds: DocumentBounds;

    /**
     * The type of document. TBD on what it is, and how it should be used.
     */
    type?: string;

    /**
     * The contents of the document
     */
    elements: Element[];

    /**
     * Reference to the processed file, if applicable
     */
    file_reference?: string;
  }

  /**
   * Represents the bounds/range of pages that were parsed
   */
  @friendlyName("DocumentBounds")
  model DocumentBounds {
    /**
     * Where the parsing has started, inclusive
     */
    page_start: int32;

    /**
     * Where the parsing has ended, inclusive
     */
    page_end: int32;
  }

  /**
   * Represents a hierarchical element within the parsed document
   */
  @friendlyName("Element")
  model Element {
    /**
     * An HTML string representative of the element
     */
    title: string;

    /**
     * An HTML string representative of the element
     */
    contents?: string;

    /**
     * A list of elements that are children
     */
    elements?: Element[];

    /**
     * Sources in the document where the element was found
     */
    sources?: ElementSource[];
  }

  /**
   * Represents a single source location of an element in the document
   */
  @friendlyName("ElementSource")
  model ElementSource {
    /**
     * The page number where the element was found
     */
    page: int32;

    /**
     * The coordinates on the page where the element was found.
     * A 4‑tuple [x0, y0, x1, y1] in PDF coordinates representing a single bounding rectangle.
     */
    bounds: float64[];
  }

  /**
   * Arguments for configuring document processing tasks
   */
  @friendlyName("DocumentStructureArguments")
  model DocumentStructureArguments {
    /**
     * Custom title for the processed document
     */
    title?: string;

    /**
     * Starting page number (1-based) for processing a specific page range
     */
    start_page?: int32;

    /**
     * Ending page number (1-based) for processing a specific page range
     */
    end_page?: int32;

    /**
     * Whether to exclude images from the processed output
     */
    exclude_images?: boolean;

    /**
     * Whether to attempt to use OCR before processing the file.
     * Note that this will massively increase processing time.
     */
    enable_ocr?: boolean;

    /**
     * Languages to use for OCR, if enabled and document structure parsing.
     * Note that multiple languages can be specified, but it's not recommended to use more than 2-3 at a time.
     */
    document_languages?: ("eng" | "fra" | "spa" | "ita" | "deu" | "rus")[];

    /**
     * Enable the deep learning assist feature for better document structure recognition.
     * Generates better tables and lists usually.
     * Note that this will increase processing time and cost.
     */
    enable_deep_learning_assist?: boolean;

    /**
     * Disable the flattener feature to simplify complex layouts.
     * This may be useful for documents where bad results are produced
     */
    disable_flattener?: boolean;

    /**
     * The password for the document, if it is password-protected.
     * Note that this only supported for PDF documents at this time.
     */
    document_password?: string;
  }

  /**
   * Request payload for processing a document
   */
  @friendlyName("DocumentTask")
  model DocumentTask {
    /**
     * Unique identifier for the document processing task.
     */
    @visibility(Lifecycle.Read)
    id: uuid;

    /**
     * Reference to where the original file is stored, representing the `key` returned by the `/storage/upload-url` endpoint.
     */
    storage_key: string;

    /**
     * The name of the document file as it was uploaded.
     */
    file_name: string;

    /**
     * The system ID this document parsing started from.
     */
    system_id: uuid;

    /**
     * MIME type of the uploaded file. Currently only PDF and MSOffice (word/powerpoint) files are supported
     */
    file_type:
      | "application/pdf"
      | "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
      | "application/vnd.openxmlformats-officedocument.presentationml.presentation"
      | "application/msword"
      | "application/vnd.ms-powerpoint";

    /**
     * Description of the task that should be performed on the document.
     * Currently only DOCUMENT_STRUCTURE is supported.
     */
    task_type: "DOCUMENT_STRUCTURE";

    /**
     * Status of the PDF processing task.
     * Note the state diagram:
     * ```
     * [PENDING] --> [IN_PROGRESS] --> [COMPLETED]
     *                     |
     *                     v
     *                  [FAILED]
     * ```
     */
    @visibility(Lifecycle.Read)
    status: "PENDING" | "IN_PROGRESS" | "COMPLETED" | "FAILED";

    /**
     * When the task transitioned into the `IN_PROGRESS` state. Present only after it starts processing.
     */
    @visibility(Lifecycle.Read)
    started_on?: utcDateTime;

    /**
     * The result of performing the task, present only if status is `COMPLETED`.
     */
    @visibility(Lifecycle.Read)
    response?: {
      storage_key: string;
    };

    /**
     * Any error messages, present only if status is `FAILED`.
     */
    @visibility(Lifecycle.Read)
    errors?: string;

    /**
     * Optional arguments to configure task processing (e.g., page ranges, processing options).
     */
    arguments?: DocumentStructureArguments;
  }

  /**
   * Initiates a task for processing a document.
   * The status of the task can be checked using the `/documents/tasks/{task_id}` endpoint.
   * Uses `generateUploadUrl` defined globally to obtain presigned URL.
   */
  @post
  @route("tasks")
  @awsLambdaTarget("DocumentManagement")
  op createDocumentTask(
    @body body: DocumentTask,
  ): DocumentTask | ProblemDetails<400> | ProblemDetails<500>;

  /**
   * Gets the status of a previously submitted document processing task.
   * If the task is completed, the task response will be included.
   */
  @get
  @route("tasks/{task_id}")
  @awsLambdaTarget("DocumentManagement")
  op getDocumentTask(@path task_id: uuid): DocumentTask | ProblemDetails<404>;
}

/**
 * A UUID string, commonly used to identify entities in the system.
 */
@format("uuid")
scalar uuid extends string;

/**
 * The unique identifier of a system in the platform. The system must exist.
 */
scalar systemId extends uuid;

/**
 * Base error response model as defined in RFC 7807 Problem Details for HTTP APIs.
 */
@error
model ProblemDetails<Status> {
  @header("Content-Type") contentType: "application/problem+json";

  /**
   * A URI reference [RFC3986] that identifies the problem type.
   */
  type: string;

  /**
   * A short, human-readable summary of the problem type.
   */
  title?: string;

  /**
   * The HTTP status code for this occurrence of the problem.
   */
  @statusCode
  status?: Status;

  /**
   * A human-readable explanation specific to this occurrence of the problem.
   */
  detail?: string;

  /**
   * A URI reference that identifies the specific occurrence of the problem.
   */
  instance?: string;
}

/**
 * The URL of the requested resource has been changed permanently. The new URL is given in the response.
 */
model PermanentlyMovedResponse<Location> {
  @statusCode
  status: 301;

  /**
   * The Location header contains the URL this request should be made to.
   */
  @header("Location") location: Location;
}

/**
 * The output of any endpoint that needs to return a list of items.
 */
model WrapArray<T> {
  data: T[];
}

// Model for a single filter condition
model FilterCondition<F> {
  field: F; // Field to apply the filter on
  type:
    | "EQ"
    | "NE"
    | "GT"
    | "LT"
    | "GE"
    | "LE"
    | "IN"
    | "NOT_IN"
    | "LIKE"
    | "NOT_LIKE";
  value: string | float | string[] | float[]; // Value(s) for the condition
}

// Model for a nested filter group
@friendlyName("{name}FilterGroup", F)
model FilterGroup<F> {
  type: "AND" | "OR"; // Logical type for combining conditions or groups
  conditions?: (FilterCondition<F> | FilterGroup<F>)[]; // Array of filter conditions
}

// Model for sorting options
model SortOption<S> {
  field: S; // Field to sort by
  direction: "ASC" | "DESC"; // Sorting direction
}

// Describes a set of filters and sorting options
model FilterAndSorterParams<F, S> {
  filters?: FilterCondition<F> | FilterGroup<F>; // Nested filters
  sorts?: SortOption<S>[]; // Array of sorting options
}

/**
 * Base model for all entities that are auditable, and have information about when they were created and last modified.
 */
model AuditableEntity {
  /**
   * When the entity was created
   */
  @visibility(Lifecycle.Read)
  created_on: utcDateTime;

  /**
   * When the entity was last modified
   */
  @visibility(Lifecycle.Read)
  modified_on: utcDateTime;

  /**
   * Reference to the user that created the entity
   */
  @visibility(Lifecycle.Read)
  created_by: Users.UserReference;

  /**
   * Reference to the user that last modified the entity
   */
  @visibility(Lifecycle.Read)
  modified_by: Users.UserReference;
}

/**
 * Specifies which AWS Lambda function to use for a target operation.
 */
extern dec awsLambdaTarget(
  target: TypeSpec.Reflection.Operation | TypeSpec.Reflection.Interface,
  lambda: valueof string
);

/**
 * Specifies which AWS Lambda function to authenticate the request with.
 */
extern dec awsMock(target: TypeSpec.Reflection.Operation, statusCode: integer);

/**
 * Specifies the AWS Gateway response for rest API
 */
extern dec awsGatewayResponseDEFAULT(target: TypeSpec.Reflection.Namespace);

/**
 * Specifies the minimum compression size for the AWS Gateway.
 * @param size The minimum size in bytes for compression to be applied, in bytes.
 */
extern dec awsGatewayMinimumCompressionSize(
  target: TypeSpec.Reflection.Namespace,
  size: integer
);

/**
 * Specifies which AWS Lambda function to authenticate the request with.
 */
extern dec awsAuthorizer(
  target: TypeSpec.Reflection.Model,
  lambda: valueof string
);

/**
 * Adds support for the OPTIONS method to the operation.
 * This is not yet supported by the Typespec compiler, so we need to add it manually.
 * See https://github.com/microsoft/typespec/issues/2866
 * Additionally, patch-package is used to apply the fix to the generated code.
 */
extern dec options(target: TypeSpec.Reflection.Operation);
