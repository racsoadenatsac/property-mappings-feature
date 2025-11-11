package mergeutil

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type nestedStruct struct {
	Value   string
	Enabled bool
}

type mergeSample struct {
	A string       `json:"a"`
	B int          `json:"b"`
	C []string     `json:"c"`
	P *string      `json:"p"`
	N nestedStruct `json:"n"`
}

type mergeTestCase struct {
	name     string
	dest     mergeSample
	src      mergeSample
	expected mergeSample
}

func TestMerge(t *testing.T) {
	existingPtr := "existing"
	cases := []mergeTestCase{
		{
			name: "non-zero values override",
			dest: mergeSample{
				A: "original",
				B: 1,
				C: []string{"keep"},
				P: &existingPtr,
				N: nestedStruct{Value: "nested", Enabled: true},
			},
			src: mergeSample{
				A: "",                                            // zero value; should not override
				B: 42,                                            // non-zero; should override
				C: []string{"new"},                               // non-empty slice; should override
				P: stringPtr("new"),                              // non-nil pointer; should override
				N: nestedStruct{Value: "nested", Enabled: false}, // bool should override to false
			},
			expected: mergeSample{
				A: "original",
				B: 42,
				C: []string{"new"},
				P: stringPtr("new"),
				N: nestedStruct{Value: "nested", Enabled: false},
			},
		},
		{
			name: "zero values ignored",
			dest: mergeSample{
				A: "original",
				B: 10,
				C: []string{"keep"},
				P: &existingPtr,
				N: nestedStruct{Value: "nested", Enabled: true},
			},
			src: mergeSample{ // all zero / empty
				A: "",
				B: 0,
				C: nil,
				P: nil,
			},
			expected: mergeSample{
				A: "original",
				B: 10,
				C: []string{"keep"},
				P: &existingPtr,
				N: nestedStruct{Value: "nested", Enabled: true},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			destCopy := tc.dest
			err := Merge(&destCopy, tc.src)
			assert.NoError(t, err)

			// Compare pointer fields explicitly
			switch {
			case tc.expected.P == nil:
				assert.Nil(t, destCopy.P)
			default:
				if assert.NotNil(t, destCopy.P) {
					assert.Equal(t, *tc.expected.P, *destCopy.P)
				}
			}

			// Temporarily blank pointer for struct equality check
			destCopy.P = nil
			expectedCopy := tc.expected
			expectedCopy.P = nil

			assert.Equal(t, expectedCopy, destCopy)
		})
	}
}

type patchSample struct {
	A string       `json:"a"`
	B int          `json:"b"`
	C []string     `json:"c"`
	N nestedStruct `json:"n"`
}

type patchPayload struct {
	A *string       `json:"a,omitempty"`
	B *int          `json:"b,omitempty"`
	C *[]string     `json:"c,omitempty"`
	N *nestedStruct `json:"n,omitempty"`
}

type patchTestCase struct {
	name     string
	patch    *patchPayload
	expected patchSample
}

func TestApplyPatch(t *testing.T) {
	base := patchSample{
		A: "original",
		B: 1,
		C: []string{"keep"},
		N: nestedStruct{Value: "nested", Enabled: true},
	}

	newA := "updated"
	newB := 5
	newC := []string{"new", "values"}
	newNested := nestedStruct{Value: "updated", Enabled: false}

	empty := ""
	zero := 0
	emptySlice := []string{}
	emptyNested := nestedStruct{}

	cases := []patchTestCase{
		{
			name: "full update",
			patch: &patchPayload{
				A: &newA,
				B: &newB,
				C: &newC,
				N: &newNested,
			},
			expected: patchSample{
				A: "updated",
				B: 5,
				C: []string{"new", "values"},
				N: nestedStruct{Value: "updated", Enabled: false},
			},
		},
		{
			name:     "nil fields ignored",
			patch:    &patchPayload{},
			expected: base,
		},
		{
			name: "allow clearing values",
			patch: &patchPayload{
				A: &empty,
				B: &zero,
				C: &emptySlice,
				N: &emptyNested,
			},
			expected: patchSample{
				A: "",
				B: 0,
				C: []string{},
				N: nestedStruct{},
			},
		},
		{
			name:     "nil patch no changes",
			patch:    nil,
			expected: base,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dest := base
			if tc.patch != nil && tc.patch.A == nil && tc.patch.B == nil && tc.patch.C == nil && tc.patch.N == nil {
				// ensure copy so base isn't modified by JSON round-trip side effects
				dest = base
			}

			assert.NoError(t, ApplyPatch(&dest, tc.patch))

			assert.Equal(t, tc.expected.A, dest.A)
			assert.Equal(t, tc.expected.B, dest.B)
			assert.Equal(t, tc.expected.C, dest.C)
			assert.Equal(t, tc.expected.N, dest.N)
		})
	}
}

func stringPtr(s string) *string {
	return &s
}

func TestMerge_Map(t *testing.T) {
	settings := map[string]interface{}{
		"analysis_dashboard": map[string]interface{}{
			"resource_view": "EXPANDED",
		},
		"custom_preferences": map[string]interface{}{
			"supported": true,
		},
	}

	patch := map[string]interface{}{
		"analysis_dashboard": map[string]interface{}{
			"resource_view": "COMPACT",
		},
		"custom_preferences": map[string]interface{}{
			"supported": false,
		},
		"theme": "dark",
	}

	assert.NoError(t, Merge(&settings, patch))

	dash := settings["analysis_dashboard"].(map[string]interface{})
	prefs := settings["custom_preferences"].(map[string]interface{})

	assert.Equal(t, "COMPACT", dash["resource_view"])
	assert.Equal(t, false, prefs["supported"])
	assert.Equal(t, "dark", settings["theme"])
}
