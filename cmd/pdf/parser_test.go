package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	DEFAULTSTYLESPAN string = "<span style=\"font-family:'Arial'; font-size:12pt\">"
)

// Mock PDFTron dependencies since we can't easily test the actual PDFTron integration
type MockPDFDoc struct {
	mock.Mock
}

func (m *MockPDFDoc) Close() {
	m.Called()
}

func (m *MockPDFDoc) Save(path string, flags uint) {
	m.Called(path, flags)
}

func (m *MockPDFDoc) GetPage(pageNum uint) interface{} {
	args := m.Called(pageNum)
	return args.Get(0)
}

// Helper function to create a test logger
func createTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// Helper function to create mock Apryse JSON data
func createMockApryseData(pages []interface{}) map[string]interface{} {
	return map[string]interface{}{
		"properties": map[string]interface{}{
			"pageCount": float64(len(pages)),
		},
		"pages": pages,
	}
}

func createMockPage(pageNum int, elements []interface{}) map[string]interface{} {
	return map[string]interface{}{
		"properties": map[string]interface{}{
			"pageNumber": float64(pageNum),
		},
		"elements": elements,
	}
}

func createMockParagraph(text string, rect [4]float64) map[string]interface{} {
	return map[string]interface{}{
		"type": "paragraph",
		"rect": []interface{}{rect[0], rect[1], rect[2], rect[3]},
		"contents": []interface{}{
			map[string]interface{}{
				"text": text,
				"style": map[string]interface{}{
					"fontFace":  "Arial",
					"pointSize": 12.0,
					"bold":      false,
					"italic":    false,
				},
			},
		},
	}
}

func createMockHeading(text string, level int, rect [4]float64) map[string]interface{} {
	return map[string]interface{}{
		"type":  "heading",
		"level": float64(level),
		"rect":  []interface{}{rect[0], rect[1], rect[2], rect[3]},
		"contents": []interface{}{
			map[string]interface{}{
				"text": text,
				"style": map[string]interface{}{
					"fontFace":  "Arial",
					"pointSize": 14.0,
					"bold":      true,
				},
			},
		},
	}
}

func createMockList(items []interface{}) map[string]interface{} {
	return map[string]interface{}{
		"type":  "list",
		"items": items,
	}
}

func createMockListItem(label string, bodyText string, rect [4]float64) map[string]interface{} {
	item := map[string]interface{}{
		"rect": []interface{}{rect[0], rect[1], rect[2], rect[3]},
		"body": map[string]interface{}{
			"contents": []interface{}{
				map[string]interface{}{
					"type": "paragraph",
					"contents": []interface{}{
						map[string]interface{}{
							"text": bodyText,
							"style": map[string]interface{}{
								"fontFace":  "Arial",
								"pointSize": 12.0,
							},
						},
					},
				},
			},
		},
	}

	if label != "" {
		item["label"] = map[string]interface{}{
			"text": label,
		}
	}

	return item
}

func TestTaskArguments_toParserOptions(t *testing.T) {
	tests := []struct {
		name     string
		args     TaskArguments
		expected ParserOptions
	}{
		{
			name: "all fields set",
			args: TaskArguments{
				Title:     stringPtr("Custom Title"),
				StartPage: intPtr(5),
				EndPage:   intPtr(10),
			},
			expected: ParserOptions{
				Title: "Custom Title",
				Start: intPtr(5),
				End:   intPtr(10),
			},
		},
		{
			name: "empty title defaults to standard",
			args: TaskArguments{
				Title:     stringPtr(""),
				StartPage: intPtr(2),
			},
			expected: ParserOptions{
				Title: "Processed document",
				Start: intPtr(2),
			},
		},
		{
			name: "nil values ignored",
			args: TaskArguments{
				StartPage: intPtr(0),  // Should be ignored (not > 0)
				EndPage:   intPtr(-1), // Should be ignored (not > 0)
			},
			expected: ParserOptions{
				Title: "Processed document",
			},
		},
		{
			name: "default values",
			args: TaskArguments{},
			expected: ParserOptions{
				Title: "Processed document",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.args.toParserOptions()
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestNewParser(t *testing.T) {
	logger := createTestLogger()
	parser := NewParser(logger)

	assert.NotNil(t, parser)
	assert.Equal(t, logger, parser.logger)
	assert.NotNil(t, parser.imageCounter)
	assert.Empty(t, parser.imageCounter)
}

func TestParser_Parse_BasicDocument(t *testing.T) {
	logger := createTestLogger()
	parser := NewParser(logger)

	// Create mock data with a simple document structure
	elements := []interface{}{
		createMockHeading("SECTION 1: Introduction", 1, [4]float64{100, 100, 200, 120}),
		createMockParagraph("This is the introduction paragraph.", [4]float64{100, 130, 500, 150}),
	}

	pages := []interface{}{
		createMockPage(1, elements),
	}

	mockData := createMockApryseData(pages)
	jsonData, err := json.Marshal(mockData)
	require.NoError(t, err)

	options := ParserOptions{
		Title: "Test Document",
	}

	result, err := parser.Parse(jsonData, options)
	require.NoError(t, err)

	assert.Equal(t, "Test Document", result.Title)
	assert.Equal(t, 1, result.PageCount)
	assert.Equal(t, 1, result.Bounds.PageStart)
	assert.Equal(t, 1, result.Bounds.PageEnd)
	assert.Equal(t, "standard", result.Type)
	assert.Len(t, result.Elements, 1)

	// Check the section element
	section := result.Elements[0]
	assert.Equal(t, "SECTION 1: Introduction", section.Title)
	assert.Contains(t, section.Contents, "This is the introduction paragraph.")
	assert.Equal(t, 1, section.Sources[0].Page)
}

func TestParser_Parse_WithPageRange(t *testing.T) {
	logger := createTestLogger()
	parser := NewParser(logger)

	// Create mock data with multiple pages
	pages := []interface{}{
		createMockPage(1, []interface{}{
			createMockParagraph("Page 1 content", [4]float64{100, 100, 200, 120}),
		}),
		createMockPage(2, []interface{}{
			createMockParagraph("Page 2 content", [4]float64{100, 100, 200, 120}),
		}),
		createMockPage(3, []interface{}{
			createMockParagraph("Page 3 content", [4]float64{100, 100, 200, 120}),
		}),
	}

	mockData := createMockApryseData(pages)
	jsonData, err := json.Marshal(mockData)
	require.NoError(t, err)

	options := ParserOptions{
		Title: "Test Document",
		Start: intPtr(2),
		End:   intPtr(2),
	}

	result, err := parser.Parse(jsonData, options)
	require.NoError(t, err)

	assert.Equal(t, 3, result.PageCount) // Total pages
	assert.Equal(t, 2, result.Bounds.PageStart)
	assert.Equal(t, 2, result.Bounds.PageEnd)
}

func TestParser_Parse_InvalidJSON(t *testing.T) {
	logger := createTestLogger()
	parser := NewParser(logger)

	invalidJSON := []byte(`{"invalid": json}`)
	options := ParserOptions{Title: "Test"}

	_, err := parser.Parse(invalidJSON, options)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to unmarshal apryse json")
}

func TestParser_Parse_MissingPages(t *testing.T) {
	logger := createTestLogger()
	parser := NewParser(logger)

	mockData := map[string]interface{}{
		"properties": map[string]interface{}{
			"pageCount": 1.0,
		},
		// Missing pages field
	}

	jsonData, err := json.Marshal(mockData)
	require.NoError(t, err)

	options := ParserOptions{Title: "Test"}

	_, err = parser.Parse(jsonData, options)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected structure: pages is not an array")
}

func TestParser_handleList_NumericItems(t *testing.T) {
	logger := createTestLogger()
	parser := NewParser(logger)

	listItems := []interface{}{
		createMockListItem("1.", "First item content", [4]float64{100, 100, 200, 120}),
		createMockListItem("2.", "Second item content", [4]float64{100, 130, 200, 150}),
	}

	listElement := createMockList(listItems)
	result := &ParsedDocumentSchema{Elements: []*Element{}}
	stack := []*Element{}
	pageNum := 1

	parser.handleList(listElement, result, &stack, pageNum)

	assert.Len(t, result.Elements, 2)
	assert.Equal(t, "1. First item content", result.Elements[0].Title)
	assert.Equal(t, "2. Second item content", result.Elements[1].Title)
}

func TestParser_handleList_BulletItems(t *testing.T) {
	logger := createTestLogger()
	parser := NewParser(logger)

	// Create a parent element to contain bullet items
	parent := &Element{
		Title:    "Parent Section",
		Contents: "",
		Elements: []*Element{},
	}
	result := &ParsedDocumentSchema{Elements: []*Element{parent}}
	stack := []*Element{parent}

	listItems := []interface{}{
		createMockListItem("•", "First bullet point", [4]float64{100, 100, 200, 120}),
		createMockListItem("•", "Second bullet point", [4]float64{100, 130, 200, 150}),
	}

	listElement := createMockList(listItems)
	pageNum := 1

	parser.handleList(listElement, result, &stack, pageNum)

	assert.Contains(t, parent.Contents, "<ul>")
	assert.Contains(t, parent.Contents, fmt.Sprintf("<li>%sFirst bullet point</span></li>", DEFAULTSTYLESPAN))
	assert.Contains(t, parent.Contents, fmt.Sprintf("<li>%sSecond bullet point</span></li>", DEFAULTSTYLESPAN))
	assert.Contains(t, parent.Contents, "</ul>")
}

func TestParser_handleList_NestedLists(t *testing.T) {
	logger := createTestLogger()
	parser := NewParser(logger)

	// Create nested list structure
	nestedItems := []interface{}{
		createMockListItem("1.1.", "Nested item", [4]float64{120, 130, 220, 150}),
	}
	nestedList := createMockList(nestedItems)

	mainItem := createMockListItem("1.", "Main item", [4]float64{100, 100, 200, 120})
	mainItem["items"] = []interface{}{nestedList}

	listItems := []interface{}{mainItem}
	listElement := createMockList(listItems)

	result := &ParsedDocumentSchema{Elements: []*Element{}}
	stack := []*Element{}
	pageNum := 1

	parser.handleList(listElement, result, &stack, pageNum)

	assert.Len(t, result.Elements, 1)
	mainElement := result.Elements[0]
	assert.Equal(t, "1. Main item", mainElement.Title)
	assert.Len(t, mainElement.Elements, 1)
	assert.Equal(t, "1.1. Nested item", mainElement.Elements[0].Title)
}

func TestParser_extractTextFromContents(t *testing.T) {
	parser := NewParser(createTestLogger())

	tests := []struct {
		name     string
		contents interface{}
		expected string
	}{
		{
			name: "single span",
			contents: []interface{}{
				map[string]interface{}{
					"text": "Hello World",
				},
			},
			expected: "Hello World",
		},
		{
			name: "multiple spans with spacing",
			contents: []interface{}{
				map[string]interface{}{
					"text": "Hello",
				},
				map[string]interface{}{
					"text": "World",
				},
			},
			expected: "Hello World",
		},
		{
			name: "spans with punctuation",
			contents: []interface{}{
				map[string]interface{}{
					"text": "Hello",
				},
				map[string]interface{}{
					"text": ",",
				},
				map[string]interface{}{
					"text": "World",
				},
			},
			expected: "Hello, World",
		},
		{
			name:     "invalid contents",
			contents: "not an array",
			expected: "",
		},
		{
			name:     "empty spans",
			contents: []interface{}{},
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.extractTextFromContents(tt.contents)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParser_spanToHTML(t *testing.T) {
	parser := NewParser(createTestLogger())
	parser.defaultFont = "Arial"
	parser.defaultFontSize = 12.0

	tests := []struct {
		name     string
		span     map[string]interface{}
		expected string
	}{
		{
			name: "basic span",
			span: map[string]interface{}{
				"text": "Hello",
				"style": map[string]interface{}{
					"fontFace":  "Arial",
					"pointSize": 12.0,
				},
			},
			expected: "<span>Hello</span>",
		},
		{
			name: "span with different font",
			span: map[string]interface{}{
				"text": "Hello",
				"style": map[string]interface{}{
					"fontFace":  "Times",
					"pointSize": 12.0,
				},
			},
			expected: "<span style=\"font-family:'Times'\">Hello</span>",
		},
		{
			name: "span with bold",
			span: map[string]interface{}{
				"text": "Bold",
				"style": map[string]interface{}{
					"fontFace":  "Arial",
					"pointSize": 12.0,
					"bold":      true,
				},
			},
			expected: "<span style=\"font-weight:bold\">Bold</span>",
		},
		{
			name: "span with italic and underline",
			span: map[string]interface{}{
				"text": "Styled",
				"style": map[string]interface{}{
					"fontFace":  "Arial",
					"pointSize": 12.0,
					"italic":    true,
					"underline": true,
				},
			},
			expected: "<span style=\"font-style:italic; text-decoration:underline\">Styled</span>",
		},
		{
			name: "span with HTML characters to escape",
			span: map[string]interface{}{
				"text": "<script>alert('xss')</script>",
			},
			expected: "<span>&lt;script&gt;alert('xss')&lt;/script&gt;</span>",
		},
		{
			name: "empty text",
			span: map[string]interface{}{
				"text": "",
			},
			expected: "",
		},
		{
			name: "missing text field",
			span: map[string]interface{}{
				"style": map[string]interface{}{
					"bold": true,
				},
			},
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.spanToHTML(tt.span)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParser_extractHTMLFromContents(t *testing.T) {
	parser := NewParser(createTestLogger())
	parser.defaultFont = "Arial"
	parser.defaultFontSize = 12.0

	tests := []struct {
		name     string
		contents interface{}
		expected string
	}{
		{
			name: "single styled span",
			contents: []interface{}{
				map[string]interface{}{
					"text": "Hello",
					"style": map[string]interface{}{
						"bold": true,
					},
				},
			},
			expected: "<span style=\"font-weight:bold\">Hello</span>",
		},
		{
			name: "multiple spans with proper spacing",
			contents: []interface{}{
				map[string]interface{}{
					"text": "Hello",
				},
				map[string]interface{}{
					"text": "world",
					"style": map[string]interface{}{
						"italic": true,
					},
				},
			},
			expected: "<span>Hello</span> <span style=\"font-style:italic\">world</span>",
		},
		{
			name:     "invalid contents",
			contents: "not an array",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.extractHTMLFromContents(tt.contents)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParser_extractHTMLRemainder(t *testing.T) {
	parser := NewParser(createTestLogger())

	contents := []interface{}{
		map[string]interface{}{
			"text": "Hello world",
		},
		map[string]interface{}{
			"text": " and more text",
			"style": map[string]interface{}{
				"bold": true,
			},
		},
	}

	// Skip "Hello " (6 characters)
	result := parser.extractHTMLRemainder(contents, 6)
	expected := "<span>world</span><span style=\"font-weight:bold\"> and more text</span>"
	assert.Equal(t, expected, result)

	// Skip more characters than available
	result = parser.extractHTMLRemainder(contents, 100)
	assert.Equal(t, "", result)
}

func TestParser_getRect(t *testing.T) {
	parser := NewParser(createTestLogger())

	tests := []struct {
		name     string
		element  interface{}
		expected [4]float64
		hasRect  bool
	}{
		{
			name: "valid rect",
			element: map[string]interface{}{
				"rect": []interface{}{100.0, 200.0, 300.0, 400.0},
			},
			expected: [4]float64{100.0, 200.0, 300.0, 400.0},
			hasRect:  true,
		},
		{
			name: "mixed number types",
			element: map[string]interface{}{
				"rect": []interface{}{100, 200.5, "300", 400.0},
			},
			expected: [4]float64{100.0, 200.5, 300.0, 400.0},
			hasRect:  true,
		},
		{
			name: "missing rect",
			element: map[string]interface{}{
				"type": "paragraph",
			},
			expected: [4]float64{0, 0, 0, 0},
			hasRect:  false,
		},
		{
			name: "invalid rect format",
			element: map[string]interface{}{
				"rect": []interface{}{100.0, 200.0}, // Only 2 elements
			},
			expected: [4]float64{0, 0, 0, 0},
			hasRect:  false,
		},
		{
			name:     "not a map",
			element:  "invalid",
			expected: [4]float64{0, 0, 0, 0},
			hasRect:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rect, hasRect := parser.getRect(tt.element)
			assert.Equal(t, tt.expected, rect)
			assert.Equal(t, tt.hasRect, hasRect)
		})
	}
}

func TestParser_isTableOfContentsPage(t *testing.T) {
	parser := NewParser(createTestLogger())

	tests := []struct {
		name     string
		page     map[string]interface{}
		expected bool
	}{
		{
			name: "page with toc element",
			page: map[string]interface{}{
				"elements": []interface{}{
					map[string]interface{}{
						"type": "toc",
					},
				},
			},
			expected: true,
		},
		{
			name: "page with contents heading",
			page: map[string]interface{}{
				"elements": []interface{}{
					map[string]interface{}{
						"type": "heading",
						"contents": []interface{}{
							map[string]interface{}{
								"text": "Table of Contents",
							},
						},
					},
				},
			},
			expected: true,
		},
		{
			name: "normal page",
			page: map[string]interface{}{
				"elements": []interface{}{
					map[string]interface{}{
						"type": "paragraph",
						"contents": []interface{}{
							map[string]interface{}{
								"text": "Normal content",
							},
						},
					},
				},
			},
			expected: false,
		},
		{
			name:     "page without elements",
			page:     map[string]interface{}{},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.isTableOfContentsPage(tt.page)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParser_isNumericLabel(t *testing.T) {
	parser := NewParser(createTestLogger())

	tests := []struct {
		name     string
		label    string
		expected bool
	}{
		{
			name:     "simple number",
			label:    "1",
			expected: true,
		},
		{
			name:     "number with dot",
			label:    "1.",
			expected: true,
		},
		{
			name:     "nested numbering",
			label:    "1.2.3",
			expected: true,
		},
		{
			name:     "nested with trailing dot",
			label:    "1.2.3.",
			expected: true,
		},
		{
			name:     "bullet point",
			label:    "•",
			expected: false,
		},
		{
			name:     "letter",
			label:    "a",
			expected: false,
		},
		{
			name:     "mixed alphanumeric",
			label:    "1a",
			expected: false,
		},
		{
			name:     "empty string",
			label:    "",
			expected: false,
		},
		{
			name:     "only dots",
			label:    "...",
			expected: false,
		},
		{
			name:     "empty part",
			label:    "1..2",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.isNumericLabel(tt.label)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParser_parseBody(t *testing.T) {
	parser := NewParser(createTestLogger())

	tests := []struct {
		name              string
		body              map[string]interface{}
		expectedTitle     string
		expectedRemainder string
	}{
		{
			name: "paragraph with period separator",
			body: map[string]interface{}{
				"contents": []interface{}{
					map[string]interface{}{
						"type": "paragraph",
						"contents": []interface{}{
							map[string]interface{}{
								"text": "Introduction. This is the detailed content.",
							},
						},
					},
				},
			},
			expectedTitle:     "Introduction",
			expectedRemainder: "<p><span>This is the detailed content.</span></p>",
		},
		{
			name: "heading as title",
			body: map[string]interface{}{
				"contents": []interface{}{
					map[string]interface{}{
						"type": "heading",
						"contents": []interface{}{
							map[string]interface{}{
								"text": "Main Heading",
							},
						},
					},
				},
			},
			expectedTitle:     "Main Heading",
			expectedRemainder: "",
		},
		{
			name: "paragraph without period",
			body: map[string]interface{}{
				"contents": []interface{}{
					map[string]interface{}{
						"type": "paragraph",
						"contents": []interface{}{
							map[string]interface{}{
								"text": "No period here",
							},
						},
					},
				},
			},
			expectedTitle:     "No period here",
			expectedRemainder: "",
		},
		{
			name:              "nil body",
			body:              nil,
			expectedTitle:     "",
			expectedRemainder: "",
		},
		{
			name: "empty contents",
			body: map[string]interface{}{
				"contents": []interface{}{},
			},
			expectedTitle:     "",
			expectedRemainder: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			title, remainder := parser.parseBody(tt.body)
			assert.Equal(t, tt.expectedTitle, title)
			assert.Equal(t, tt.expectedRemainder, remainder)
		})
	}
}

func TestParser_computeTextStatistics(t *testing.T) {
	parser := NewParser(createTestLogger())

	// Create mock pages with different font statistics
	pages := []interface{}{
		map[string]interface{}{
			"properties": map[string]interface{}{
				"pageNumber": 1.0,
			},
			"elements": []interface{}{
				map[string]interface{}{
					"type": "paragraph",
					"contents": []interface{}{
						map[string]interface{}{
							"text": "Arial text",
							"style": map[string]interface{}{
								"fontFace":  "Arial",
								"pointSize": 12.0,
							},
						},
						map[string]interface{}{
							"text": " more Arial",
							"style": map[string]interface{}{
								"fontFace":  "Arial",
								"pointSize": 12.0,
							},
						},
					},
				},
				map[string]interface{}{
					"type": "paragraph",
					"contents": []interface{}{
						map[string]interface{}{
							"text": "Times text",
							"style": map[string]interface{}{
								"fontFace":  "Times",
								"pointSize": 14.0,
							},
						},
					},
				},
			},
		},
	}

	parser.computeTextStatistics(pages, 1, 1)

	// Arial should be the default font (2 occurrences vs 1 for Times)
	assert.Equal(t, "Arial", parser.defaultFont)
	// 12.0 should be the default size (2 occurrences vs 1 for 14.0)
	assert.Equal(t, 12.0, parser.defaultFontSize)
}

func TestParser_tableToHTML(t *testing.T) {
	parser := NewParser(createTestLogger())

	table := map[string]interface{}{
		"trs": []interface{}{
			map[string]interface{}{
				"tds": []interface{}{
					map[string]interface{}{
						"type": "th",
						"contents": []interface{}{
							map[string]interface{}{
								"contents": []interface{}{
									map[string]interface{}{
										"text": "Header 1",
									},
								},
							},
						},
						"colSpan": 2.0,
					},
					map[string]interface{}{
						"contents": []interface{}{
							map[string]interface{}{
								"contents": []interface{}{
									map[string]interface{}{
										"text": "Header 2",
									},
								},
							},
						},
					},
				},
			},
			map[string]interface{}{
				"tds": []interface{}{
					map[string]interface{}{
						"contents": []interface{}{
							map[string]interface{}{
								"contents": []interface{}{
									map[string]interface{}{
										"text": "Cell 1",
									},
								},
							},
						},
					},
					map[string]interface{}{
						"contents": []interface{}{
							map[string]interface{}{
								"contents": []interface{}{
									map[string]interface{}{
										"text": "Cell 2",
									},
								},
							},
						},
					},
				},
			},
		},
	}

	result := parser.tableToHTML(table)

	assert.Contains(t, result, "<table>")
	assert.Contains(t, result, "</table>")
	assert.Contains(t, result, "<th colspan=\"2\"><span>Header 1</span></th>")
	assert.Contains(t, result, "<td><span>Header 2</span></td>")
	assert.Contains(t, result, "<td><span>Cell 1</span></td>")
	assert.Contains(t, result, "<td><span>Cell 2</span></td>")
}

func TestHtmlEscape(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "basic HTML characters",
			input:    "<script>alert('xss')</script>",
			expected: "&lt;script&gt;alert('xss')&lt;/script&gt;",
		},
		{
			name:     "quotes and ampersands",
			input:    `"Hello & goodbye"`,
			expected: "&quot;Hello &amp; goodbye&quot;",
		},
		{
			name:     "no special characters",
			input:    "Plain text",
			expected: "Plain text",
		},
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := htmlEscape(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestUtilityFunctions(t *testing.T) {
	t.Run("isWhitespace", func(t *testing.T) {
		assert.True(t, isWhitespace(' '))
		assert.True(t, isWhitespace('\t'))
		assert.True(t, isWhitespace('\n'))
		assert.True(t, isWhitespace('\r'))
		assert.False(t, isWhitespace('a'))
		assert.False(t, isWhitespace('1'))
	})

	t.Run("isPunctuation", func(t *testing.T) {
		assert.True(t, isPunctuation('.'))
		assert.True(t, isPunctuation(','))
		assert.True(t, isPunctuation('?'))
		assert.True(t, isPunctuation('!'))
		assert.True(t, isPunctuation(')'))
		assert.False(t, isPunctuation('a'))
		assert.False(t, isPunctuation(' '))
	})
}

func TestUTF8Utilities(t *testing.T) {
	t.Run("utf8DecodeFirstRuneInString", func(t *testing.T) {
		r, size := utf8DecodeFirstRuneInString("hello")
		assert.Equal(t, 'h', r)
		assert.Equal(t, 1, size)

		r, size = utf8DecodeFirstRuneInString("")
		assert.Equal(t, rune(0), r)
		assert.Equal(t, 0, size)

		// Test with Unicode character
		r, size = utf8DecodeFirstRuneInString("π world")
		assert.Equal(t, 'π', r)
		assert.Equal(t, 2, size) // π is 2 bytes in UTF-8
	})

	t.Run("utf8DecodeLastRuneInString", func(t *testing.T) {
		r, size := utf8DecodeLastRuneInString("hello")
		assert.Equal(t, 'o', r)
		assert.Equal(t, 1, size)

		r, size = utf8DecodeLastRuneInString("")
		assert.Equal(t, rune(0), r)
		assert.Equal(t, 0, size)

		// Test with Unicode character
		r, size = utf8DecodeLastRuneInString("world π")
		assert.Equal(t, 'π', r)
		assert.Equal(t, 2, size)
	})
}

// Helper functions for tests
func stringPtr(s string) *string {
	return &s
}

func intPtr(i int) *int {
	return &i
}

func boolPtr(b bool) *bool {
	return &b
}

// Benchmark tests for performance-critical functions
func BenchmarkParser_extractTextFromContents(b *testing.B) {
	parser := NewParser(createTestLogger())
	contents := []interface{}{
		map[string]interface{}{
			"text": "This is a sample text with multiple words.",
		},
		map[string]interface{}{
			"text": " More text to process for benchmarking purposes.",
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		parser.extractTextFromContents(contents)
	}
}

func BenchmarkParser_spanToHTML(b *testing.B) {
	parser := NewParser(createTestLogger())
	parser.defaultFont = "Arial"
	parser.defaultFontSize = 12.0

	span := map[string]interface{}{
		"text": "Sample text for HTML conversion",
		"style": map[string]interface{}{
			"fontFace":  "Times",
			"pointSize": 14.0,
			"bold":      true,
			"italic":    true,
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		parser.spanToHTML(span)
	}
}

func BenchmarkHtmlEscape(b *testing.B) {
	input := `<script>alert("XSS & more HTML entities")</script>`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		htmlEscape(input)
	}
}
