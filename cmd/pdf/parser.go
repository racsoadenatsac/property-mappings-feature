package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pdftron/pdftron-go/v2"
	"golang.org/x/text/unicode/runenames"

	"iqnect.ai/api/internal/app"
)

func processPDF(ctx context.Context, application *app.Application, documentType string, filePath string, arguments *TaskArguments) (output *ParsedDocumentSchema, err error) {
	logger := application.Logger.With("component", "pdf_processor")
	defer catch(&err)
	pdftron.PDFNetInitialize(application.Config.Apryse.LicenseKey)
	pdftron.PDFNetAddResourceSearchPath("./apryse/Lib")

	if arguments == nil {
		arguments = &TaskArguments{}
	}

	// Test if the add-on is installed
	if !pdftron.DataExtractionModuleIsModuleAvailable(pdftron.DataExtractionModuleE_DocStructure) {
		return nil, fmt.Errorf("document Structure module not available")
	}
	if !pdftron.OCRModuleIsModuleAvailable() {
		return nil, fmt.Errorf("OCR module not available")
	}
	logger.Info("apryse modules available, proceeding with processing")
	// If the document is not already a PDF, convert it to PDF first. This will create a new file with a .pdf extension.
	// Note that we are simply assuming that any non-PDF document is an Office document; other types will likely fail during conversion.
	if documentType != "application/pdf" {
		logger.Info("Converting document to PDF", "type", documentType, "path", filePath)
		convertedPath, convErr := convertToPDFWithLibreOffice(ctx, logger, filePath)
		if convErr != nil {
			return nil, convErr
		}
		filePath = convertedPath
		logger.Info("Conversion to PDF completed", "new_path", filePath)
	}
	hasPassword := arguments.DocumentPassword != nil && *arguments.DocumentPassword != ""
	doc := pdftron.NewPDFDoc(filePath)
	if hasPassword {
		if ok := doc.InitStdSecurityHandler(*arguments.DocumentPassword); !ok {
			return nil, fmt.Errorf("unable to initialize security handler with provided password")
		}
	}
	if !ValueOr(arguments.DisableFlattener, false) {
		logger.Info("Applying flattener to document")
		fl := pdftron.NewFlattener()
		fl.Process(doc, pdftron.FlattenerE_fast)
		logger.Info("Flattener applied")
	}
	if ValueOr(arguments.EnableOCR, false) {
		logger.Info("Performing OCR on document")
		options := pdftron.NewOCROptions()
		if len(arguments.DocumentLanguages) > 0 {
			for _, lang := range arguments.DocumentLanguages {
				options.AddLang(lang)
			}
		}
		pdftron.OCRModuleProcessPDF(doc, options)
		logger.Info("OCR processing applied")
	}
	// Per apryse, if we just do backend processing, saving with SDFDocE_remove_unused can improve performance.
	doc.Save(filePath, uint(pdftron.SDFDocE_remove_unused))
	logger.Info("Document pre-processing finished. Extracting structure now...")
	defer doc.Close()

	extractionOptions := pdftron.NewDataExtractionOptions()
	extractionOptions.SetDeepLearningAssist(ValueOr(arguments.EnableDeepLearningAssist, false))
	if len(arguments.DocumentLanguages) > 0 {
		extractionOptions.SetLanguage(strings.Join(arguments.DocumentLanguages, ","))
	}
	if hasPassword {
		extractionOptions.SetPDFPassword(*arguments.DocumentPassword)
	}
	documentStructure := pdftron.DataExtractionModuleExtractData(filePath, pdftron.DataExtractionModuleE_DocStructure, extractionOptions).(string)
	logger.Info("extracted document structure", "length", utf8.RuneCountInString(documentStructure))

	if err != nil {
		return nil, fmt.Errorf("error writing document structure to file: %w", err)
	}

	parser := NewParser(logger)
	if !ValueOr(arguments.ExcludeImages, false) {
		parser.InitializeImageExtraction(doc)
	}
	out, err := parser.Parse([]byte(documentStructure), arguments.toParserOptions())
	if err != nil {
		return nil, err
	}
	// Set the file reference to the processed PDF file path, as it may be different from the input path if conversion was needed.
	out.FileReference = &filePath
	return out, nil
}

// ParsedDocumentSchema defines the output structure matching the user supplied schema. It includes a title, page count, bounds of the parsed region and a
// nested list of elements. Each element has a title, optional HTML contents, optional child elements and source information describing where
// in the document the element came from.
type ParsedDocumentSchema struct {
	Title         string     `json:"title"`
	PageCount     int        `json:"page_count"`
	Bounds        Bounds     `json:"bounds"`
	Type          string     `json:"type,omitempty"`
	Elements      []*Element `json:"elements"`
	FileReference *string    `json:"file_reference,omitempty"`
}

// Bounds describes the range of pages parsed (1‑based inclusive indices).
type Bounds struct {
	PageStart int `json:"page_start"`
	PageEnd   int `json:"page_end"`
}

// Element corresponds to a logical section within the document.  It holds a title, optional contents rendered as HTML,
// a slice of child elements and source locations.
type Element struct {
	Title    string     `json:"title"`
	Contents string     `json:"contents,omitempty"`
	Elements []*Element `json:"elements,omitempty"`
	Sources  []Source   `json:"sources,omitempty"`
}

// Source describes a single location where an element originates from in the original PDF.
type Source struct {
	/**
	 * The page number where the element is located, 1-based.
	 */
	Page int `json:"page"`
	// Bounds is a slice of bounding rectangles associated with this element.
	// Each bounding box is a 4‑tuple [x0, y0, x1, y1] in PDF coordinates.
	Bounds [4]float64 `json:"bounds"`
}

// TextStatistics holds aggregated information about the text in a document. It currently records the most common font family
// and point size across selected pages.  Additional statistics can be added here in the future.
type TextStatistics struct {
	DefaultFont     string
	DefaultFontSize float64
}

type ImageExtractor struct {
	doc   pdftron.PDFDoc
	cache map[string]*ImageData
}

type ImageData struct {
	ID       string  `json:"id"`
	Base64   string  `json:"base64"`
	MimeType string  `json:"mime_type"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Source   *Source `json:"source"`
}

// Parser encapsulates the state and helper methods needed to parse an Apryse JSON document into the ParsedDocumentSchema structure.
// It holds per‑invocation data such as the default font, default font size and image counter map.
type Parser struct {
	logger          *slog.Logger
	defaultFont     string
	defaultFontSize float64
	imageCounter    map[int]int
	imageExtractor  *ImageExtractor
	extractedImages map[string]*ImageData
}

type ParserOptions struct {
	Title string
	Start *int
	End   *int
}

// TaskArguments represents the arguments that can be passed to configure PDF processing
// All fields are optional (pointers) to distinguish between zero values and nil (unset)
type TaskArguments struct {
	// Title for the processed document (default: "Processed document")
	Title *string `json:"title,omitempty"`
	// StartPage is the starting page number (1-based) for processing a range
	StartPage *int `json:"start_page,omitempty"`
	// EndPage is the ending page number (1-based) for processing a range
	EndPage *int `json:"end_page,omitempty"`
	// Multiple flags indicating processing hints. Missing values equate to false
	ExcludeImages            *bool    `json:"exclude_images,omitempty"`
	EnableOCR                *bool    `json:"enable_ocr,omitempty"`
	DocumentLanguages        []string `json:"document_languages,omitempty"`
	EnableDeepLearningAssist *bool    `json:"enable_deep_learning_assist,omitempty"`
	DisableFlattener         *bool    `json:"disable_flattener,omitempty"`
	DocumentPassword         *string  `json:"document_password,omitempty"`
}

// toParserOptions converts TaskArguments to ParserOptions with appropriate defaults
func (ta TaskArguments) toParserOptions() ParserOptions {
	// Default title
	title := "Processed document"
	if ta.Title != nil && *ta.Title != "" {
		title = *ta.Title
	}

	// Create parser options
	options := ParserOptions{
		Title: title,
	}

	// Set page range if provided and valid
	if ta.StartPage != nil && *ta.StartPage > 0 {
		options.Start = ta.StartPage
	}
	if ta.EndPage != nil && *ta.EndPage > 0 {
		options.End = ta.EndPage
	}

	return options
}

// NewParser constructs a new Parser instance with its internal state initialised. A new Parser should be created for each document.
func NewParser(logger *slog.Logger) *Parser {
	return &Parser{
		logger:          logger,
		imageCounter:    make(map[int]int),
		extractedImages: make(map[string]*ImageData),
	}
}

func (p *Parser) InitializeImageExtraction(doc pdftron.PDFDoc) {
	p.imageExtractor = &ImageExtractor{
		doc:   doc,
		cache: make(map[string]*ImageData),
	}
}

// Parse takes the raw Apryse JSON document (as a byte slice), parses the document, constructs a nested ParsedDocumentSchema
// and returns the JSON representation of that structure.
// The returned JSON preserves HTML tags (e.g., <span>, <p>) and is indented for readability.
func (p *Parser) Parse(data []byte, options ParserOptions) (*ParsedDocumentSchema, error) {
	// Unmarshal the input into a generic map.  We do not know the exact
	// structure beyond the fields we access later.
	var apryse map[string]interface{}
	if err := json.Unmarshal(data, &apryse); err != nil {
		return nil, fmt.Errorf("failed to unmarshal apryse json: %w", err)
	}
	// Determine the page count.  Some Apryse exports include this in
	// properties.pageCount; otherwise we infer from the pages array or
	// highest pageNumber.
	pageCount := 0
	if props, ok := apryse["properties"].(map[string]interface{}); ok {
		if pc, ok := props["pageCount"].(float64); ok {
			pageCount = int(pc)
		}
	}
	// Fallback: compute max pageNumber if pageCount is absent.
	pages, ok := apryse["pages"].([]interface{})
	if !ok {
		return nil, fmt.Errorf("unexpected structure: pages is not an array")
	}
	if pageCount == 0 {
		maxNum := 0
		for _, pIface := range pages {
			pageObj, ok := pIface.(map[string]interface{})
			if !ok {
				continue
			}
			props, ok := pageObj["properties"].(map[string]interface{})
			if !ok {
				continue
			}
			if pn, ok := props["pageNumber"].(float64); ok {
				if int(pn) > maxNum {
					maxNum = int(pn)
				}
			}
		}
		if maxNum > 0 {
			pageCount = maxNum
		} else {
			pageCount = len(pages)
		}
	}
	startPage := 1
	if options.Start != nil && *options.Start >= 1 && *options.Start <= pageCount {
		startPage = *options.Start
	}
	endPage := pageCount
	if options.End != nil && *options.End >= startPage && *options.End <= pageCount {
		endPage = *options.End
	}
	// Compute text statistics on the pages to determine the default font family and default point size
	p.computeTextStatistics(pages, startPage, endPage)
	// Prepare the result schema with metadata.
	result := ParsedDocumentSchema{
		Title:     options.Title,
		PageCount: pageCount,
		Bounds: Bounds{
			PageStart: startPage,
			PageEnd:   endPage,
		},
		Type:     "standard",
		Elements: []*Element{},
	}
	// stack maintains the current hierarchy of elements during parsing. The last element in the slice is the current parent.
	// Each new section pushes onto the stack; completing a section pops elements accordingly.
	var stack []*Element
	// Iterate through pages in order.  Skip pages that are outside the requested bounds or are table of contents pages.
	for _, pIface := range pages {
		pageObj, ok := pIface.(map[string]interface{})
		if !ok {
			continue
		}
		props, _ := pageObj["properties"].(map[string]interface{})
		pnF, _ := props["pageNumber"].(float64)
		pageNum := int(pnF)
		if pageNum < startPage || pageNum > endPage {
			continue
		}
		if p.isTableOfContentsPage(pageObj) {
			continue
		}
		// Extract elements and sort them top‑to‑bottom by y coordinate.  If rect is absent, preserve the original order.
		elems, ok := pageObj["elements"].([]interface{})
		if !ok {
			continue
		}
		sort.SliceStable(elems, func(i, j int) bool {
			ri, _ := p.getRect(elems[i])
			rj, _ := p.getRect(elems[j])
			return ri[1] < rj[1]
		})
		// Process each element sequentially.
		for _, el := range elems {
			elMap, ok := el.(map[string]interface{})
			if !ok {
				continue
			}
			typ, _ := elMap["type"].(string)
			switch typ {
			case "list":
				p.handleList(elMap, &result, &stack, pageNum)
			case "paragraph":
				// detect numeric headings embedded in paragraphs
				text := p.extractTextFromContents(elMap["contents"])
				if label, rest, ok := p.extractSectionFromParagraph(text); ok {
					// the paragraph begins with a numeric section (e.g. "7.1 Form …")
					depth := len(strings.Split(strings.TrimSuffix(label, "."), "."))
					title := strings.TrimSpace(label + " " + rest)
					elem := &Element{
						Title:    title,
						Contents: "",
						Elements: []*Element{},
						Sources:  []Source{},
					}
					if b, okRect := p.getRect(elMap); okRect {
						elem.Sources = append(elem.Sources, Source{Page: pageNum, Bounds: b})
					}
					// adjust the stack for the new depth
					for len(stack) >= depth {
						stack = stack[:len(stack)-1]
					}
					if len(stack) == 0 {
						result.Elements = append(result.Elements, elem)
					} else {
						parent := stack[len(stack)-1]
						parent.Elements = append(parent.Elements, elem)
					}
					stack = append(stack, elem)
					// skip normal paragraph processing
					continue
				}

				// existing paragraph handling (append to current element)
				if len(stack) == 0 {
					continue
				}
				html := p.extractHTMLFromContents(elMap["contents"])
				if html != "" {
					curr := stack[len(stack)-1]
					if curr.Contents != "" && !strings.HasSuffix(curr.Contents, "\n") {
						curr.Contents += "\n"
					}
					curr.Contents += "<p>" + html + "</p>"
					if b, ok := p.getRect(elMap); ok {
						curr.Sources = append(curr.Sources, Source{Page: pageNum, Bounds: b})
					}
				}
			case "heading":
				// Heuristic for top-level sections: if heading level is 1 and text begins with "SECTION", "CHAPTER" or "PART" followed by a
				// number, start a new root-level element. Otherwise, append heading as inline content.
				text := p.extractTextFromContents(elMap["contents"])
				levelF, hasLevel := elMap["level"].(float64)
				createdSection := false
				if hasLevel && int(levelF) == 1 {
					upper := strings.ToUpper(strings.TrimSpace(text))
					fields := strings.Fields(upper)
					if len(fields) >= 2 {
						first := fields[0]
						if first == "SECTION" || first == "CHAPTER" || first == "PART" {
							numToken := strings.Trim(fields[1], ":.")
							numToken = strings.Trim(numToken, ".")
							if _, err := strconv.Atoi(numToken); err == nil {
								// New section
								elem := &Element{
									Title:    text,
									Contents: "",
									Elements: []*Element{},
									Sources:  []Source{},
								}
								bounds, ok := p.getRect(elMap)
								if ok {
									elem.Sources = append(elem.Sources, Source{
										Page:   pageNum,
										Bounds: bounds,
									})
								}

								// Reset the stack and append to root
								stack = stack[:0]
								result.Elements = append(result.Elements, elem)
								stack = append(stack, elem)
								createdSection = true
							}
						}
					}
				}
				if !createdSection {
					if len(stack) > 0 {
						html := p.extractHTMLFromContents(elMap["contents"])
						if html != "" {
							curr := stack[len(stack)-1]
							if curr.Contents != "" && !strings.HasSuffix(curr.Contents, "\n") {
								curr.Contents += "\n"
							}
							curr.Contents += "<p>" + html + "</p>"
							// Add the heading's bounding box to the current element's sources
							if b, ok := p.getRect(elMap); ok {
								curr.Sources = append(curr.Sources, Source{
									Page:   pageNum,
									Bounds: b,
								})
							}
						}
					}
				}
			case "table":
				if len(stack) == 0 {
					continue
				}
				html := p.tableToHTML(elMap)
				if html != "" {
					curr := stack[len(stack)-1]
					if curr.Contents != "" && !strings.HasSuffix(curr.Contents, "\n") {
						curr.Contents += "\n"
					}
					curr.Contents += html
					// Add the table's bounding box to the current element's sources
					if b, ok := p.getRect(elMap); ok {
						curr.Sources = append(curr.Sources, Source{
							Page:   pageNum,
							Bounds: b,
						})
					}
				}
			case "image":
				if len(stack) == 0 {
					continue
				}
				idx := p.imageCounter[pageNum]
				p.imageCounter[pageNum] = idx + 1
				fileName := fmt.Sprintf("page%d_img%d.png", pageNum, idx)
				bounds, hasBounds := p.getRect(elMap)
				var source *Source
				if hasBounds {
					source = &Source{
						Page:   pageNum,
						Bounds: bounds,
					}
				}

				var imageData *ImageData

				if p.imageExtractor != nil && hasBounds && source != nil {
					extracted, err := p.imageExtractor.ExtractImageFromRect(pageNum, idx, source)
					if err == nil && extracted != nil {
						imageData = extracted
						p.extractedImages[fileName] = extracted
					}
				} else {
					p.logger.Warn("image extractor not initialized or image has no bounds; skipping image extraction", "page", pageNum, "index", idx)
				}

				curr := stack[len(stack)-1]
				if curr.Contents != "" && !strings.HasSuffix(curr.Contents, "\n") {
					curr.Contents += "\n"
				}

				// create the html with the image
				if imageData != nil && imageData.Base64 != "" {

					curr.Contents += fmt.Sprintf(
						`<img src="data:%s;base64,%s" id="%s" width="%d" height="%d" data-bounds="%.2f,%.2f,%.2f,%.2f" alt="Extracted image from page %d" />`,
						imageData.MimeType,
						imageData.Base64,
						fileName,
						imageData.Width,
						imageData.Height,
						bounds[0], bounds[1], bounds[2], bounds[3],
						pageNum,
					)
				} else {
					// Fallback to original placeholder
					curr.Contents += fmt.Sprintf(
						`<img src="%s.png" id="%s" data-bounds="%.2f,%.2f,%.2f,%.2f" alt="Image placeholder" />`,
						fileName,
						fileName,
						bounds[0], bounds[1], bounds[2], bounds[3],
					)
				}
				// Record this image's bounding box in the current element's sources
				if b, ok := p.getRect(elMap); ok {
					curr.Sources = append(curr.Sources, Source{
						Page:   pageNum,
						Bounds: b,
					})
				}
			}
		}
	}
	return &result, nil
}

// computeTextStatistics scans the selected pages and counts occurrences of font families and point sizes to determine the most common values.
// The resulting default font and size are stored on the Parser instance.
func (p *Parser) computeTextStatistics(pages []interface{}, startPage, endPage int) {
	fontCounts := make(map[string]int)
	sizeCounts := make(map[float64]int)
	// Helper to accumulate counts from a slice of spans.
	accumulate := func(spans []interface{}) {
		for _, s := range spans {
			spanMap, ok := s.(map[string]interface{})
			if !ok {
				continue
			}
			styleMap, _ := spanMap["style"].(map[string]interface{})
			if styleMap != nil {
				if fontFace, ok := styleMap["fontFace"].(string); ok && fontFace != "" {
					fontCounts[fontFace]++
				}
				switch v := styleMap["pointSize"].(type) {
				case float64:
					sizeCounts[v]++
				case int:
					sizeCounts[float64(v)]++
				}
			}
		}
	}
	// Recursive walk through list structures to accumulate span counts.
	var walkList func(map[string]interface{})
	walkList = func(lst map[string]interface{}) {
		items, ok := lst["items"].([]interface{})
		if !ok {
			p.logger.Debug("list without items field detected")
			return
		}
		for _, itemIface := range items {
			item, ok := itemIface.(map[string]interface{})
			if !ok {
				continue
			}
			if body, ok := item["body"].(map[string]interface{}); ok {
				parts, _ := body["contents"].([]interface{})
				for _, pIface := range parts {
					pMap, ok := pIface.(map[string]interface{})
					if !ok {
						continue
					}
					ct, _ := pMap["type"].(string)
					if ct == "paragraph" || ct == "heading" {
						if contentsSlice, ok := pMap["contents"].([]interface{}); ok {
							accumulate(contentsSlice)
						}
					}
				}
			}
			if nested, ok := item["items"].([]interface{}); ok {
				for _, nIface := range nested {
					if nMap, ok := nIface.(map[string]interface{}); ok {
						walkList(nMap)
					}
				}
			}
		}
	}
	// Iterate through pages to collect font and size counts.
	for _, pIface := range pages {
		pageObj, ok := pIface.(map[string]interface{})
		if !ok {
			continue
		}
		props, _ := pageObj["properties"].(map[string]interface{})
		pnF, _ := props["pageNumber"].(float64)
		pageNum := int(pnF)
		if pageNum < startPage || pageNum > endPage {
			continue
		}
		if p.isTableOfContentsPage(pageObj) {
			continue
		}
		elems, ok := pageObj["elements"].([]interface{})
		if !ok {
			continue
		}
		for _, elIface := range elems {
			elMap, ok := elIface.(map[string]interface{})
			if !ok {
				continue
			}
			typ, _ := elMap["type"].(string)
			switch typ {
			case "paragraph", "heading":
				if contentsSlice, ok := elMap["contents"].([]interface{}); ok {
					accumulate(contentsSlice)
				}
			case "list":
				walkList(elMap)
			case "table":
				trs, ok := elMap["trs"].([]interface{})
				if !ok {
					p.logger.Warn("table without trs field", "page", pageNum, "table", elMap)
					continue
				}
				for _, trIface := range trs {
					trMap, ok := trIface.(map[string]interface{})
					if !ok {
						continue
					}
					tds, ok := trMap["tds"].([]interface{})
					if !ok {
						p.logger.Warn("tr without tds field", "page", pageNum, "tr", trMap)
						continue
					}
					for _, tdIface := range tds {
						tdMap, ok := tdIface.(map[string]interface{})
						if !ok {
							continue
						}
						contentsRaw, ok := tdMap["contents"].([]interface{})
						if !ok {
							p.logger.Warn("td without contents field", "page", pageNum, "td", tdMap)
							continue
						}
						for _, paraIface := range contentsRaw {
							paraMap, ok := paraIface.(map[string]interface{})
							if !ok {
								continue
							}
							if contents, ok := paraMap["contents"].([]interface{}); ok {
								accumulate(contents)
							}
						}
					}
				}
			}
		}
	}
	// Determine the most common font and size.
	p.defaultFont = ""
	maxFontCount := 0
	for font, c := range fontCounts {
		if c > maxFontCount {
			maxFontCount = c
			p.defaultFont = font
		}
	}
	p.defaultFontSize = 0
	maxSizeCount := 0
	for size, c := range sizeCounts {
		if c > maxSizeCount {
			maxSizeCount = c
			p.defaultFontSize = size
		}
	}
}

// handleList processes a list element from the Apryse output. It unwraps nested lists and list items, constructs Element nodes with titles and
// contents and manages the hierarchy using the supplied stack.  Each list item with a numeric label becomes a new Element.  Nested lists within
// a list item are processed recursively.  Bullet items (non-numeric labels) are accumulated into a <ul> and appended to the current element.
func (p *Parser) handleList(lst map[string]interface{}, result *ParsedDocumentSchema, stack *[]*Element, pageNum int) {
	itemsRaw, ok := lst["items"].([]interface{})
	if !ok {
		return
	}
	var bulletItems []string
	var bulletSources []Source
	flushBullets := func() {
		if len(bulletItems) == 0 {
			return
		}
		ul := "<ul>" + strings.Join(bulletItems, "") + "</ul>"
		if len(*stack) > 0 {
			curr := (*stack)[len(*stack)-1]
			if curr.Contents != "" && !strings.HasSuffix(curr.Contents, "\n") {
				curr.Contents += "\n"
			}
			curr.Contents += ul
			// Add bullet sources to the current element
			curr.Sources = append(curr.Sources, bulletSources...)
		} else {
			elem := &Element{
				Title:    "",
				Contents: ul,
				Sources:  bulletSources,
			}
			result.Elements = append(result.Elements, elem)
		}
		bulletItems = nil
		bulletSources = nil
	}
	for _, itemIface := range itemsRaw {
		item, ok := itemIface.(map[string]interface{})
		if !ok {
			continue
		}
		if _, hasLabel := item["label"]; !hasLabel {
			flushBullets()
			p.handleList(item, result, stack, pageNum)
			continue
		}
		labelMap, _ := item["label"].(map[string]interface{})
		labelText, _ := labelMap["text"].(string)
		if labelText == "" {
			continue
		}
		if !p.isNumericLabel(labelText) {
			// Build HTML for bullet body; multiple paragraphs separated by <br/>
			var bodyHTML strings.Builder
			if body, ok := item["body"].(map[string]interface{}); ok {
				if parts, ok := body["contents"].([]interface{}); ok {
					for i, partIface := range parts {
						partMap, ok := partIface.(map[string]interface{})
						if ok {
							htmlPart := p.extractHTMLFromContents(partMap["contents"])
							if htmlPart != "" {
								bodyHTML.WriteString(htmlPart)
							}
							if i < len(parts)-1 {
								bodyHTML.WriteString("<br/>")
							}
						}
					}
				}
			}
			bulletItems = append(bulletItems, "<li>"+bodyHTML.String()+"</li>")
			// Collect source information for this bullet item
			if bounds, ok := p.getRect(item); ok {
				bulletSources = append(bulletSources, Source{
					Page:   pageNum,
					Bounds: bounds,
				})
			}
			// Process nested lists within bullet
			if nestedRaw, ok := item["items"].([]interface{}); ok {
				for _, nestedIface := range nestedRaw {
					if nested, ok := nestedIface.(map[string]interface{}); ok {
						p.handleList(nested, result, stack, pageNum)
					}
				}
			}
			continue
		}
		// Numeric label: flush bullets before creating a new element.
		flushBullets()
		cleanLabel := strings.TrimSuffix(labelText, ".")
		parts := strings.Split(cleanLabel, ".")
		depth := len(parts)
		// Extract body to derive title and remainder
		body, _ := item["body"].(map[string]interface{})
		title, remainderHTML := p.parseBody(body)
		fullTitle := strings.TrimSpace(labelText + " " + title)
		elem := &Element{
			Title:    fullTitle,
			Contents: "",
			Elements: []*Element{},
			Sources:  []Source{},
		}
		bounds, ok := p.getRect(item)
		if ok {
			elem.Sources = append(elem.Sources, Source{
				Page:   pageNum,
				Bounds: bounds,
			})
		}
		if remainderHTML != "" {
			elem.Contents = remainderHTML
		}
		// Adjust stack to match depth
		for len(*stack) >= depth {
			*stack = (*stack)[:len(*stack)-1]
		}
		if len(*stack) == 0 {
			result.Elements = append(result.Elements, elem)
		} else {
			parent := (*stack)[len(*stack)-1]
			parent.Elements = append(parent.Elements, elem)
		}
		*stack = append(*stack, elem)
		// Process nested lists inside this numeric item
		if nestedRaw, ok := item["items"].([]interface{}); ok {
			for _, nestedIface := range nestedRaw {
				if nested, ok := nestedIface.(map[string]interface{}); ok {
					p.handleList(nested, result, stack, pageNum)
				}
			}
		}
	}
	flushBullets()
}

// parseBody inspects the body of a list item and returns the title and the remainder as HTML.
// The first heading or paragraph defines the title. For paragraphs, text up to the first period (inclusive) becomes the title and
// the remainder (with styling) becomes the initial content.
func (p *Parser) parseBody(body map[string]interface{}) (string, string) {
	if body == nil {
		return "", ""
	}
	contents, ok := body["contents"].([]interface{})
	if !ok || len(contents) == 0 {
		return "", ""
	}
	for idx, partIface := range contents {
		part, ok := partIface.(map[string]interface{})
		if !ok {
			continue
		}
		partType, _ := part["type"].(string)
		switch partType {
		case "heading":
			t := p.extractTextFromContents(part["contents"])
			return strings.TrimSpace(t), ""
		case "paragraph":
			text := p.extractTextFromContents(part["contents"])
			splitIdx := strings.Index(text, ". ")
			if splitIdx == -1 {
				return strings.TrimSpace(text), ""
			}
			titlePart := strings.TrimSpace(text[:splitIdx])
			skipChars := splitIdx + len(". ")
			remHTML := p.extractHTMLRemainder(part["contents"], skipChars)
			var remainder strings.Builder
			if remHTML != "" {
				remainder.WriteString("<p>")
				remainder.WriteString(remHTML)
				remainder.WriteString("</p>")
			}
			// append any following paragraphs as part of the remainder
			for j := idx + 1; j < len(contents); j++ {
				nextPart, ok := contents[j].(map[string]interface{})
				if !ok {
					continue
				}
				if nextPart["type"] == "paragraph" {
					paraHTML := p.extractHTMLFromContents(nextPart["contents"])
					if paraHTML != "" {
						if remainder.Len() > 0 {
							remainder.WriteString("\n")
						}
						remainder.WriteString("<p>")
						remainder.WriteString(paraHTML)
						remainder.WriteString("</p>")
					}
				}
			}
			return titlePart, remainder.String()
		}
	}
	return "", ""
}

// extractTextFromContents concatenates span texts into a plain string, inserting spaces between spans when necessary to avoid words running
// together while not adding spaces before punctuation.
func (p *Parser) extractTextFromContents(contents interface{}) string {
	spans, ok := contents.([]interface{})
	if !ok {
		return ""
	}
	var b strings.Builder
	var lastRune rune
	var hasLast bool
	for _, s := range spans {
		span, ok := s.(map[string]interface{})
		if !ok {
			continue
		}
		txt, ok := span["text"].(string)
		if !ok || txt == "" {
			continue
		}
		firstRune, _ := utf8DecodeFirstRuneInString(txt)
		if hasLast {
			if !isWhitespace(lastRune) && !isWhitespace(firstRune) && !isPunctuation(firstRune) {
				b.WriteRune(' ')
			}
		}
		b.WriteString(txt)
		lr, _ := utf8DecodeLastRuneInString(txt)
		lastRune = lr
		hasLast = true
	}
	return b.String()
}

// spanToHTML converts a span to an HTML <span> tag with inline CSS based on its style. Default font family and size are omitted if they match
// Parser.defaultFont and Parser.defaultFontSize.
func (p *Parser) spanToHTML(span map[string]interface{}) string {
	txt, ok := span["text"].(string)
	if !ok || txt == "" {
		return ""
	}
	styleMap, _ := span["style"].(map[string]interface{})
	var styles []string
	if styleMap != nil {
		if fontFace, ok := styleMap["fontFace"].(string); ok {
			if p.defaultFont == "" || fontFace != p.defaultFont {
				styles = append(styles, fmt.Sprintf("font-family:'%s'", fontFace))
			}
		}
		switch v := styleMap["pointSize"].(type) {
		case float64:
			if p.defaultFontSize == 0 || v != p.defaultFontSize {
				styles = append(styles, fmt.Sprintf("font-size:%gpt", v))
			}
		case int:
			fv := float64(v)
			if p.defaultFontSize == 0 || fv != p.defaultFontSize {
				styles = append(styles, fmt.Sprintf("font-size:%dpt", v))
			}
		}
		if boldVal, ok := styleMap["bold"].(bool); ok && boldVal {
			styles = append(styles, "font-weight:bold")
		} else if weight, ok := styleMap["weight"].(float64); ok {
			if weight >= 600 {
				styles = append(styles, "font-weight:bold")
			}
		} else if weightInt, ok := styleMap["weight"].(int); ok {
			if weightInt >= 600 {
				styles = append(styles, "font-weight:bold")
			}
		}
		if italicVal, ok := styleMap["italic"].(bool); ok && italicVal {
			styles = append(styles, "font-style:italic")
		}
		if underlineVal, ok := styleMap["underline"].(bool); ok && underlineVal {
			styles = append(styles, "text-decoration:underline")
		}
	}
	styleStr := strings.Join(styles, "; ")
	if styleStr != "" {
		styleStr = " style=\"" + styleStr + "\""
	}
	return "<span" + styleStr + ">" + htmlEscape(txt) + "</span>"
}

// extractHTMLFromContents converts a slice of spans into a single HTML string, wrapping each span with styling and inserting spaces between
// spans when appropriate.
func (p *Parser) extractHTMLFromContents(contents interface{}) string {
	spans, ok := contents.([]interface{})
	if !ok {
		return ""
	}
	var b strings.Builder
	var lastRune rune
	var hasLast bool
	for _, s := range spans {
		spanMap, ok := s.(map[string]interface{})
		if !ok {
			continue
		}
		txt, ok := spanMap["text"].(string)
		if !ok || txt == "" {
			continue
		}
		firstRune, _ := utf8DecodeFirstRuneInString(txt)
		if hasLast {
			if !isWhitespace(lastRune) && !isWhitespace(firstRune) && !isPunctuation(firstRune) {
				b.WriteString(" ")
			}
		}
		b.WriteString(p.spanToHTML(spanMap))
		lr, _ := utf8DecodeLastRuneInString(txt)
		lastRune = lr
		hasLast = true
	}
	return b.String()
}

// extractHTMLRemainder returns the HTML representation of spans after skipping a specified number of characters (counted in runes).
// It preserves styling and spacing heuristics.
func (p *Parser) extractHTMLRemainder(contents interface{}, skipChars int) string {
	spans, ok := contents.([]interface{})
	if !ok {
		return ""
	}
	var b strings.Builder
	var lastRune rune
	var hasLast bool
	charsSkipped := 0
	for _, s := range spans {
		spanMap, ok := s.(map[string]interface{})
		if !ok {
			continue
		}
		txt, ok := spanMap["text"].(string)
		if !ok || txt == "" {
			continue
		}
		runes := []rune(txt)
		startIndex := 0
		if charsSkipped < skipChars {
			remainingSkip := skipChars - charsSkipped
			if remainingSkip >= len(runes) {
				charsSkipped += len(runes)
				lastRune = runes[len(runes)-1]
				hasLast = true
				continue
			}
			startIndex = remainingSkip
			charsSkipped += startIndex
			if startIndex > 0 {
				lastRune = runes[startIndex-1]
				hasLast = true
			}
		}
		if startIndex >= len(runes) {
			continue
		}
		textRemaining := string(runes[startIndex:])
		firstRune, _ := utf8DecodeFirstRuneInString(textRemaining)
		if hasLast {
			if !isWhitespace(lastRune) && !isWhitespace(firstRune) && !isPunctuation(firstRune) {
				b.WriteString(" ")
			}
		}
		truncatedSpan := make(map[string]interface{})
		for k, v := range spanMap {
			truncatedSpan[k] = v
		}
		truncatedSpan["text"] = textRemaining
		b.WriteString(p.spanToHTML(truncatedSpan))
		lr, _ := utf8DecodeLastRuneInString(textRemaining)
		lastRune = lr
		hasLast = true
		charsSkipped += len(runes) - startIndex
	}
	return b.String()
}

// getRect extracts a bounding box from an element or returns zeros.
func (p *Parser) getRect(el interface{}) ([4]float64, bool) {
	var bounds [4]float64
	m, ok := el.(map[string]interface{})
	if !ok {
		return bounds, false
	}
	rectVal, ok := m["rect"]
	if !ok {
		return bounds, false
	}
	rectSlice, ok := rectVal.([]interface{})
	if !ok || len(rectSlice) != 4 {
		return bounds, false
	}
	for i := 0; i < 4; i++ {
		switch v := rectSlice[i].(type) {
		case float64:
			bounds[i] = v
		case int:
			bounds[i] = float64(v)
		case string:
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				bounds[i] = f
			}
		}
	}
	return bounds, true
}

// htmlEscape escapes a string for safe inclusion in HTML.
func htmlEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}

// isTableOfContentsPage returns true if a page is likely a table of contents.
func (p *Parser) isTableOfContentsPage(page map[string]interface{}) bool {
	elems, ok := page["elements"].([]interface{})
	if !ok {
		return false
	}
	for _, e := range elems {
		m, ok := e.(map[string]interface{})
		if !ok {
			continue
		}
		if typ, ok := m["type"].(string); ok {
			if typ == "toc" {
				return true
			}
			if typ == "heading" {
				txt := p.extractTextFromContents(m["contents"])
				if strings.Contains(strings.ToUpper(txt), "CONTENTS") {
					return true
				}
			}
		}
	}
	return false
}

// isWhitespace tests whether a rune is whitespace.
func isWhitespace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n' || r == '\r'
}

// isPunctuation returns true for punctuation that should not be preceded by a space.
func isPunctuation(r rune) bool {
	switch r {
	case '.', ',', ';', ':', '?', '!', ')', ']', '}', '\'', '"',
		'．', '｡', '。', '･', '・', '․', '‧': // treat full‑width dots as punctuation
		return true
	}
	return false
}

func (p *Parser) whatDigit(digit rune) int {
	var name = runenames.Name(digit)
	switch {
	case strings.Contains(name, "DIGIT ZERO"):
		return 0
	case strings.Contains(name, "DIGIT ONE"):
		return 1
	case strings.Contains(name, "DIGIT TWO"):
		return 2
	case strings.Contains(name, "DIGIT THREE"):
		return 3
	case strings.Contains(name, "DIGIT FOUR"):
		return 4
	case strings.Contains(name, "DIGIT FIVE"):
		return 5
	case strings.Contains(name, "DIGIT SIX"):
		return 6
	case strings.Contains(name, "DIGIT SEVEN"):
		return 7
	case strings.Contains(name, "DIGIT EIGHT"):
		return 8
	case strings.Contains(name, "DIGIT NINE"):
		return 9
	default:
		return 0
	}
}

// isNumericLabel reports whether a label string represents a numeric section identifier.
func (p *Parser) isNumericLabel(label string) bool {
	if label == "" {
		return false
	}

	// Normalize string and resolve any Unicode text to it's ASCII variant
	var normalized []rune
	for _, r := range label {
		switch {
		// Full-width period and other dot-like characters
		case r == '．', r == '｡', r == '。', r == '･', r == '・', r == '․', r == '‧':
			normalized = append(normalized, '.')
		// Full-width parentheses
		case r == '（':
			normalized = append(normalized, '(')
		case r == '）':
			normalized = append(normalized, ')')
		case unicode.IsDigit(r):
			normalized = append(normalized, rune('0'+p.whatDigit(r)))
		default:
			normalized = append(normalized, unicode.ToLower(r))
		}
	}

	label = strings.TrimSpace(string(normalized))

	// Handle common OCR artifacts
	label = strings.ReplaceAll(label, "l.", "1.")
	label = strings.ReplaceAll(label, "I.", "1.")
	label = strings.ReplaceAll(label, "|.", "1.")

	// Standard numeric label (1, 1.2, 3.4.5)
	clean := strings.TrimSuffix(label, ".")
	if clean == "" {
		return false
	}
	parts := strings.Split(clean, ".")
	for _, part := range parts {
		if part == "" {
			return false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}

// tableToHTML converts a table element into an HTML table string.
func (p *Parser) tableToHTML(table map[string]interface{}) string {
	trsRaw, ok := table["trs"].([]interface{})
	if !ok {
		return ""
	}
	var b strings.Builder
	b.WriteString("<table>")
	for _, trIface := range trsRaw {
		trMap, ok := trIface.(map[string]interface{})
		if !ok {
			continue
		}
		b.WriteString("<tr>")
		tdsRaw, ok := trMap["tds"].([]interface{})
		if ok {
			for _, tdIface := range tdsRaw {
				tdMap, ok := tdIface.(map[string]interface{})
				if !ok {
					continue
				}
				cellType, _ := tdMap["type"].(string)
				if cellType != "th" {
					cellType = "td"
				}
				b.WriteString("<" + cellType)
				switch v := tdMap["colSpan"].(type) {
				case float64:
					if v > 1 {
						b.WriteString(fmt.Sprintf(" colspan=\"%d\"", int(v)))
					}
				case int:
					if v > 1 {
						b.WriteString(fmt.Sprintf(" colspan=\"%d\"", v))
					}
				}
				switch v := tdMap["rowSpan"].(type) {
				case float64:
					if v > 1 {
						b.WriteString(fmt.Sprintf(" rowspan=\"%d\"", int(v)))
					}
				case int:
					if v > 1 {
						b.WriteString(fmt.Sprintf(" rowspan=\"%d\"", v))
					}
				}
				b.WriteString(">")
				if contentsRaw, ok := tdMap["contents"].([]interface{}); ok {
					for i, paraIface := range contentsRaw {
						paraMap, ok := paraIface.(map[string]interface{})
						if !ok {
							continue
						}
						paraHTML := p.extractHTMLFromContents(paraMap["contents"])
						if paraHTML != "" {
							b.WriteString(paraHTML)
						}
						if i < len(contentsRaw)-1 {
							b.WriteString("<br/>")
						}
					}
				}
				b.WriteString("</" + cellType + ">")
			}
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</table>")
	return b.String()
}

// extractSectionFromParagraph Extracts a section label from a paragraph. If the first token is a numeric
// label (e.g. "7.1" or "７．１") followed by more text, it returns the normalized label and the remainder. Otherwise, ok=false.
func (p *Parser) extractSectionFromParagraph(text string) (label, remainder string, ok bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", "", false
	}
	// isolate first whitespace-separated token
	var first, rest string
	for i, r := range text {
		if unicode.IsSpace(r) {
			first = text[:i]
			rest = strings.TrimSpace(text[i:])
			break
		}
	}
	if first == "" || rest == "" || !p.isNumericLabel(first) {
		return "", "", false
	}
	// normalize full‑width digits and dots
	var norm []rune
	for _, r := range first {
		switch {
		case r == '．' || r == '｡' || r == '。' || r == '･' || r == '・' || r == '․' || r == '‧':
			norm = append(norm, '.')
		case unicode.IsDigit(r):
			d := p.whatDigit(r)
			if d >= 0 {
				norm = append(norm, rune('0'+d))
			} else {
				norm = append(norm, r)
			}
		default:
			norm = append(norm, unicode.ToLower(r))
		}
	}
	label = strings.TrimSuffix(string(norm), ".")
	return label, rest, true
}

// ExtractImageFromRect creates an image by rasterizing a specific rectangular region of a PDF page.
func (ie *ImageExtractor) ExtractImageFromRect(pageNum int, imageIndex int, source *Source) (*ImageData, error) {
	// Check cache first to avoid duplicate extraction
	cacheKey := fmt.Sprintf("page%d_img%d", pageNum, imageIndex)

	if cached, exists := ie.cache[cacheKey]; exists {
		return cached, nil
	}

	page := ie.doc.GetPage(uint(pageNum))
	if page == nil {
		return nil, fmt.Errorf("page %d not found", pageNum)
	}

	// Create PDFDraw for rasterization
	draw := pdftron.NewPDFDraw()
	defer draw.Destroy()

	// Set high DPI for good quality (150 DPI is a good balance)
	dpi := 150.0
	draw.SetDPI(dpi)

	// Get page dimensions
	pageCropBox := page.GetCropBox()
	pageHeight := pageCropBox.GetY2() - pageCropBox.GetY1()

	// Calculate the clip rectangle from the source bounds
	// PDF coordinates: (0,0) is bottom-left, but rasterizer uses top-left
	// So we need to flip the Y coordinate
	bounds := source.Bounds
	x1, y1, x2, y2 := bounds[0], bounds[1], bounds[2], bounds[3]

	// Convert PDF coordinates to rasterizer coordinates
	// Flip Y axis: new_y = pageHeight - old_y
	clipY1 := pageHeight - y2 // top in rasterizer coordinates
	clipY2 := pageHeight - y1 // bottom in rasterizer coordinates

	clipRect := pdftron.NewRect(x1, clipY1, x2, clipY2)

	// Set the clip rectangle
	draw.SetPageBox(pdftron.PageE_crop)
	draw.SetClipRect(clipRect)

	// Calculate output image size based on DPI and clip rectangle dimensions
	clipWidth := x2 - x1
	clipHeight := y2 - y1
	outputWidth := int((clipWidth * dpi) / 72.0) // 72 points per inch
	outputHeight := int((clipHeight * dpi) / 72.0)

	// Export to PNG using a temporary file approach
	// This is more reliable than trying to work with bitmaps directly
	tempFile := fmt.Sprintf("/tmp/pdftron_screenshot_%d_%d.png", os.Getpid(), imageIndex)
	defer os.Remove(tempFile)

	// Export the clipped region directly to PNG
	draw.Export(page, tempFile, "PNG")

	// Read the PNG data
	pngData, err := os.ReadFile(tempFile)
	if err != nil || len(pngData) == 0 {
		// Fallback to placeholder if rendering failed
		return &ImageData{
			ID:       fmt.Sprintf("page%d_img%d", pageNum, imageIndex),
			Base64:   "",
			MimeType: "image/png",
			Width:    outputWidth,
			Height:   outputHeight,
			Source:   source,
		}, nil
	}

	// Create ImageData
	imageData := &ImageData{
		ID:       fmt.Sprintf("page%d_img%d", pageNum, imageIndex),
		Base64:   base64.StdEncoding.EncodeToString(pngData),
		MimeType: "image/png",
		Width:    outputWidth,
		Height:   outputHeight,
		Source:   source,
	}

	// Cache the result
	ie.cache[cacheKey] = imageData

	return imageData, nil
}
