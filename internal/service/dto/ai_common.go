package dto

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"iqnect.ai/api/internal/model"
)

var (
	imgTagRegex    = regexp.MustCompile(`<img[^>]+src="([^"]+)"[^>]*data-image="([^"]+)"[^>]*>`)
	dataImageRegex = regexp.MustCompile(`\sdata-image="[^"]+"`)
)

// SystemResourceShape is a resource shape external to IQNECT, described by the system
// TODO: When sending it to the LLM, it needs to be simplified, it should be just a string, otherwise we waste tokens.
type SystemResourceShape struct {
	ID        string `json:"id" validate:"required"`
	ProjectID string `json:"project_id,omitempty" validate:"omitempty"`
	Name      string `json:"name" validate:"required"`
	Type      string `json:"type,omitempty" validate:"omitempty"`
}

type SystemResourceWithTraces struct {
	Resource            *SystemResourceSnapshot   `json:"resource"`
	Upstream            []*SystemResourceSnapshot `json:"upstream_traces,omitempty"`
	Downstream          []*SystemResourceSnapshot `json:"downstream_traces,omitempty"`
	Peer                []*SystemResourceSnapshot `json:"peer_traces,omitempty"`
	PotentialDownstream []*SystemResourceSnapshot `json:"potential_downstream_traces,omitempty"`
}

type AITokenUsage struct {
	Model               string        `json:"model"`
	Provider            string        `json:"provider"`
	PromptTokens        uint          `json:"prompt_tokens"`
	CompletionTokens    uint          `json:"completion_tokens"`
	TotalTokens         uint          `json:"total_tokens"`
	Duration            time.Duration `json:"duration"`
	ServiceTier         string        `json:"service_tier,omitempty"`
	CachedContentTokens uint          `json:"cached_content_tokens,omitempty"`
	AdditionalData      any           `json:"additional_data,omitempty"` // Additional data that may be needed for the LLM provider
}

type AIResponseWithTraces interface {
	// EmptyAITraces will clear out any traces from the response, useful for sending to clients
	EmptyAITraces()
}

// AITaskPayload is an interface that all AI task payloads must implement
type AITaskPayload interface {
	GetSystemID() uuid.UUID
}

type AITaskQueueItem struct {
	TaskID uuid.UUID             `json:"task_id" validate:"required,uuid4"`
	Action model.AsyncAITaskType `json:"action" validate:"required,oneof=ANALYZE DECOMPOSE REFACTOR"`
	Trace  bool                  `json:"trace" validate:"required"`
}

// MarshalJSON customizes JSON marshalling to encode Duration as milliseconds.
func (t AITokenUsage) MarshalJSON() ([]byte, error) {
	type Alias AITokenUsage
	return json.Marshal(&struct {
		Duration int64 `json:"duration"` // milliseconds
		*Alias
	}{
		Duration: t.Duration.Milliseconds(),
		Alias:    (*Alias)(&t),
	})
}

type AITrace struct {
	Action         string                   `json:"action"`
	Prompts        any                      `json:"prompts"` // Normally this will be an array of llm.Message, but we needed to avoid cyclic imports
	TokenUsage     AITokenUsage             `json:"token_usage"`
	AIRawResponse  string                   `json:"ai_raw_response"`
	PromptTemplate AIPromptTemplateResponse `json:"prompt_template"`
}

func (s SystemResourceWithTraces) StripHTML() {
	s.Resource.StripHTML()
	for _, res := range s.Upstream {
		res.StripHTML()
	}
	for _, res := range s.Downstream {
		res.StripHTML()
	}
	for _, res := range s.Peer {
		res.StripHTML()
	}
	for _, res := range s.PotentialDownstream {
		res.StripHTML()
	}
}

func (s SystemResourceWithTraces) JSONString() string {
	str, _ := json.Marshal(s)
	return string(str)
}

func (s SystemResourceWithTraces) GetAllImages() map[string]*string {
	results := make(map[string]*string)

	for k, v := range s.Resource.images {
		val := v
		results[k] = &val
	}

	for _, res := range s.Upstream {
		for k, v := range res.images {
			val := v
			results[k] = &val
		}
	}

	for _, res := range s.Downstream {
		for k := range res.images {
			v := res.images[k]
			results[k] = &v
		}
	}

	for _, res := range s.Peer {
		for k := range res.images {
			v := res.images[k]
			results[k] = &v
		}
	}

	return results
}

func (s SystemResourceWithTraces) GetAllResources() []*SystemResourceSnapshot {
	totalSize := 0

	if s.Resource != nil {
		totalSize++
	}
	totalSize += len(s.Upstream)
	totalSize += len(s.Downstream)
	totalSize += len(s.Peer)

	snapshots := make([]*SystemResourceSnapshot, 0, totalSize)

	if s.Resource != nil {
		snapshots = append(snapshots, s.Resource)
	}
	for _, upstream := range s.Upstream {
		if upstream != nil {
			snapshots = append(snapshots, upstream)
		}
	}
	for _, downstream := range s.Downstream {
		if downstream != nil {
			snapshots = append(snapshots, downstream)
		}
	}
	for _, peer := range s.Peer {
		if peer != nil {
			snapshots = append(snapshots, peer)
		}
	}

	return snapshots
}

// ReplaceImages will go through using the provided loaded images and update the content
func (s *SystemResourceWithTraces) ReplaceImages(loadedImages map[string]string) {

	s.Resource.ReplaceAllImages(loadedImages)
	for _, res := range s.Upstream {
		res.ReplaceAllImages(loadedImages)
	}
	for _, res := range s.Downstream {
		res.ReplaceAllImages(loadedImages)
	}
	for _, res := range s.Peer {
		res.ReplaceAllImages(loadedImages)
	}
	for _, res := range s.PotentialDownstream {
		res.ReplaceAllImages(loadedImages)
	}
}

// FilterFields will filter the fields of a resource based on the provided fields to keep.
// Note that the fieldsToKeep is a comma-separated string of field names.
// If the string is empty, or has a wildcard '*', all fields will be kept.
func (s *SystemResourceWithTraces) FilterFields(fieldsToKeep string) {
	if fieldsToKeep == "" || fieldsToKeep == "*" {
		return // No filtering needed, keep all fields
	}
	// Split the fields to keep by comma and trim whitespace
	fields := strings.Split(fieldsToKeep, ",")
	for i, field := range fields {
		fields[i] = strings.TrimSpace(field)
	}

	s.Resource.FieldValues = filterFields(s.Resource.FieldValues, fields)
	for _, res := range s.Upstream {
		res.FieldValues = filterFields(res.FieldValues, fields)
	}
	for _, res := range s.Downstream {
		res.FieldValues = filterFields(res.FieldValues, fields)
	}
	for _, res := range s.Peer {
		res.FieldValues = filterFields(res.FieldValues, fields)
	}
	for _, res := range s.PotentialDownstream {
		res.FieldValues = filterFields(res.FieldValues, fields)
	}
}

// filterFields filters the fields of a resource based on the provided fields to keep.
func filterFields(fieldValues map[string]interface{}, fieldsToKeep []string) map[string]interface{} {
	filteredFields := make(map[string]interface{})

	// Create a set of fields to keep for faster lookup
	fieldsSet := make(map[string]struct{}, len(fieldsToKeep))
	for _, field := range fieldsToKeep {
		fieldsSet[field] = struct{}{}
	}

	// Iterate over the field values and keep only those that are in the fields set
	for key, value := range fieldValues {
		if _, ok := fieldsSet[key]; ok {
			filteredFields[key] = value
		}
	}

	return filteredFields
}

// ClearImageData will go through using the provided loaded images and update the content
func (s *SystemResourceWithTraces) ClearImageData() {
	s.Resource.ClearImageData()
	for _, res := range s.Upstream {
		res.ClearImageData()
	}
	for _, res := range s.Downstream {
		res.ClearImageData()
	}
	for _, res := range s.Peer {
		res.ClearImageData()
	}
}

// Creates a new object with only the traces specified, shallow copies the main resource
// as this is most likely to differe on whether or not the image gets replaced
func (s SystemResourceWithTraces) WithTraces(traces ...ContextRelationship) *SystemResourceWithTraces {
	newResource := *s.Resource
	res := &SystemResourceWithTraces{
		Resource: &newResource,
	}

	for _, trace := range traces {
		switch trace {
		case ContextRelationshipUpstream:
			res.Upstream = s.Upstream
		case ContextRelationshipDownstream:
			res.Downstream = s.Downstream
		case ContextRelationshipPeer:
			res.Peer = s.Peer
		}
	}

	return res
}

// efficiently copy over existing data to this new and improved way
func NewSystemResourceWithTraces(res *SystemResourceSnapshot, traces []AIContext) *SystemResourceWithTraces {
	result := SystemResourceWithTraces{}
	result.Resource = res

	if traces == nil {
		return &result
	}

	var downstreamCount, upstreamCount, peerCount, potentialDownstreamCount int
	for _, trace := range traces {
		switch trace.Relation {
		case ContextRelationshipDownstream:
			downstreamCount++
		case ContextRelationshipUpstream:
			upstreamCount++
		case ContextRelationshipPeer:
			peerCount++
		case ContextRelationshipPotentialDownstream:
			potentialDownstreamCount++
		}
	}

	result.Downstream = make([]*SystemResourceSnapshot, 0, downstreamCount)
	result.Upstream = make([]*SystemResourceSnapshot, 0, upstreamCount)
	result.Peer = make([]*SystemResourceSnapshot, 0, peerCount)
	result.PotentialDownstream = make([]*SystemResourceSnapshot, 0, potentialDownstreamCount)

	for _, trace := range traces {
		switch trace.Relation {
		case ContextRelationshipDownstream:
			result.Downstream = append(result.Downstream, &trace.SystemResourceSnapshot)
		case ContextRelationshipUpstream:
			result.Upstream = append(result.Upstream, &trace.SystemResourceSnapshot)
		case ContextRelationshipPeer:
			result.Peer = append(result.Peer, &trace.SystemResourceSnapshot)
		case ContextRelationshipPotentialDownstream:
			result.PotentialDownstream = append(result.PotentialDownstream, &trace.SystemResourceSnapshot)
		}
	}
	return &result
}

// SystemResourceSnapshot describes a resource from an external system that is being used in IQNECT
type SystemResourceSnapshot struct {
	ID            string                 `json:"id,omitempty" validate:"omitempty"`
	Text          string                 `json:"text" validate:"required_without=Title"`
	Title         string                 `json:"title,omitempty" validate:"required_without=Text"`
	FieldValues   map[string]interface{} `json:"field_values,omitempty"`
	ResourceShape SystemResourceShape    `json:"resource_shape" validate:"required"`
	ModifiedOn    time.Time              `json:"modified_on"`
	images        map[string]string
}

// AnalyzeSystemResourceSnapshot describes a resource from an external system that is being used in IQNECT
type AnalyzeSystemResourceSnapshot struct {
	ID            string                 `json:"id" validate:"required"`
	Text          string                 `json:"text" validate:"required_without=Title"`
	Title         string                 `json:"title,omitempty" validate:"required_without=Text"`
	FieldValues   map[string]interface{} `json:"field_values,omitempty"`
	ResourceShape SystemResourceShape    `json:"resource_shape" validate:"required"`
	ModifiedOn    time.Time              `json:"modified_on" validate:"required"`
	images        map[string]string
}

// GetTextForEmbedding returns a textual representation of the resource that would be used for embedding purposes.
// Here we intentionally strip out any HTML tags as they are not necessary for semantic meaning.
// We also combine the title and text, which is useful in scenarios where one is used or the other.
func (s *SystemResourceSnapshot) GetTextForEmbedding() string {
	return stripHtmlTags(fmt.Sprintf("%s\n%s", strings.TrimSpace(s.Title), strings.TrimSpace(s.Text)))
}

func (s *SystemResourceSnapshot) StripHTML() {
	s.Text = stripHtmlTags(s.Text)
}

func (s *SystemResourceSnapshot) String() string {
	sb := strings.Builder{}

	for k, v := range s.images {
		sb.WriteString(fmt.Sprintf("%s = %s ", k, v[:10]))
	}
	return fmt.Sprintf(`id: %s, title: %s, type: %s, len(images): %d, images: %s, text: %s`,
		s.ID,
		s.Title,
		s.ResourceShape.Name,
		len(s.images),
		sb.String(),
		s.Text)
}

func (s *SystemResourceSnapshot) ReplaceAllImages(images map[string]string) {
	for k := range s.images {
		s.ReplaceImage(k, images[k])
	}
}

func (s *SystemResourceSnapshot) ReplaceImage(src string, newText string) {
	// Create regex to match img tags with the exact src
	// Ensure we match the exact filename by using boundaries or path separators
	quotedSrc := regexp.QuoteMeta(src)
	imgTagRegex := regexp.MustCompile(fmt.Sprintf(`<img[^>]*src="([^"]*[/\\])?%s"[^>]*>`, quotedSrc))

	s.Text = imgTagRegex.ReplaceAllStringFunc(s.Text, func(match string) string {
		// Check if alt attribute already exists
		altRegex := regexp.MustCompile(`alt\s*=\s*"[^"]*"`)
		if altRegex.MatchString(match) {
			// Alt tag exists, don't modify
			return match
		}

		// Add alt attribute with the description
		// Insert alt attribute before the closing >
		return strings.TrimSuffix(match, ">") + fmt.Sprintf(` alt="%s">`, html.EscapeString(newText))
	})
}

func (s *SystemResourceSnapshot) UnmarshalJSON(data []byte) error {
	type Alias SystemResourceSnapshot
	aux := &struct {
		*Alias
	}{
		Alias: (*Alias)(s),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	s.images = make(map[string]string)

	// unescape the HTML
	s.Text = html.UnescapeString(s.Text)

	matches := imgTagRegex.FindAllStringSubmatch(s.Text, -1)
	for _, match := range matches {
		// we should have 3 matches. If we don't, then let's not mess with it
		if len(match) == 3 {
			src := match[1]       // The src attribute
			dataImage := match[2] // The data-image attribute
			// if the data-image, is empty or does not start with the data:image prefix, then we should not use it
			if dataImage == "" || !strings.HasPrefix(dataImage, "data:image") {
				continue
			}
			s.images[src] = dataImage
			s.Text = dataImageRegex.ReplaceAllString(s.Text, "")
		}
	}
	return nil
}

// GetImages text is HTML and may contain <img> tags. This method will return any image tags
func (s *SystemResourceSnapshot) GetImages() map[string]string {
	return s.images
}

// SetImages sets the images for the resource
func (s *SystemResourceSnapshot) SetImages(images map[string]string) {
	s.images = images
}

// ClearImageData releases the image map which can be quite large, this keeps the keys but removes the content
func (s *SystemResourceSnapshot) ClearImageData() {
	for k := range s.images {
		s.images[k] = ""
	}
}

func (s *SystemResourceSnapshot) Copy() SystemResourceSnapshot {
	// create a copy of the images
	images := make(map[string]string, len(s.images))
	for k, v := range s.images {
		images[k] = v
	}
	// create a copy of the field values
	fieldValues := make(map[string]interface{}, len(s.FieldValues))
	for k, v := range s.FieldValues {
		fieldValues[k] = v
	}
	return SystemResourceSnapshot{
		ID:            s.ID,
		Text:          s.Text,
		Title:         s.Title,
		ResourceShape: s.ResourceShape,
		ModifiedOn:    s.ModifiedOn,
		images:        images,
		FieldValues:   fieldValues,
	}
}

func (s *SystemResourceSnapshot) ToAnalyzeSystemResourceSnapshot() AnalyzeSystemResourceSnapshot {
	return AnalyzeSystemResourceSnapshot(s.Copy())
}

func (a *AnalyzeSystemResourceSnapshot) ToSystemResourceSnapshot() SystemResourceSnapshot {
	return SystemResourceSnapshot{
		ID:            a.ID,
		Text:          a.Text,
		Title:         a.Title,
		ResourceShape: a.ResourceShape,
		ModifiedOn:    a.ModifiedOn,
		images:        a.images,
		FieldValues:   a.FieldValues,
	}
}

func (a AnalyzeSystemResourceSnapshot) ToPointerSystemResourceSnapshot() *SystemResourceSnapshot {
	return &SystemResourceSnapshot{
		ID:            a.ID,
		Text:          a.Text,
		Title:         a.Title,
		ResourceShape: a.ResourceShape,
		ModifiedOn:    a.ModifiedOn,
		images:        a.images,
	}
}

// AIContext Additional context related to a request, describing a relationship between a resource and a related resource
type AIContext struct {
	SystemResourceSnapshot
	Relation ContextRelationship `json:"relationship" validate:"required,oneof=DOWNSTREAM UPSTREAM PEER POTENTIAL_DOWNSTREAM"`
}

// Nested structs are fun, because the resource snapshot is nested and has its own unmarshal it will overwrite
// whatever is in AIContext so we need to specifically unmarshal the remainder
func (a *AIContext) UnmarshalJSON(data []byte) error {
	if err := a.SystemResourceSnapshot.UnmarshalJSON(data); err != nil {
		return err
	}
	var aux struct {
		Relation ContextRelationship `json:"relationship"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	a.Relation = aux.Relation
	return nil
}

type AIImage struct {
	Key         string `json:"key" jsonschema_description:"The exact string (unmanipulated) of the row in the request that corresponds to this image description"`
	Description string `json:"description" jsonschema_description:"The description of the image content, suitable for use as an alt text in HTML img tags"`
}

// AIImagesDescriptionLLMOutput represents the response from the AI model for describing some images in a context,
type AIImagesDescriptionLLMOutput struct {
	Images []AIImage `json:"images" jsonschema_description:"The list of image descriptions generated by the AI model"`
}

type ContextRelationship string

const (
	ContextRelationshipUpstream            ContextRelationship = "UPSTREAM"
	ContextRelationshipDownstream          ContextRelationship = "DOWNSTREAM"
	ContextRelationshipPeer                ContextRelationship = "PEER"
	ContextRelationshipPotentialDownstream ContextRelationship = "POTENTIAL_DOWNSTREAM"
)

func stripHtmlTags(s string) string {
	var builder strings.Builder
	// Preallocate capacity to the length of the original string.
	builder.Grow(len(s))

	i := 0
	for i < len(s) {
		// Find the next '<' character
		start := strings.Index(s[i:], "<")
		if start == -1 {
			// No more '<', append rest of string and break
			builder.WriteString(s[i:])
			break
		}

		// Write everything before the '<'
		builder.WriteString(s[i : i+start])

		tagStart := i + start

		// Check if this looks like a valid HTML tag
		// Valid HTML tags start with < followed by a letter, /, or !
		if tagStart+1 < len(s) {
			nextChar := s[tagStart+1]
			if !((nextChar >= 'a' && nextChar <= 'z') ||
				(nextChar >= 'A' && nextChar <= 'Z') ||
				nextChar == '/' || nextChar == '!') {
				// Not a valid HTML tag, treat '<' as regular text
				builder.WriteByte('<')
				i = tagStart + 1
				continue
			}
		} else {
			// '<' at end of string, treat as regular text
			builder.WriteByte('<')
			break
		}

		// Find the closing '>'
		end := strings.Index(s[tagStart:], ">")
		if end == -1 {
			// No closing '>', treat as regular text
			builder.WriteString(s[tagStart:])
			break
		}

		tagEnd := tagStart + end
		tag := s[tagStart : tagEnd+1]

		// Check if this is an img tag (case-insensitive)
		if strings.HasPrefix(strings.ToLower(tag), "<img") {
			// Keep img tags
			builder.WriteString(tag)
		}
		// For all other valid tags, skip them

		i = tagEnd + 1
	}

	return builder.String()
}
