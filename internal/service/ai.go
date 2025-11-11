package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"iqnect.ai/api/internal/constants"
	"iqnect.ai/api/internal/service/dto"

	"iqnect.ai/api/internal/authz"
	rulemapping "iqnect.ai/api/internal/regexmapper"

	"github.com/go-playground/validator/v10"

	"github.com/google/uuid"
	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/crypto"
	"iqnect.ai/api/internal/dispatch"
	"iqnect.ai/api/internal/embedding"
	"iqnect.ai/api/internal/llm"
	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/qdrant"
	"iqnect.ai/api/internal/queue"
	"iqnect.ai/api/internal/repository"
	"iqnect.ai/api/internal/storage"
)

const (
	// DefaultAsyncRequestTimeout is the default timeout that we are waiting for an existing async request to complete before we return the async request ID
	DefaultAsyncRequestTimeout = 28 * time.Second
	// DefaultWaitPollingInterval is the default wait time between polling attempts for a completed async request
	DefaultWaitPollingInterval = 500 * time.Millisecond
	// MaxWaitPollingInterval is the maximum wait time between polling attempts for a completed async request
	MaxWaitPollingInterval = 5 * time.Second
	// WaitBackoffMultiplier is the multiplier for the wait in the polling loop for a completed async request
	WaitBackoffMultiplier = 1.5
	// DefaultAITaskCompletionSlack is the time we wait after a task timeouts to ensure that we can also commit any finalization work to the database
	DefaultAITaskCompletionSlack = 2 * time.Second
	// MaxPendingAITaskAge is the maximum age of a pending AI task before it is considered stale and can be cleaned up
	MaxPendingAITaskAge = 11 * time.Minute
)

type AIService struct {
	qdrant             qdrant.Client
	indexQueue         queue.Queue[*dto.IndexResourceRequest]
	aiTaskDispatcher   dispatch.Dispatcher[*dto.AITaskQueueItem]
	repo               repository.EntitiesRepository
	externalRuleMapper *rulemapping.RegexMapper
	systemCrypto       crypto.Encryptor
	validate           *validator.Validate
	storage            storage.Storage
	llmAudit           llm.AuditCallback
}

type aiAnalysisAuditData struct {
	PromptTemplateID uuid.UUID       `json:"prompt_template_id"`
	AppliesTo        model.AppliesTo `json:"applies_to"`
}

// SetQdrant sets the qdrant client for the service
func (s *AIService) SetQdrant(qdrant qdrant.Client) {
	s.qdrant = qdrant
}

func (s *AIService) GetStorage() storage.Storage {
	return s.storage
}

func NewAIService(qdrant qdrant.Client, indexQueue queue.Queue[*dto.IndexResourceRequest], aiTaskDispatcher dispatch.Dispatcher[*dto.AITaskQueueItem], systemCrypto crypto.Encryptor, storage storage.Storage, repo repository.EntitiesRepository, auditCb llm.AuditCallback) *AIService {

	service := &AIService{
		qdrant:             qdrant,
		indexQueue:         indexQueue,
		aiTaskDispatcher:   aiTaskDispatcher,
		validate:           internal.GetValidate(),
		systemCrypto:       systemCrypto,
		storage:            storage,
		repo:               repo,
		externalRuleMapper: rulemapping.NewRegexMapper(repo),
		llmAudit:           auditCb,
	}

	return service
}

// getOrCreateExternalResourceShape will attempt to get the external resource shape for the given system resource id. If it does not exist, it will create it.
func (s *AIService) getOrCreateExternalResourceShape(ctx context.Context, systemShape dto.SystemResourceShape, systemID uuid.UUID) (*model.ExternalResourceShape, *model.ResourceShape, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "getOrCreateExternalResourceShape")

	ers, rs, err := helperGetOrCreateExternalResourceShape(ctx, *s.externalRuleMapper, s.repo, systemShape, constants.UnknownProjectID, systemID)
	if err != nil {
		logger.Error("error getting or creating external resource shape", "error", err.Error(), "system_shape_id", systemShape.ID)
		return nil, nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error getting or creating external resource shape", err)
	}
	return ers, rs, nil
}

func (s *AIService) Refactor(ctx context.Context, req *dto.AIRefactorRequest) (*dto.AIRefactorResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "Refactor")
	principal := internal.GetPrincipalFromContext(ctx)

	// Check if the user has the required permissions to use AI Debugging
	if internal.IsAITrace(ctx) || internal.IsAIDryRun(ctx) {
		if err := principal.AssertCanDoAction(authz.TenantAIActionsDebug, authz.Entity{
			ID:       principal.TenantID.String(),
			Type:     authz.TenantEntity,
			TenantID: principal.TenantID,
		}, logger); err != nil {
			logger.Error("user does not have permission to use AI Debugging", "error", err.Error())
			return nil, err
		}
	}

	if err := s.assetUserCanDoActionOnSystem(ctx, req.SystemID, authz.SystemAIRefactor); err != nil {
		return nil, err
	}
	go auditFeature(ctx, s.repo, RefactorFeature, map[string]string{"resource_shape": req.Resource.ResourceShape.Name, "refactor_type": string(req.Type)})

	// In dry run mode, skip all async logic and execute directly
	if internal.IsAIDryRun(ctx) {
		logger.Info("dry run mode - executing refactor directly without async logic")
		return s.executeRefactor(ctx, req)
	}

	// Handle async request lifecycle (check existing, create if needed)
	asyncReq, err := s.handleAsyncRequest(ctx, req, model.AsyncRefactorTask)
	if err != nil {
		logger.Error("error handling async request", "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error handling async request")
	}

	switch {
	case asyncReq.IsFailed():
		logger.Error("async refactor request has failed", "task_id", asyncReq.ID)
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "async refactor request has failed", errors.New(*asyncReq.ErrorDetail))
	case asyncReq.IsResolved():
		return s.parseAsyncRefactorResponse(ctx, asyncReq)
	case asyncReq.IsInProgress() || asyncReq.IsPending():
		if internal.IsAIAsynchronous(ctx) {
			logger.Info("async refactor request is still in flight", "task_id", asyncReq.ID, "status", asyncReq.Status)
			return &dto.AIRefactorResponse{
				AsyncTaskID: &asyncReq.ID,
			}, nil
		}
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "async refactor request is still in flight")
	}
	// If we reach here, the async request is neither resolved, pending, nor failed - this should not happen
	logger.Error("async analysis request is in unknown state", "task_id", asyncReq.ID, "status", asyncReq.Status)
	return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "async analysis request is in unknown state")
}

// executeRefactor performs the actual refactor logic
func (s *AIService) executeRefactor(ctx context.Context, req *dto.AIRefactorRequest) (*dto.AIRefactorResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "executeRefactor")
	principal := internal.GetPrincipalFromContext(ctx)

	templateTypeMap := map[dto.AIRefactorType]model.AIPromptTemplateType{
		dto.AIRefactorTypeAutoComplete:      model.AIPromptTemplateTypeAutocomplete,
		dto.AIRefactorTypeExpand:            model.AIPromptTemplateTypeExpand,
		dto.AIRefactorTypeSummarize:         model.AIPromptTemplateTypeSummarize,
		dto.AIRefactorChangeTone:            model.AIPromptTemplateChangeTone,
		dto.AIRefactorTypeAddFormatting:     model.AIPromptTemplateTypeAddFormatting,
		dto.AIRefactorFixSpellingAndGrammar: model.AIPromptTemplateFixSpellingAndGrammar,
		dto.AIRefactorTypeTranslate:         model.AIPromptTemplateTypeTranslate,
		dto.AIRefactorTypeAskAnything:       model.AIPromptTemplateTypeAskAnything,
	}

	templateType, ok := templateTypeMap[req.Type]
	if !ok {
		logger.Error("refactor type not allowed", "type", req.Type)
		return nil, dto.Error400BadRequest(dto.ErrorValidationType, fmt.Sprintf("%s not supported", req.Type))
	}

	_, rs, rsErr := s.getOrCreateExternalResourceShape(ctx, req.Resource.ResourceShape, req.SystemID)
	if rsErr != nil {
		logger.Error("error getting or creating external resource shape", "error", rsErr.Error(), "system_shape", req.Resource.ResourceShape)
		return nil, rsErr
	}

	// Retrieve the text for the resource, but also inline images, as that's necessary for any refactoring
	r := dto.NewSystemResourceWithTraces(&req.Resource, req.Context)
	images, aiTraces, err := s.loadImagesForSystemResourceWithTraces(ctx, req.SystemID, r)
	if err != nil {
		logger.Error("error loading images", "error", err.Error())
	}
	r.ReplaceImages(images)

	pt, systemPrompt, perr := s.getPromptTemplate(ctx, promptTemplateRetrievalParams{
		TemplateType:  templateType,
		TenantID:      principal.TenantID,
		Resource:      r,
		ResourceShape: rs,
	})
	if perr != nil {
		logger.Error("error getting prompt template", "error", perr.Error(), "template_type", templateType, "tenant_id", principal.TenantID, "applies_to", model.AppliesTo{From: rs.Name})
		return nil, perr
	}

	// Prepare the prompt request
	pr := llm.NewPromptRequest(&dto.AuditUser{
		UserID:   principal.UserID,
		TenantID: principal.TenantID,
		SystemID: principal.SystemID,
	}, systemPrompt, &aiAnalysisAuditData{
		PromptTemplateID: pt.ID,
		AppliesTo:        pt.AppliesTo,
	})
	// Use the structured output of the model to ensure we get back a response with the given schema
	pr.SetOutputSchema(dto.AIRefactorLLMOutput{})
	input := dto.AIRefactorLLMInput{
		Resource: r,
		Config:   req.Config,
	}
	pr.AddUserMessage(input.JSONString())
	// Apply any model configuration from the prompt template
	if err := pr.ApplyModelConfig(pt.ModelConfig); err != nil {
		return nil, dto.Error500InternalServerError(dto.ErrorValidationType, "Error applying model configuration", err)
	}

	res, perr := s.executePrompt(ctx, pt, pr)
	if perr != nil {
		logger.Error("failed to prompt llm", "error", perr.Error())
		return nil, perr
	}

	resp := &dto.AIRefactorLLMOutput{}
	if err := res.Output(resp); err != nil {
		logger.Error("failed to parse llm output", "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorParserType, "failed to parse llm output")
	}
	err = s.validate.Struct(res)
	if err != nil {
		return nil, dto.Error500InternalServerError(dto.ErrorValidationType, "Error validating the LLM output", err)
	}

	return &dto.AIRefactorResponse{
		AIRefactorLLMOutput: *resp,
		AITraces: append(aiTraces, dto.AITrace{
			Action:         RefactorFeature,
			Prompts:        pr.GetMessages(),
			TokenUsage:     res.Usage(),
			AIRawResponse:  res.Text(),
			PromptTemplate: *dto.FromAIPromptTemplateModel(pt),
		}),
	}, nil
}

// parseAsyncRefactorResponse parses a stored async refactor response
func (s *AIService) parseAsyncRefactorResponse(ctx context.Context, asyncReq *model.AsyncAITask) (*dto.AIRefactorResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "parseAsyncRefactorResponse")

	if asyncReq.IsFailed() {
		logger.Error("async request completed with failure", "task_id", asyncReq.ID)
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, *asyncReq.ErrorDetail)
	}

	if asyncReq.Response == nil {
		logger.Error("async request has no response data")
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "async request has no response data")
	}

	var response dto.AIRefactorResponse
	if err := json.Unmarshal(asyncReq.Response, &response); err != nil {
		logger.Error("failed to unmarshal async response", "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorParserType, "failed to unmarshal async response")
	}

	logger.Info("successfully parsed cached refactor response", "model", asyncReq.Model, "provider", asyncReq.Provider)
	return &response, nil
}

func (s *AIService) ResourceMetrics(ctx context.Context, req *dto.ResourceMetricsRequest) ([]dto.ResourceMetricResult, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "ResourceMetrics")
	principal := internal.GetPrincipalFromContext(ctx)

	resources := make([]model.SystemResource, len(req.Resources))
	for i, res := range req.Resources {
		resources[i] = model.SystemResource{
			SystemID:         res.SystemID,
			SystemResourceID: res.SystemResourceID,
		}
	}

	data, err := s.repo.GetAnalysisForResources(ctx, principal.TenantID, resources)
	if err != nil {
		logger.Error("failed to get analysis for resources", "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to fetch records from database")
	}

	result := make([]dto.ResourceMetricResult, len(data))
	for i, metric := range data {
		result[i] = dto.ResourceMetricResult{
			SystemID:           metric.SystemID,
			SystemResourceID:   metric.SystemResourceID,
			SystemLastModified: metric.SystemLastModified,
			Metrics:            metric.Metrics,
		}
	}

	return result, nil
}
func (s *AIService) loadImagesForSystemResources(ctx context.Context, systemID uuid.UUID, resources []*dto.SystemResourceSnapshot) (map[string]string, []dto.AITrace, error) {
	principal := internal.GetPrincipalFromContext(ctx)
	logger := internal.GetLoggerFromContext(ctx, "function", "loadImagesForSystemResources")

	// Define ImageData struct to hold all relevant information
	type ImageData struct {
		Key    string
		Data   string
		Hash   string
		Loaded bool
		Result string
	}

	// The AITrace slice to hold traces for the images processed
	aiTraces := make([]dto.AITrace, 0)

	// Collect images from resources into a map
	imageDataMap := make(map[string]*ImageData)
	for _, res := range resources {
		images := res.GetImages()
		for k, v := range images {
			hash := generateHash([]byte(v))
			logger.Info("image", "resource_id", res.ID, "image", k, "hash", hash)
			if v == "" {
				// this should not happen, we should be aware of it
				logger.Warn("image is empty, images may have been cleared", "key", k)
			}
			imageDataMap[k] = &ImageData{
				Key:  k,
				Data: v,
				Hash: hash,
			}
		}
	}

	logger.Info("Total images collected", "count", len(imageDataMap))

	// Check the cache for each image
	for _, imgData := range imageDataMap {
		img, _ := s.repo.GetImageInference(ctx, systemID, imgData.Hash)
		if img != nil {
			imgData.Loaded = true
			imgData.Result = img.Data
		}
	}

	// Collect images that need processing
	imagesToProcess := []*ImageData{}
	for _, imgData := range imageDataMap {
		if !imgData.Loaded {
			imagesToProcess = append(imagesToProcess, imgData)
		}
	}

	logger.Info("Images to process", "count", len(imagesToProcess))

	// Process images in batches
	if len(imagesToProcess) > 0 {
		// Note that we don't pass in a specific resource shape here, as the prompt template is generic enough to handle any resource shape.
		pt, systemPrompt, err := s.getPromptTemplate(ctx, promptTemplateRetrievalParams{
			TemplateType: model.AIPromptTemplateTypeDescribeImages,
			TenantID:     principal.TenantID,
		})
		if err != nil {
			logger.Error("error getting prompt template", "error", err.Error(), "template_type", model.AIPromptTemplateTypeDescribeImages, "tenant_id", principal.TenantID)
			return nil, nil, err
		}
		const batchSize = 10
		for start := 0; start < len(imagesToProcess); start += batchSize {
			end := start + batchSize
			if end > len(imagesToProcess) {
				end = len(imagesToProcess)
			}
			batch := imagesToProcess[start:end]

			keys := make([]dto.AIImage, len(batch))
			batchImages := make([]string, len(batch))

			for i, imgData := range batch {
				keys[i] = dto.AIImage{Key: imgData.Key}
				batchImages[i] = imgData.Data
			}
			logger.Info("processing image batch", "start", start, "end", end, "keys", keys)
			keysStrs, err := json.Marshal(keys)
			if err != nil {
				logger.Error("failed to marshal image keys", "error", err.Error())
				continue
			}

			pr := llm.NewPromptRequest(&dto.AuditUser{
				UserID:   principal.UserID,
				TenantID: principal.TenantID,
				SystemID: principal.SystemID,
			}, systemPrompt, &aiAnalysisAuditData{
				PromptTemplateID: pt.ID,
				AppliesTo:        pt.AppliesTo,
			})
			pr.SetOutputSchema(&dto.AIImagesDescriptionLLMOutput{})
			pr.AddUserMessageWithImages(string(keysStrs), batchImages...)
			// Apply any model configuration from the prompt template
			if err := pr.ApplyModelConfig(pt.ModelConfig); err != nil {
				return nil, nil, dto.Error500InternalServerError(dto.ErrorValidationType, "Error applying model configuration", err)
			}

			res, perr := s.executePrompt(ctx, pt, pr)
			if perr != nil {
				return nil, nil, perr
			}

			// Add AITrace for this batch
			aiTraces = append(aiTraces, dto.AITrace{
				Action:         string(model.AIPromptTemplateTypeDescribeImages),
				Prompts:        pr.GetMessages(),
				TokenUsage:     res.Usage(),
				AIRawResponse:  res.Text(),
				PromptTemplate: *dto.FromAIPromptTemplateModel(pt),
			})

			resp := &dto.AIImagesDescriptionLLMOutput{}
			if err := res.Output(resp); err != nil {
				logger.Error("failed to parse llm output", "error", err.Error())
				return nil, nil, err
			}

			// Process the response for the current batch
			for k, v := range resp.Images {
				logger.Info("processing image", "key", k)
				imgData, ok := imageDataMap[v.Key]
				if !ok {
					logger.Error("cannot find key in imageDataMap", "key", k)
					continue
				}
				imgData.Result = v.Description
				imgData.Loaded = true

				if v.Description == "" {
					logger.Error("image is empty from llm - skipping cache", "key", k)
					continue
				}
				// If this is a dry run, we skip caching
				if internal.IsAIDryRun(ctx) {
					continue
				}

				// Cache the result (but only if there's data)
				err := s.repo.CacheImageInference(ctx, &model.ImageInference{
					ID:       uuid.New(),
					SystemID: systemID,
					Data:     v.Description,
					Hash:     imgData.Hash,
				})
				if err != nil {
					logger.Error("error caching", "error", err)
				}
			}
		}
	} else if len(imageDataMap) > 0 {
		logger.Info("all images already loaded and retrieved from cache")
	} else {
		logger.Info("no images referenced in any resources")
	}

	// Build the loadedImageMap to return
	loadedImageMap := make(map[string]string)
	for key, imgData := range imageDataMap {
		if imgData.Loaded {
			loadedImageMap[key] = imgData.Result
		} else {
			logger.Error("issue loading image", "key", key)
		}
	}

	// Check if all images were loaded
	if len(loadedImageMap) != len(imageDataMap) {
		logger.Error("issue loading all of the data", "loadedImageMapLength", len(loadedImageMap), "imageDataMapLength", len(imageDataMap))
	}

	// Clear the image data to free up memory
	if len(imageDataMap) > 0 {
		for _, res := range resources {
			res.ClearImageData()
		}
	}

	return loadedImageMap, aiTraces, nil
}

func (s *AIService) loadImagesForSystemResourceWithTraces(ctx context.Context, systemID uuid.UUID, resource *dto.SystemResourceWithTraces) (map[string]string, []dto.AITrace, error) {
	return s.loadImagesForSystemResources(ctx, systemID, resource.GetAllResources())
}

func (s *AIService) getCachedAnalysis(ctx context.Context, req *dto.AICachedAnalysisRequest) (*dto.AIAnalysisResponse, string, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "getCachedAnalysis", "item_id", req.Resource.ID)

	hashArray := make([]string, len(req.Context)+1)
	hashArray[0] = fmt.Sprintf("%s:%d", req.Resource.ID, req.Resource.ModifiedOn.Unix())

	for i, item := range req.Context {
		hashArray[i+1] = fmt.Sprintf("%s:%d", item.ID, item.ModifiedOn.Unix())
	}

	slices.Sort(hashArray)

	bytes, _ := json.Marshal(hashArray)
	md5HashStr := generateHash(bytes)

	logger.Info("checking cache", "hashArray", hashArray, "md5", md5HashStr)

	// Try to get the analysis for this resource at this hash if one already exists
	storedMetrics, err := s.repo.GetAnalysisForResourceAtHash(ctx, req.SystemID, req.Resource.ID, md5HashStr)

	// none of these errors matter to the execution of this function, but we want to log
	// them for awareness and debug purposes
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			logger.Debug("no saved analysis")
		} else {
			logger.Warn("failed to check database for saved analysis", "error", err.Error())
		}
	}

	// if we have storedMetrics, return them
	if len(storedMetrics) > 0 {
		responseMetrics := make([]model.AnalysisMetric, len(storedMetrics))

		for i, metric := range storedMetrics {
			data, err := metric.GetData()
			if err != nil {
				logger.Error("error getting metric data", "error", err.Error())
				return nil, md5HashStr, dto.Error500InternalServerError(dto.ErrorUpstreamType, "error getting metric data", err)
			}
			responseMetrics[i] = model.AnalysisMetric{
				AnalysisMetricValue: model.AnalysisMetricValue{
					Timestamp: metric.CreatedOn,
					Value:     metric.Value,
					Metadata:  data,
				},
				Type: metric.Type,
			}
		}

		logger.Info("found existing analysis")
		return &dto.AIAnalysisResponse{Metrics: responseMetrics}, md5HashStr, nil
	}

	logger.Info("no existing analysis found")

	// we'll get here if we don't have any stored metrics at all
	return nil, md5HashStr, dto.Error404NotFound("no cached entries found")
}

func (s *AIService) CachedAnalysis(ctx context.Context, req *dto.AICachedAnalysisRequest) (*dto.AIAnalysisResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "CachedAnalysis", "item_id", req.Resource.ID)
	ctx = context.WithValue(ctx, internal.ContextKeyLogger, logger)

	// This reuses the SystemAIAnalyze permission, as it is the same permission
	if err := s.assetUserCanDoActionOnSystem(ctx, req.SystemID, authz.SystemAIAnalyze); err != nil {
		return nil, err
	}
	go auditFeature(ctx, s.repo, CachedAnalysisFeature, map[string]string{"resource_shape": req.Resource.ResourceShape.Name})
	res, _, err := s.getCachedAnalysis(ctx, req)
	return res, err
}

func (s *AIService) PerformAnalysis(ctx context.Context, req *dto.AIAnalysisRequest) (*dto.AIAnalysisResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "PerformAnalysis", "item_id", req.Resource.ID)
	// add our item_id to the logger, later logging entries will now show it
	ctx = context.WithValue(ctx, internal.ContextKeyLogger, logger)

	principal := internal.GetPrincipalFromContext(ctx)
	// Check if the user has the required permissions to use AI Debugging
	if internal.IsAITrace(ctx) || internal.IsAIDryRun(ctx) {
		if err := principal.AssertCanDoAction(authz.TenantAIActionsDebug, authz.Entity{
			ID:       principal.TenantID.String(),
			Type:     authz.TenantEntity,
			TenantID: principal.TenantID,
		}, logger); err != nil {
			logger.Error("user does not have permission to use AI Debugging", "error", err.Error())
			return nil, err
		}
	}
	if err := s.assetUserCanDoActionOnSystem(ctx, req.SystemID, authz.SystemAIAnalyze); err != nil {
		return nil, err
	}

	go auditFeature(ctx, s.repo, AnalysisFeature, map[string]string{"resource_shape": req.Resource.ResourceShape.Name})

	// Note that the error is not checked, as it was checked as part of `assetUserCanDoActionOnSystem` assertion
	system, _ := s.repo.GetSystem(ctx, req.SystemID)
	config, err := system.GetConfig()
	if err != nil {
		logger.Error("error getting system config", "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "error getting system config")
	}

	// In dry run mode, skip all async logic and execute directly
	if internal.IsAIDryRun(ctx) {
		logger.Info("dry run mode - executing analysis directly without async logic")
		return s.performAnalysisInternal(ctx, req, principal.TenantID, config.GetMetricWeights())
	}

	// Handle async request lifecycle (check existing, create if needed)
	asyncReq, err := s.handleAsyncRequest(ctx, req, model.AsyncAnalysisTask)
	if err != nil {
		logger.Error("error handling async request", "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error handling async request")
	}

	switch {
	case asyncReq.IsFailed():
		logger.Error("async analysis request has failed", "task_id", asyncReq.ID)
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "async analysis request has failed", errors.New(*asyncReq.ErrorDetail))
	case asyncReq.IsResolved():
		return s.parseAsyncAnalysisResponse(ctx, asyncReq)
	case asyncReq.IsInProgress() || asyncReq.IsPending():
		if internal.IsAIAsynchronous(ctx) {
			logger.Info("async analysis request is still in flight", "task_id", asyncReq.ID, "status", asyncReq.Status)
			return &dto.AIAnalysisResponse{
				AsyncTaskID: &asyncReq.ID,
			}, nil
		}
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "async analysis request is still in flight")
	}
	// If we reach here, the async request is neither resolved, pending, nor failed - this should not happen
	logger.Error("async request is in unknown state", "task_id", asyncReq.ID, "status", asyncReq.Status)
	return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "async refactor request is in unknown state")
}

func (s *AIService) performAnalysisInternal(ctx context.Context, req *dto.AIAnalysisRequest, tenantID uuid.UUID, metricWeights model.MetricWeights) (*dto.AIAnalysisResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	// check if we have analysis cached for this already, we don't care about any errors
	res, md5HashStr, _ := s.getCachedAnalysis(ctx, req.ToAICachedAnalysisRequest())
	if res != nil {
		if internal.IsAIDryRun(ctx) {
			logger.Debug("dry run mode - a cached analysis was found, but we will not return it")
		} else {
			logger.Info("found existing analysis, returning it", "md5", md5HashStr)
			return res, nil
		}
	}

	// gets the external shape for this req, if it doesn't exist,
	// this will create whatever is needed (resource shape + external shape, for example)
	ers, rs, perr := s.getOrCreateExternalResourceShape(ctx, req.Resource.ResourceShape, req.SystemID)
	if perr != nil {
		return nil, perr
	}

	// Pull the snapshot, we don't really care if this works or not.
	// If its nil it is created, there is a chance that we have a snapshot and no metrics
	snapshot, _ := s.repo.GetSnapshot(ctx, req.SystemID, req.Resource.ID, md5HashStr)

	// if we didn't have a snapshot, we'll create it here
	if snapshot == nil {
		snapshot = &model.ResourceSnapshot{
			ID:                      uuid.New(),
			TenantID:                tenantID,
			SystemID:                req.SystemID,
			SystemResourceID:        req.Resource.ID,
			SystemLastModified:      req.Resource.ModifiedOn,
			ResourceHash:            md5HashStr,
			ExternalResourceShapeID: ers.ID,
			Latest:                  true,
		}

		if !internal.IsAIDryRun(ctx) {
			// now we have an ERS, we can create a snapshot
			if err := s.repo.CreateSnapshot(ctx, snapshot); err != nil {
				logger.Error("error creating snapshot", "error", err.Error())
				return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error creating snapshot", err)
			}
		}
	}

	// we want to load the resource and images 1 time, and replace the images in the resource
	resource := dto.NewSystemResourceWithTraces(&req.Resource, req.Context)
	images, aiTraces, err := s.loadImagesForSystemResourceWithTraces(ctx, req.SystemID, resource)
	if err != nil {
		logger.Error("error loading images", "error", err.Error())
	}
	resource.ReplaceImages(images)

	qualityResource := resource.WithTraces(dto.ContextRelationshipUpstream)
	coverageResource := resource.WithTraces(dto.ContextRelationshipDownstream)

	type metricResult struct {
		result  *model.AnalysisMetric
		aiTrace *dto.AITrace
		perr    dto.ProblemError
	}

	// convert this into a prompt
	wg := sync.WaitGroup{}
	qualityResultsChan := make(chan metricResult)
	coverageResultsChan := make(chan metricResult)
	wg.Add(2)

	// perform the analysis
	go func() {
		defer wg.Done()
		res, aiTrace, perr := s.doQualityAnalysis(ctx, qualityResource, rs, snapshot)
		qualityResultsChan <- metricResult{res, aiTrace, perr}
	}()
	go func() {
		defer wg.Done()
		res, aiTrace, perr := s.doCoverageAnalysis(ctx, coverageResource, rs, snapshot)
		coverageResultsChan <- metricResult{res, aiTrace, perr}
	}()

	// todo: check for errors in the result

	qualityResult := <-qualityResultsChan
	coverageResult := <-coverageResultsChan

	if qualityResult.perr != nil || coverageResult.perr != nil {
		logger.Error("error from ai", "quality", qualityResult.perr, "coverage", coverageResult.perr)
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "error from ai")
	}

	// calculate the overall score
	// HACK: because we remove duplicates from the coverage
	// we need to make sure overall is properly calculated with just quality and coverage weights
	totalWeights := metricWeights.Coverage + metricWeights.Quality
	qualityWeight := metricWeights.Quality / totalWeights
	coverageWeight := metricWeights.Coverage / totalWeights
	overall := (qualityWeight * qualityResult.result.Value) +
		(coverageWeight * coverageResult.result.Value)

	if !internal.IsAIDryRun(ctx) {
		// store overall in the database
		ram := &model.ResourceAnalysisMetric{
			ResourceSnapshotID: snapshot.ID,
			Type:               model.ResourceAnalysisMetricTypeOverall,
			Value:              overall,
			Data:               json.RawMessage(`{}`),
		}
		if err := s.repo.CreateAnalysis(ctx, ram); err != nil {
			logger.Error("unable to create overall analysis for snapshot", "error", err.Error(), "snapshot_id", snapshot.ID)
			// we don't return here since ultimately we have a valid response for the user, we just weren't able to save it
		}
	}

	result := &dto.AIAnalysisResponse{
		Metrics: []model.AnalysisMetric{
			*coverageResult.result,
			*qualityResult.result,
			{
				Type: model.ResourceAnalysisMetricTypeOverall,
				AnalysisMetricValue: model.AnalysisMetricValue{
					Timestamp: time.Now(),
					Value:     overall,
					Metadata:  nil,
				},
			},
		},
	}

	if internal.IsAITrace(ctx) {
		result.AITraces = append(aiTraces, *qualityResult.aiTrace, *coverageResult.aiTrace)
	}

	return result, nil
}

func (s *AIService) doQualityAnalysis(ctx context.Context, r *dto.SystemResourceWithTraces, rs *model.ResourceShape, snapshot *model.ResourceSnapshot) (*model.AnalysisMetric, *dto.AITrace, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "doQualityAnalysis")
	principal := internal.GetPrincipalFromContext(ctx)

	pt, systemPrompt, perr := s.getPromptTemplate(ctx, promptTemplateRetrievalParams{
		TemplateType:  model.AIPromptTemplateTypeQuality,
		TenantID:      principal.TenantID,
		Resource:      r,
		ResourceShape: rs,
	})
	if perr != nil {
		logger.Error("error getting prompt template", "error", perr.Error(), "template_type", model.AIPromptTemplateTypeQuality, "tenant_id", principal.TenantID, "applies_to", model.AppliesTo{From: rs.Name})
		return nil, nil, perr
	}

	pr := llm.NewPromptRequest(&dto.AuditUser{
		UserID:   principal.UserID,
		TenantID: principal.TenantID,
		SystemID: principal.SystemID,
	}, systemPrompt, &aiAnalysisAuditData{
		PromptTemplateID: pt.ID,
		AppliesTo:        pt.AppliesTo,
	})

	pr.SetOutputSchema(dto.AIAnalysisQualityLLMOutput{})
	pr.AddUserMessage(r.JSONString())
	// Apply any model configuration from the prompt template
	if err := pr.ApplyModelConfig(pt.ModelConfig); err != nil {
		return nil, nil, dto.Error500InternalServerError(dto.ErrorValidationType, "Error applying model configuration", err)
	}

	res, perr := s.executePrompt(ctx, pt, pr)
	if perr != nil {
		return nil, nil, perr
	}

	llmResponse := &dto.AIAnalysisQualityLLMOutput{}
	if err := res.Output(llmResponse); err != nil {
		logger.Error("error parsing llmResponse from llm", "error", err.Error())
		return nil, nil, dto.Error500InternalServerError(dto.ErrorMarshalType, "error parsing llmResponse")
	}

	metricMetadata, err := json.Marshal(llmResponse.Metadata)
	if err != nil {
		logger.Error("error marshaling metric metadata", "error", err.Error())
		return nil, nil, dto.Error500InternalServerError(dto.ErrorMarshalType, "error marshaling metric metadata")
	}
	if err := s.validate.Struct(llmResponse); err != nil {
		return nil, nil, dto.Error500InternalServerError(dto.ErrorValidationType, "Error validating the LLM output", err)
	}

	if !internal.IsAIDryRun(ctx) {
		ram := &model.ResourceAnalysisMetric{
			ResourceSnapshotID: snapshot.ID,
			Type:               model.ResourceAnalysisMetricTypeQuality,
			Value:              llmResponse.Value,
			Data:               json.RawMessage(metricMetadata),
		}
		if err := s.repo.CreateAnalysis(ctx, ram); err != nil {
			logger.Error("unable to create quality analysis for snapshot", "error", err.Error(), "snapshot_id", snapshot.ID)
			// we don't return here since ultimately we have a valid llmResponse for the user, we just weren't able to save it
		}
	}
	return &model.AnalysisMetric{
			AnalysisMetricValue: model.AnalysisMetricValue{
				Value:     llmResponse.Value,
				Timestamp: time.Now(),
				Metadata:  llmResponse.Metadata,
			},
			Type: model.ResourceAnalysisMetricTypeQuality,
		}, &dto.AITrace{
			Action:         string(model.ResourceAnalysisMetricTypeQuality),
			Prompts:        pr.GetMessages(),
			TokenUsage:     res.Usage(),
			AIRawResponse:  res.Text(),
			PromptTemplate: *dto.FromAIPromptTemplateModel(pt),
		}, nil
}

func (s *AIService) doCoverageAnalysis(ctx context.Context, r *dto.SystemResourceWithTraces, rs *model.ResourceShape, snapshot *model.ResourceSnapshot) (*model.AnalysisMetric, *dto.AITrace, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "doCoverageAnalysis")
	principal := internal.GetPrincipalFromContext(ctx)

	pt, systemPrompt, perr := s.getPromptTemplate(ctx, promptTemplateRetrievalParams{
		TemplateType:  model.AIPromptTemplateTypeCoverage,
		TenantID:      principal.TenantID,
		Resource:      r,
		ResourceShape: rs,
	})
	if perr != nil {
		logger.Error("unable to find a suitable template", "req", r.Resource, "error", perr.Error())
		return nil, nil, perr
	}

	pr := llm.NewPromptRequest(&dto.AuditUser{
		UserID:   principal.UserID,
		TenantID: principal.TenantID,
		SystemID: principal.SystemID,
	}, systemPrompt, &aiAnalysisAuditData{
		PromptTemplateID: pt.ID,
		AppliesTo:        pt.AppliesTo,
	})

	pr.SetOutputSchema(dto.AIAnalysisCoverageLLMOutput{})
	pr.AddUserMessage(r.JSONString())
	// Apply any model configuration from the prompt template
	if err := pr.ApplyModelConfig(pt.ModelConfig); err != nil {
		return nil, nil, dto.Error500InternalServerError(dto.ErrorValidationType, "Error applying model configuration", err)
	}

	res, perr := s.executePrompt(ctx, pt, pr)
	if perr != nil {
		return nil, nil, perr
	}

	llmResponse := &dto.AIAnalysisCoverageLLMOutput{}
	if err := res.Output(llmResponse); err != nil {
		logger.Error("error parsing llmResponse from llm", "error", err.Error())
		return nil, nil, dto.Error500InternalServerError(dto.ErrorMarshalType, "error parsing llmResponse")
	}

	metricMetadata, err := json.Marshal(llmResponse.Metadata)
	if err != nil {
		logger.Error("error marshaling metric metadata", "error", err.Error())
		return nil, nil, dto.Error500InternalServerError(dto.ErrorMarshalType, "error marshaling metric metadata")
	}
	if err := s.validate.Struct(llmResponse); err != nil {
		return nil, nil, dto.Error500InternalServerError(dto.ErrorValidationType, "Error validating the LLM output", err)
	}
	if !internal.IsAIDryRun(ctx) {
		ram := &model.ResourceAnalysisMetric{
			ResourceSnapshotID: snapshot.ID,
			Type:               model.ResourceAnalysisMetricTypeCoverage,
			Value:              llmResponse.Value,
			Data:               json.RawMessage(metricMetadata),
		}
		if err := s.repo.CreateAnalysis(ctx, ram); err != nil {
			logger.Error("unable to create coverage analysis for snapshot", "errror", err.Error(), "snapshot_id", snapshot.ID)
			// we don't return here since ultimately we have a valid llmResponse for the user, we just weren't able to save it
		}
	}
	return &model.AnalysisMetric{
			AnalysisMetricValue: model.AnalysisMetricValue{
				Value:     llmResponse.Value,
				Timestamp: time.Now(),
				Metadata:  llmResponse.Metadata,
			},
			Type: model.ResourceAnalysisMetricTypeCoverage,
		}, &dto.AITrace{
			Action:         string(model.ResourceAnalysisMetricTypeCoverage),
			Prompts:        pr.GetMessages(),
			TokenUsage:     res.Usage(),
			AIRawResponse:  res.Text(),
			PromptTemplate: *dto.FromAIPromptTemplateModel(pt),
		}, nil
}

func (s *AIService) SemanticSearch(ctx context.Context, request *dto.SemanticSearchRequest) (*dto.SemanticSearchResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "SemanticSearch")
	principal := internal.GetPrincipalFromContext(ctx)

	if request.Text == "" {
		return nil, dto.Error400BadRequest(dto.ErrorValidationType, "text is required")
	}

	go auditFeature(ctx, s.repo, SemanticSearchFeature, nil)

	logger.Info("initial filter values", "filter", request.Filters)
	// Ensure that if the request filter references systems, the current user has access to them
	authedSystems, perr := s.systemsWherePrincipalHasPermission(ctx, authz.SystemAISemanticSearch)
	if perr != nil {
		logger.Error("error getting systems", "error", perr.Error())
		return nil, perr
	}
	if len(authedSystems) == 0 {
		logger.Error("no systems found for user")
		return nil, dto.Error404NotFound("no systems found for user")
	}

	// rescope the filters to only include systems that the user has access to
	filters, err := s.rescopeFilters(request.Filters, principal, authedSystems)
	if err != nil {
		logger.Error("failed to rescope filters", "error", err.Error())
		return nil, dto.Error400BadRequest(dto.ErrorValidationType, "invalid filters")
	}
	logger.Info("rescoped filters", "filters", filters)

	er := &embedding.EmbeddingRequest{
		AuditUser: dto.AuditUser{
			UserID:   principal.UserID,
			SystemID: principal.SystemID,
			TenantID: principal.TenantID,
		},
		Text: request.Text,
	}

	embedRequests := []*embedding.EmbeddingRequest{er}

	provider, perr := s.resolveProvider(ctx, principal.TenantID, nil, model.AIProviderCapabilityEmbedding)
	if perr != nil {
		logger.Error("failed to resolve embedding provider", "error", perr)
		return nil, perr
	}

	embedder, err := s.buildEmbedder(ctx, provider)
	if err != nil {
		if problemErr, ok := err.(dto.ProblemError); ok {
			return nil, problemErr
		}
		logger.Error("failed to build embedder", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "failed to build embedder", err)
	}

	resp, err := embedder.BatchEmbed(ctx, embedRequests)
	if err != nil {
		logger.Error("failed to embed", "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "failed to embed", err)
	}

	// Since qdrant requires us to set a threshold for the entire search, we'll
	// start with a sensible threshold, and lower it as needed.
	// The results will be filtered per system after
	// we also create a map so we can lookup and check the threshold later
	threshold := 0.5
	thresholdMap := make(map[uuid.UUID]float64)

	for _, system := range authedSystems {
		config, err := system.GetConfig()
		if err != nil {
			thresholdMap[system.ID] = 0.5
		} else if config.GetSearchScoreThreshold() < threshold {
			threshold = config.GetSearchScoreThreshold()
			thresholdMap[system.ID] = config.GetSearchScoreThreshold()
		}
	}

	qdrantSearchRequest := &qdrant.SearchRequest{
		Embedding:      resp.Embeddings[0],
		ScoreThreshold: float32(threshold),
		Filters:        *filters,
		Limit:          500,
	}
	r, err := s.qdrant.Search(ctx, qdrantSearchRequest)
	if err != nil {
		logger.Error("failed to search qdrant", "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "failed to search")
	}

	results := make([]dto.SemanticSearchResult, 0, len(r))
	for _, v := range r {
		// check to make sure this is above the threshold set for this system
		if v.Score > float32(thresholdMap[v.SystemID]) {
			results = append(results, dto.SemanticSearchResult{SystemResourceID: v.ID, Score: v.Score, SystemID: v.SystemID})
		} else {
			logger.Debug("skipping result", "score", v.Score, "threshold", thresholdMap[v.SystemID])
		}
	}

	return &dto.SemanticSearchResponse{Results: results}, nil
}

func (s *AIService) Decompose(ctx context.Context, req *dto.AIDecomposeRequest) (*dto.AIDecomposeResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "Decompose")
	principal := internal.GetPrincipalFromContext(ctx)

	// Check if the user has the required permissions to use AI Debugging
	if internal.IsAITrace(ctx) || internal.IsAIDryRun(ctx) {
		if err := principal.AssertCanDoAction(authz.TenantAIActionsDebug, authz.Entity{
			ID:       principal.TenantID.String(),
			Type:     authz.TenantEntity,
			TenantID: principal.TenantID,
		}, logger); err != nil {
			logger.Error("user does not have permission to use AI Debugging", "error", err.Error())
			return nil, err
		}
	}
	if err := s.assetUserCanDoActionOnSystem(ctx, req.SystemID, authz.SystemAIDecompose); err != nil {
		return nil, err
	}

	// In dry run mode, skip all async logic and execute directly
	if internal.IsAIDryRun(ctx) {
		logger.Info("dry run mode - executing decomposition directly without async logic")
		return s.executeDecomposition(ctx, req)
	}

	// Handle async request lifecycle (check existing, create if needed)
	asyncReq, err := s.handleAsyncRequest(ctx, req, model.AsyncDecomposeTask)
	if err != nil {
		logger.Error("error handling async request", "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error handling async request")
	}

	switch {
	case asyncReq.IsFailed():
		logger.Error("async decomposition request has failed", "task_id", asyncReq.ID)
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "async decomposition request has failed", errors.New(*asyncReq.ErrorDetail))
	case asyncReq.IsResolved():
		return s.parseAsyncDecomposeResponse(ctx, asyncReq)
	case asyncReq.IsInProgress() || asyncReq.IsPending():
		if internal.IsAIAsynchronous(ctx) {
			logger.Info("async decomposition request is still in flight", "task_id", asyncReq.ID, "status", asyncReq.Status)
			return &dto.AIDecomposeResponse{
				AsyncTaskID: &asyncReq.ID,
			}, nil
		}
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "async decomposition request is still in flight")
	}
	// If we reach here, the async request is neither resolved, pending, nor failed - this should not happen
	logger.Error("async decomposition request is in unknown state", "task_id", asyncReq.ID, "status", asyncReq.Status)
	return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "async decomposition request is in unknown state")
}

// executeDecomposition performs the actual decomposition logic
func (s *AIService) executeDecomposition(ctx context.Context, req *dto.AIDecomposeRequest) (*dto.AIDecomposeResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "executeDecomposition")
	principal := internal.GetPrincipalFromContext(ctx)

	// call the mapper to get the real resource shape
	_, fromRS, fromError := s.getOrCreateExternalResourceShape(ctx, req.Resource.ResourceShape, req.SystemID)
	_, toRS, toError := s.getOrCreateExternalResourceShape(ctx, req.To, req.SystemID)
	if fromError != nil || toError != nil {
		logger.Error("error getting external resource shape", "fromError", fromError, "toError", toError)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error getting external resource shape")
	}

	go auditFeature(ctx, s.repo, DecomposeFeature, map[string]string{"from_resource_shape": req.Resource.ResourceShape.Name, "to_resource_shape": req.To.Name, "from_derived": fromRS.Name, "to_derived": toRS.Name})

	r := dto.NewSystemResourceWithTraces(&req.Resource, req.Context)
	images, aiTraces, err := s.loadImagesForSystemResourceWithTraces(ctx, req.SystemID, r)
	if err != nil {
		logger.Error("error loading images", "error", err.Error())
	}
	r.ReplaceImages(images)

	r.StripHTML()
	pt, systemPrompt, perr := s.getPromptTemplate(ctx, promptTemplateRetrievalParams{
		TemplateType:        model.AIPromptTemplateTypeDecomposition,
		TenantID:            principal.TenantID,
		Resource:            r,
		ResourceShape:       fromRS,
		TargetResourceShape: toRS,
	})
	if perr != nil {
		logger.Error("unable to find a suitable template", "req", req, "error", perr.Error())
		return nil, perr
	}

	pr := llm.NewPromptRequest(&dto.AuditUser{
		UserID:   principal.UserID,
		TenantID: principal.TenantID,
		SystemID: principal.SystemID,
	}, systemPrompt, &aiAnalysisAuditData{
		PromptTemplateID: pt.ID,
		AppliesTo:        pt.AppliesTo,
	})

	// Ensure we get back a response that matching the schema by using the structured output capabilities
	pr.SetOutputSchema(dto.AIDecomposeLLMOutput{})
	pr.AddUserMessage(r.JSONString())
	// Apply any model configuration from the prompt template
	if err := pr.ApplyModelConfig(pt.ModelConfig); err != nil {
		return nil, dto.Error500InternalServerError(dto.ErrorValidationType, "Error applying model configuration", err)
	}

	res, perr := s.executePrompt(ctx, pt, pr)
	if perr != nil {
		return nil, perr
	}

	resp := &dto.AIDecomposeLLMOutput{}
	if err := res.Output(resp); err != nil {
		logger.Error("failed to parse llm output", "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorParserType, "failed to parse llm output")
	}
	err = s.validate.Struct(res)
	if err != nil {
		return nil, dto.Error500InternalServerError(dto.ErrorValidationType, "Error validating the LLM output", err)
	}

	result := &dto.AIDecomposeResponse{
		AIDecomposeLLMOutput: *resp,
	}
	if internal.IsAITrace(ctx) {
		result.AITraces = append(aiTraces, dto.AITrace{
			Action:         DecomposeFeature,
			Prompts:        pr.GetMessages(),
			TokenUsage:     res.Usage(),
			AIRawResponse:  res.Text(),
			PromptTemplate: *dto.FromAIPromptTemplateModel(pt),
		})
	}
	return result, nil
}

// parseAsyncDecomposeResponse parses a stored async decomposition response
func (s *AIService) parseAsyncDecomposeResponse(ctx context.Context, asyncReq *model.AsyncAITask) (*dto.AIDecomposeResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "parseAsyncDecomposeResponse")

	if asyncReq.IsFailed() {
		logger.Error("async request completed with failure", "task_id", asyncReq.ID)
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, *asyncReq.ErrorDetail)
	}

	if asyncReq.Response == nil {
		logger.Error("async request has no response data")
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "async request has no response data")
	}

	var response dto.AIDecomposeResponse
	if err := json.Unmarshal(asyncReq.Response, &response); err != nil {
		logger.Error("failed to unmarshal async response", "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorParserType, "failed to unmarshal async response")
	}

	logger.Info("successfully parsed cached decomposition response", "model", asyncReq.Model, "provider", asyncReq.Provider)
	return &response, nil
}

// parseAsyncAnalysisResponse parses a stored async analysis response
func (s *AIService) parseAsyncAnalysisResponse(ctx context.Context, asyncReq *model.AsyncAITask) (*dto.AIAnalysisResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "parseAsyncAnalysisResponse")

	if asyncReq.IsFailed() {
		logger.Error("async request completed with failure", "task_id", asyncReq.ID)
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, *asyncReq.ErrorDetail)
	}

	if asyncReq.Response == nil {
		logger.Error("async request has no response data")
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "async request has no response data")
	}

	var response dto.AIAnalysisResponse
	if err := json.Unmarshal(asyncReq.Response, &response); err != nil {
		logger.Error("failed to unmarshal async response", "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorParserType, "failed to unmarshal async response")
	}

	logger.Info("successfully parsed cached analysis response", "model", asyncReq.Model, "provider", asyncReq.Provider)
	return &response, nil
}

// handleAsyncRequest handles the complete async request lifecycle including creation
// Depending on the context, it may wait for completion or return immediately
// Returns: (existingResult, shouldContinue, asyncReq, error)
// - asyncReq: the created or found async request
// - error: any error that occurred
func (s *AIService) handleAsyncRequest(ctx context.Context, req dto.AITaskPayload, action model.AsyncAITaskType) (*model.AsyncAITask, error) {
	logger := internal.GetLoggerFromContext(ctx, "function", "handleAsyncRequest")
	principal := internal.GetPrincipalFromContext(ctx)

	// Generate payload hash for duplicate detection
	payloadBytes, err := json.Marshal(req)
	if err != nil {
		logger.Error("failed to generate payload hash", "error", err.Error())
		return nil, err
	}
	payloadHash := generateHash(payloadBytes)

	// Check if there's already an async request with this payload hash
	existingReq, err := s.repo.GetAsyncAITaskByPayloadHash(ctx, action, payloadHash)

	// Check if the existing request is stale (pending for too long)
	if err == nil && existingReq != nil && existingReq.IsPending() {
		pendingDuration := time.Since(existingReq.CreatedOn)
		if pendingDuration > MaxPendingAITaskAge {
			logger.Warn("existing async request pending beyond threshold; marking as failed and recreating", "task_id", existingReq.ID, "pending_for", pendingDuration)
			staleMessage := fmt.Sprintf("async task cancelled after pending for %s", pendingDuration)
			if markErr := s.repo.MarkAsyncAITaskFailed(ctx, existingReq.ID, staleMessage); markErr != nil {
				logger.Error("failed to mark stale async task as failed", "error", markErr.Error(), "task_id", existingReq.ID)
				return nil, markErr
			}
			// Clear existingReq to allow creation of a new one
			existingReq = nil
		}
	}

	if err == nil && existingReq != nil {
		logger.Info("found existing async request", "task_id", existingReq.ID, "resolved", existingReq.IsResolved())

		// If async mode is requested, return the async request ID immediately
		if internal.IsAIAsynchronous(ctx) {
			logger.Info("returning async request ID for existing request")
			return existingReq, nil
		}

		// Wait for the request to complete (this now handles both pending and resolved cases)
		logger.Info("waiting for async task to complete")
		completedReq, waitErr := s.waitForAsyncRequest(ctx, existingReq.ID, DefaultAsyncRequestTimeout)
		if waitErr != nil {
			logger.Warn("timeout or error waiting for async task", "error", waitErr.Error())
			// waiting has failed, return the error
			return nil, waitErr
		} else {
			// Successfully got a completed request
			return completedReq, nil
		}
	}

	// No existing request found or waiting failed, create a new async request
	logger.Info("creating new async request")
	asyncReq := &model.AsyncAITask{
		ID:          uuid.New(),
		TenantID:    principal.TenantID,
		Type:        action,
		RequestID:   internal.GetRequestIDFromContext(ctx),
		Payload:     payloadBytes,
		PayloadHash: payloadHash,
		Status:      model.AsyncAITaskStatusPending,
		CreatedOn:   time.Now(),
	}

	// Store the async request
	if err := s.repo.CreateAsyncAITask(ctx, asyncReq); err != nil {
		logger.Error("failed to create async AI request", "error", err.Error())
		// Continue with synchronous execution if async creation fails
		return nil, err
	}

	// If async mode is requested, send to queue and return immediately
	if internal.IsAIAsynchronous(ctx) {
		logger.Info("async mode - sending task to queue", "id", asyncReq.ID, "action", action)

		queueItem := &dto.AITaskQueueItem{
			TaskID: asyncReq.ID,
			Action: action,
			Trace:  internal.IsAITrace(ctx),
		}

		// Send to the queue
		if s.aiTaskDispatcher == nil {
			return asyncReq, errors.New("ai task dispatcher not configured")
		}
		if err := s.aiTaskDispatcher.Dispatch(ctx, queueItem); err != nil {
			logger.Error("failed to send task to AI task queue", "error", err.Error())
			return asyncReq, err
		}

		return asyncReq, nil
	} else {
		logger.Info("synchronous mode - proceeding to execute task directly", "id", asyncReq.ID, "action", action)
		asyncTask, err := s.processAITask(ctx, &dto.AITaskQueueItem{TaskID: asyncReq.ID, Action: action, Trace: internal.IsAITrace(ctx)})
		if err != nil {
			return nil, err
		}
		return asyncTask, nil
	}
}

// waitForAsyncRequest polls for an async request to complete, with exponential backoff
// This method handles both pending and already resolved requests
func (s *AIService) waitForAsyncRequest(ctx context.Context, id uuid.UUID, maxWaitTime time.Duration) (*model.AsyncAITask, error) {
	logger := internal.GetLoggerFromContext(ctx, "function", "waitForAsyncRequest", "id", id)

	// First check if the request is already resolved
	asyncReq, err := s.repo.GetAsyncAITask(ctx, id)
	if err != nil {
		logger.Debug("error checking async request", "error", err.Error())
		return nil, err
	}

	if asyncReq != nil && asyncReq.IsResolved() {
		logger.Info("async request already completed", "resolved_on", asyncReq.ResolvedOn)
		return asyncReq, nil
	}

	// Request is not resolved, start polling
	interval := DefaultWaitPollingInterval
	deadline := time.Now().Add(maxWaitTime)

	for time.Now().Before(deadline) {
		asyncReq, err := s.repo.GetAsyncAITask(ctx, id)
		if err != nil {
			logger.Debug("error checking async request", "error", err.Error())
			return nil, err
		}

		if asyncReq != nil && asyncReq.IsResolved() {
			logger.Info("async request completed", "resolved_on", asyncReq.ResolvedOn)
			return asyncReq, nil
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(interval):
			// Exponential backoff with jitter
			interval = time.Duration(float64(interval) * WaitBackoffMultiplier)
			if interval > MaxWaitPollingInterval {
				interval = MaxWaitPollingInterval
			}
		}
	}

	return nil, fmt.Errorf("timeout waiting for async request to complete")
}

func (s *AIService) markAsyncTaskFailed(ctx context.Context, task *model.AsyncAITask, reason error) {
	if reason == nil {
		return
	}
	logger := internal.GetLoggerFromContext(ctx, "function", "markAsyncTaskFailed", "task_id", task.ID)
	// if the error is a StatusError, it means that the transaction has already been rolled back.
	var problemError dto.ProblemError
	var errorString string
	if errors.As(reason, &problemError) {
		errorJson, err := json.Marshal(reason)
		if err != nil {
			logger.Error("failed to marshal error", "error", err.Error())
			errorString = reason.Error()
		} else {
			errorString = string(errorJson)
		}
	} else {
		errorString = reason.Error()
	}

	// Mutate the task object in memory
	task.ErrorDetail = &errorString
	task.Status = model.AsyncAITaskStatusFailed
	// Update in the repository
	if repoErr := s.repo.MarkAsyncAITaskFailed(ctx, task.ID, errorString); repoErr != nil {
		logger.Error("failed to mark async task as failed", "error", repoErr.Error())
	}
}

// GetAsyncTask retrieves the status and details of an async AI task by its request ID
func (s *AIService) GetAsyncTask(ctx context.Context, taskID uuid.UUID) (*dto.AIAsyncTaskResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "GetAsyncTask", "request_id", taskID)
	principal := internal.GetPrincipalFromContext(ctx)

	// Get the async request from the repository
	asyncReq, err := s.repo.GetAsyncAITask(ctx, taskID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			logger.Debug("async task not found", "task_id", taskID)
			return nil, dto.Error404NotFound("async task not found")
		}
		logger.Error("failed to get async task", "error", err.Error(), "task_id", taskID)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to get async task")
	}

	if asyncReq.TenantID != principal.TenantID {
		logger.Warn("async task does not belong to the principal's tenant", "task_id", taskID, "task_tenant", asyncReq.TenantID, "principal_tenant", principal.TenantID)
		return nil, dto.Error404NotFound("async task not found")
	}

	// Create the response
	response := &dto.AIAsyncTaskResponse{
		ID:            asyncReq.ID,
		RequestID:     asyncReq.RequestID,
		Status:        asyncReq.Status,
		StartedOn:     asyncReq.StartedOn,
		AIModel:       asyncReq.Model,
		Provider:      asyncReq.Provider,
		CreatedOn:     asyncReq.CreatedOn,
		LastCheckedOn: asyncReq.LastCheckedOn,
		ResolvedOn:    asyncReq.ResolvedOn,
	}

	if asyncReq.IsFailed() {
		response.ErrorMessage = asyncReq.ErrorDetail
	}

	// Include the response data if the task is completed
	if asyncReq.Status == model.AsyncAITaskStatusCompleted && asyncReq.Response != nil {
		response.Response = asyncReq.Response
	}

	logger.Info("successfully retrieved async task", "task_id", taskID, "status", asyncReq.Status)
	return response, nil
}

func (s *AIService) assetUserCanDoActionOnSystem(ctx context.Context, systemID uuid.UUID, action authz.ActionType) dto.ProblemError {
	principal := internal.GetPrincipalFromContext(ctx)
	log := internal.GetLoggerFromContext(ctx, "function", "assetUserCanDoActionOnSystem", "system_id", systemID, "action", action)
	// First retrieve the system
	system, err := s.repo.GetSystem(ctx, systemID)
	if err != nil {
		return dto.Error404NotFound("system not found")
	}
	// Now check if the user has the required permissions
	return principal.AssertCanDoAction(action, authz.Entity{
		ID:       system.ID.String(),
		Type:     authz.SystemEntity,
		TenantID: system.TenantID,
	}, log)
}

func (s *AIService) systemsWherePrincipalHasPermission(ctx context.Context, action authz.ActionType) ([]model.System, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	systems, err := s.repo.GetAllSystemsForTenant(ctx, principal.TenantID, 0, 100)
	if err != nil {
		logger.Error("failed to fetch systems for tenant", "tenantID", principal.TenantID)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to get authorized systems", err)
	}

	resp := make([]model.System, 0, len(systems))
	for i, sys := range systems {
		// Skip over the system if the user does not have the required permissions
		if err := principal.AssertCanDoAction(action, authz.Entity{
			ID:       sys.ID.String(),
			Type:     authz.SystemEntity,
			TenantID: sys.TenantID,
		}, logger); err != nil {
			continue
		}

		resp = append(resp, systems[i])
	}

	return resp, nil
}

// rescopeFilters applies transformations to the request filters.
// It ensures filters are scoped to authorized systems and the tenant.
// If `system_id` is referenced, adds a top-level `IN` filter for authorized systems.
// Otherwise, adds a top-level `EQ` filter for the principal's `system_id`.
// Also ensures a `tenant_id` filter is always included.
func (s *AIService) rescopeFilters(filters *dto.GroupCondition, principal *dto.Principal, authedSystems []model.System) (*dto.GroupCondition, error) {
	// Collect all authorized system IDs
	authedSystemIDs := make([]string, len(authedSystems))
	for i, system := range authedSystems {
		authedSystemIDs[i] = system.ID.String()
	}

	// Flag to track if the filter references `system_id`
	_, referencesSystemID := dto.FilterHasField("system_id", filters)

	// Add a top-level filter based on whether `system_id` was referenced
	var systemIDFilter *dto.FieldCondition

	if referencesSystemID {
		// Create an `IN` filter for all authorized systems
		systemIDFilter = &dto.FieldCondition{
			Field: "system_id",
			Type:  dto.ValueFilterTypeIN,
			Value: authedSystemIDs,
		}
	} else {
		// Ensure the principal's system ID is in the authorized systems
		if !slices.Contains(authedSystemIDs, principal.SystemID.String()) {
			return nil, fmt.Errorf("principal's system_id is not in the authorized systems")
		}

		// Create an `EQ` filter for the principal's system ID
		systemIDFilter = &dto.FieldCondition{
			Field: "system_id",
			Type:  dto.ValueFilterTypeEQ,
			Value: principal.SystemID.String(),
		}
	}

	// Return the modified filters
	conditions := []dto.FilterCondition{
		systemIDFilter,
		&dto.FieldCondition{
			Field: "tenant_id",
			Type:  dto.ValueFilterTypeEQ,
			Value: principal.TenantID.String(),
		},
	}

	if filters != nil {
		conditions = append(conditions, filters)
	}

	return &dto.GroupCondition{
		Type:       dto.GroupFilterTypeAND,
		Conditions: conditions,
	}, nil
}

// getVocabularyTerms will search the vocabulary for the terms in the text and return their definition if they exist
func (s *AIService) getVocabularyTerms(ctx context.Context, tenantID uuid.UUID, text string) map[string]string {
	logger := internal.GetLoggerFromContext(ctx, "function", "getVocabularyTerms")
	start := time.Now()
	termMap := make(map[string]string)

	// Map to track words that have already been added.
	seen := make(map[string]struct{})
	uniqueWords := make([]string, 0, 5)

	// Use strings.FieldsFunc to split the text.
	words := strings.FieldsFunc(text, func(r rune) bool {
		switch r {
		case ',', '.', '!', '?', ';':
			return true
		}
		return unicode.IsSpace(r)
	})

	// Build the uniqueWords slice as we iterate.
	for _, word := range words {
		if _, exists := seen[word]; !exists {
			seen[word] = struct{}{}
			uniqueWords = append(uniqueWords, word)
		}
	}

	if len(uniqueWords) > 0 {
		// Now query the vocabulary for the terms.
		definitions, err := s.repo.SearchTerms(ctx, tenantID, uniqueWords, 1000, 0)
		if err != nil {
			logger.Error("error searching vocabulary", "error", err.Error())
			return map[string]string{}
		}

		for _, definition := range definitions {
			termMap[definition.Term] = definition.Definition
		}
		logger.Debug("getVocabularyTerms", "found vocabulary terms for", len(termMap), "unique words", len(uniqueWords))
	}
	logger.Info("getVocabularyTerms", "checked", len(words), "found", len(termMap), "elapsed", time.Since(start))
	return termMap
}

// promptTemplateRetrievalParams is a struct that holds the parameters needed to retrieve a prompt template.
type promptTemplateRetrievalParams struct {
	// TemplateType is the type of the prompt template
	TemplateType model.AIPromptTemplateType
	// TenantID is the ID of the tenant for which the prompt template is being retrieved
	TenantID uuid.UUID
	// Resource is the resource for which the prompt template is being retrieved
	Resource *dto.SystemResourceWithTraces
	// ResourceShape is the resource shape of the resource for which the prompt template is being retrieved
	ResourceShape *model.ResourceShape
	// TargetResourceShape is the target resource shape for the prompt template
	TargetResourceShape *model.ResourceShape
	// Params are additional parameters to be used in the prompt template
	Params map[string]string
}

// getPromptTemplate retrieves the prompt template for the given type and tenant.
// It also retrieves snippets from both the local tenant and the system tenant, and applies them within the system prompt.
// If the system prompt contains the Vocabulary tag, it retrieves vocabulary terms used in the resource text
func (s *AIService) getPromptTemplate(ctx context.Context, params promptTemplateRetrievalParams) (*model.AIPromptTemplate, string, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "getPromptTemplate", "template_type", params.TemplateType)

	// The extraParams map is used to pass additional parameters to the prompt template.
	// It starts with the value passed in params.Params, and if it is nil, it initializes it to an empty map.
	if params.Params == nil {
		params.Params = make(map[string]string)
	}
	extraParams := params.Params
	// The appliesTo field is used to determine which prompt template to use.
	appliesTo := model.AppliesTo{}

	if params.TargetResourceShape != nil {
		appliesTo.DecomposeTo = &params.TargetResourceShape.Name
		// Fill in the extraParams with the target and source resource shapes, as they might be used in the prompt template
		extraParams[model.TagToType] = params.TargetResourceShape.Name
		if params.ResourceShape != nil {
			extraParams[model.TagFromType] = params.ResourceShape.Name
			appliesTo.From = params.ResourceShape.Name
		}
		extraParams[model.TagWritingRules] = params.TargetResourceShape.EffectiveShape.WritingRules
	} else if params.ResourceShape != nil {
		// If we don't have a target resource shape, and inject the resource shape name as the type
		appliesTo.From = params.ResourceShape.Name
		extraParams[model.TagType] = params.ResourceShape.Name
		extraParams[model.TagWritingRules] = params.ResourceShape.EffectiveShape.WritingRules
	}

	pt, err := s.repo.GetTemplateForType(ctx, params.TemplateType, params.TenantID, appliesTo)
	if err != nil {
		logger.Error("unable to find a suitable template", "error", err.Error())
		return nil, "", dto.Error500InternalServerError(dto.ErrorDatabaseType, "unable to find a suitable template", err)
	}

	// Get the snippets on the current tenant
	localSnippets, err := s.repo.GetSnippetsForTenant(ctx, params.TenantID)
	if err != nil {
		logger.Error("error getting snippets for tenant", "error", err.Error())
		return nil, "", dto.Error500InternalServerError(dto.ErrorDatabaseType, "error getting snippets for tenant", err)
	}
	// Get the snippets on the System tenant
	systemSnippets, err := s.repo.GetSnippetsForTenant(ctx, constants.SystemTenantID)
	if err != nil {
		logger.Error("error getting snippets for system tenant", "error", err.Error())
		return nil, "", dto.Error500InternalServerError(dto.ErrorDatabaseType, "error getting snippets for system tenant", err)
	}
	// Combine the snippets from both tenants
	snippets := make([]model.AISnippet, 0, len(localSnippets)+len(systemSnippets))
	snippets = append(snippets, localSnippets...)
	snippets = append(snippets, systemSnippets...)

	// Test if the prompt template system prompt (including snippets) contains the Vocabulary tag. If yes, retrieve the vocabulary terms being used
	if params.Resource != nil && pt.RequiresTag(model.TagVocabulary, extraParams, snippets, logger) {
		usedTerms := s.getVocabularyTerms(ctx, params.TenantID, params.Resource.Resource.GetTextForEmbedding())
		if len(usedTerms) == 0 {
			extraParams[model.TagVocabulary] = ""
		} else {
			vbytes, _ := json.Marshal(usedTerms)
			extraParams[model.TagVocabulary] = string(vbytes)
		}
	}

	return pt, pt.ParseSystemPrompt(extraParams, snippets, logger), nil
}

// ProcessAITaskHandler handles resolving a single AI task that was received
func (s *AIService) ProcessAITaskHandler(ctx context.Context, item *dto.AITaskQueueItem) error {
	logger := internal.GetLoggerFromContext(ctx, "function", "AITaskProcessor")
	if _, err := s.processAITask(ctx, item); err != nil {
		// Log but don't kill the processing of the rest of data
		logger.Error("failed to process AI task", "task_id", item.TaskID, "action", item.Action, "error", err.Error())
		return nil
	}
	return nil
}

func (s *AIService) resolveAITaskPayload(task *model.AsyncAITask) (dto.AITaskPayload, error) {
	if len(task.Payload) == 0 {
		return nil, fmt.Errorf("async task %s missing stored payload", task.ID.String())
	}

	switch task.Type {
	case model.AsyncRefactorTask:
		req := &dto.AIRefactorRequest{}
		if err := json.Unmarshal(task.Payload, req); err != nil {
			return nil, fmt.Errorf("failed to unmarshal refactor payload: %w", err)
		}
		return req, nil
	case model.AsyncAnalysisTask:
		req := &dto.AIAnalysisRequest{}
		if err := json.Unmarshal(task.Payload, req); err != nil {
			return nil, fmt.Errorf("failed to unmarshal analysis payload: %w", err)
		}
		return req, nil
	case model.AsyncDecomposeTask:
		req := &dto.AIDecomposeRequest{}
		if err := json.Unmarshal(task.Payload, req); err != nil {
			return nil, fmt.Errorf("failed to unmarshal decomposition payload: %w", err)
		}
		return req, nil
	default:
		return nil, fmt.Errorf("unknown action type %s", task.Type)
	}
}

// processAITask processes a single AI task from the queue
func (s *AIService) processAITask(ctx context.Context, item *dto.AITaskQueueItem) (*model.AsyncAITask, error) {
	logger := internal.GetLoggerFromContext(ctx, "function", "processAITask", "task_id", item.TaskID, "action", item.Action)

	// Get the async task from the database
	asyncTask, err := s.repo.GetAsyncAITask(ctx, item.TaskID)
	if err != nil {
		logger.Error("failed to get async task", "error", err.Error())
		return nil, err
	}
	payload, payloadErr := s.resolveAITaskPayload(asyncTask)
	if payloadErr != nil {
		logger.Error("failed to resolve async task payload", "error", payloadErr.Error())
		s.markAsyncTaskFailed(ctx, asyncTask, payloadErr)
		return nil, payloadErr
	}

	taskCtx := buildAITaskRequestCtx(ctx, payload, item.Trace, *asyncTask)
	executionCtx := taskCtx

	// Leave some slack before the overall deadline to allow DB writes to complete.
	// This is because lambda sets a context, and we don't it to be fully used up by the openai execution
	if deadline, ok := ctx.Deadline(); ok {
		slackDeadline := deadline.Add(-DefaultAITaskCompletionSlack)
		if remaining := time.Until(slackDeadline); remaining > 0 {
			var cancel context.CancelFunc
			executionCtx, cancel = context.WithDeadline(taskCtx, slackDeadline)
			defer cancel()
			logger.Debug("adjusted execution context deadline", "deadline", slackDeadline, "slack", DefaultAITaskCompletionSlack)
		} else {
			logger.Warn("context deadline does not allow slack before DB writes", "slack", DefaultAITaskCompletionSlack)
		}
	}
	logger = internal.GetLoggerFromContext(taskCtx, "function", "processAITask", "task_id", item.TaskID, "action", item.Action)

	// Check if the task is already resolved
	if asyncTask.IsResolved() {
		logger.Info("task already resolved, skipping")
		return asyncTask, nil
	}

	if asyncTask.Status == model.AsyncAITaskStatusPending {
		if err := s.repo.MarkAsyncAITaskInProgress(ctx, asyncTask.ID); err != nil {
			logger.Error("failed to mark async task as in progress", "error", err.Error())
			return asyncTask, err
		}
		now := time.Now().UTC()
		asyncTask.Status = model.AsyncAITaskStatusInProgress
		asyncTask.StartedOn = &now
		logger.Info("async task marked as in progress", "started_on", now)
	}

	var response dto.AIResponseWithTraces
	var perr dto.ProblemError

	// Execute the appropriate action based on the task type
	switch item.Action {
	case model.AsyncRefactorTask:
		refactorReq, ok := payload.(*dto.AIRefactorRequest)
		if !ok {
			err := fmt.Errorf("invalid payload type for refactor action")
			logger.Error("payload type assertion failed", "error", err.Error())
			s.markAsyncTaskFailed(taskCtx, asyncTask, err)
			return asyncTask, err
		}
		response, perr = s.executeRefactor(executionCtx, refactorReq)
	case model.AsyncAnalysisTask:
		req, ok := payload.(*dto.AIAnalysisRequest)
		if !ok {
			err := fmt.Errorf("invalid payload type for analyze action")
			logger.Error("payload type assertion failed", "error", err.Error())
			s.markAsyncTaskFailed(taskCtx, asyncTask, err)
			return asyncTask, err
		}
		// Get the system metric weights for the analysis
		system, err := s.repo.GetSystem(executionCtx, req.SystemID)
		if err != nil {
			logger.Error("failed to get system for analysis", "error", err.Error())
			perr = dto.Error404NotFound("system not found")
			break
		}
		config, err := system.GetConfig()
		if err != nil {
			logger.Error("failed to get system config for analysis", "error", err.Error())
			perr = dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to get system config for analysis", err)
			break
		}
		response, perr = s.performAnalysisInternal(executionCtx, req, asyncTask.TenantID, config.GetMetricWeights())
	case model.AsyncDecomposeTask:
		req, ok := payload.(*dto.AIDecomposeRequest)
		if !ok {
			err := fmt.Errorf("invalid payload type for decompose action")
			logger.Error("payload type assertion failed", "error", err.Error())
			s.markAsyncTaskFailed(taskCtx, asyncTask, err)
			return asyncTask, err
		}
		response, perr = s.executeDecomposition(executionCtx, req)
	default:
		logger.Error("unknown action type", "action", item.Action)
		perr = dto.Error500InternalServerError(dto.ErrorValidationType, "unknown action type")
	}

	if perr != nil {
		logger.Error("task processing failed", "error", perr.Error())
		s.markAsyncTaskFailed(taskCtx, asyncTask, perr)
		return asyncTask, perr
	}

	if response != nil && !internal.IsAITrace(taskCtx) {
		// Clear out any traces if tracing is not enabled
		response.EmptyAITraces()
	}

	// Marshal the response
	responseBytes, marshalErr := json.Marshal(response)
	if marshalErr != nil {
		logger.Error("failed to marshal response", "error", marshalErr.Error())
		s.markAsyncTaskFailed(taskCtx, asyncTask, marshalErr)
		return asyncTask, marshalErr
	}
	// Store the response in the async task
	asyncTask.Status = model.AsyncAITaskStatusCompleted
	asyncTask.Response = responseBytes

	// Mark the task as resolved
	if markErr := s.repo.MarkAsyncAITaskResolved(taskCtx, asyncTask.ID, responseBytes); markErr != nil {
		logger.Error("failed to mark task as resolved", "error", markErr.Error())
		return asyncTask, markErr
	}

	logger.Info("task processing completed successfully")
	return asyncTask, nil
}

func buildAITaskRequestCtx(ctx context.Context, payload dto.AITaskPayload, trace bool, task model.AsyncAITask) context.Context {
	// Create a new context with the principal for this system, and the request ID
	principal := &dto.Principal{
		SystemID: payload.GetSystemID(),
		TenantID: task.TenantID,
		UserID:   dto.IQNECTSystemUser.UserID,
	}
	logger := internal.GetLoggerFromContext(ctx, "function", "buildAITaskRequestCtx", "task_id", task.ID, "request_id", task.RequestID)
	newCtx := context.WithValue(ctx, internal.ContextKeyPrincipal, principal)
	newCtx = context.WithValue(newCtx, internal.ContextKeyLogger, logger)
	newCtx = context.WithValue(newCtx, internal.ContextKeyRequestID, task.RequestID)
	newCtx = context.WithValue(newCtx, internal.ContextAITraceKey, trace)
	return newCtx
}

func (s *AIService) executePrompt(ctx context.Context, template *model.AIPromptTemplate, pr *llm.PromptRequest) (llm.PromptResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "executePrompt")

	provider, perr := s.resolveProvider(ctx, template.TenantID, template.AIProviderID, model.AIProviderCapabilityLLM)
	if perr != nil {
		return nil, perr
	}

	// Apply any model configuration from the prompt template to the prompt request, overriding any existing settings
	if err := pr.ApplyModelConfig(template.ModelConfig); err != nil {
		logger.Error("invalid model configuration on prompt template", "template_id", template.ID, "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorConfigurationType, "invalid prompt template model configuration", err)
	}

	client, err := llm.NewClientForProvider(provider, s.llmAudit)
	if err != nil {
		logger.Error("failed to initialize llm client", "provider_id", provider.ID, "provider_type", provider.Type, "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorConfigurationType, "failed to initialize ai provider", err)
	}

	resp, err := client.Prompt(ctx, pr)
	if err != nil {
		logger.Error("failed to prompt llm", "provider_id", provider.ID, "provider_type", provider.Type, "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "failed to prompt llm", err)
	}

	return resp, nil
}

func (s *AIService) resolveProvider(ctx context.Context, tenantID uuid.UUID, wanted *uuid.UUID, capability model.AIProviderCapability) (*model.AIProvider, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx, "function", "resolveProvider")

	if wanted != nil {
		providerID := *wanted
		provider, err := s.repo.GetAIProvider(ctx, tenantID, providerID)
		if err != nil {
			logger.Error("failed to retrieve wanted ai provider", "provider_id", providerID, "tenant_id", tenantID, "wantedProviderID", wanted, "error", err.Error())
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve ai provider", err)
		}
		if !provider.SupportsCapability(capability) {
			return nil, dto.Error400BadRequest(dto.ErrorValidationType, "selected provider does not support requested capability")
		}
		return provider, nil
	}

	providers, err := s.repo.GetAIProvidersForTenant(ctx, tenantID)
	if err != nil {
		logger.Error("failed to list tenant providers", "tenant_id", tenantID, "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to list tenant providers", err)
	}

	for i := range providers {
		provider := providers[i]
		if provider.SupportsCapability(capability) {
			providerCopy := provider
			return &providerCopy, nil
		}
	}

	// Fallback to the system default provider
	systemProvider, err := s.repo.GetAIProvider(ctx, constants.SystemTenantID, constants.DefaultAIProvider)
	if err != nil {
		logger.Error("failed to retrieve default ai provider", "error", err.Error())
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve default ai provider", err)
	}
	if !systemProvider.SupportsCapability(capability) {
		return nil, dto.Error500InternalServerError(dto.ErrorValidationType, "default provider does not support requested capability")
	}
	return systemProvider, nil
}

func (s *AIService) buildEmbedder(ctx context.Context, provider *model.AIProvider) (embedding.Embedder, error) {
	logger := internal.GetLoggerFromContext(ctx, "function", "buildEmbedder", "provider_id", provider.ID)
	embedder, err := embedding.NewEmbedderForProvider(provider, embedding.EmbedderAuditCallback(s.llmAudit))
	if err != nil {
		if errors.Is(err, embedding.ErrInvalidProviderConfig) || errors.Is(err, embedding.ErrUnsupportedProvider) {
			return nil, dto.Error400BadRequest(dto.ErrorValidationType, err.Error())
		}
		logger.Error("failed to build embedder for provider", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorUpstreamType, "failed to create embedder", err)
	}
	return embedder, nil
}
