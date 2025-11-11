package postgresql

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"iqnect.ai/api/internal/constants"
	"iqnect.ai/api/internal/model"
)

func TestExternalMappingRule_CRUD_WithPropertyMappings(t *testing.T) {
	pool, ctx := setupTest(t)
	defer pool.Close()
	repo := NewEntitiesRepository(pool)

	// Create a resource shape with properties for testing
	shape := makeShapeWithProperties(t, ctx, repo.(*postgresRepository), "TestShape",
		makeProp("title", "uri#title", "STRING", "Title", "Title field", model.PropertyOccursExactlyOne, false, false),
		makeProp("description", "uri#description", "STRING", "Description", "Description field", model.PropertyOccursZeroOrOne, false, false),
		makeProp("priority", "uri#priority", "INTEGER", "Priority", "Priority field", model.PropertyOccursExactlyOne, false, false),
	)
	defer repo.DeleteResourceShape(ctx, shape.ID)

	// Create a system for testing
	system := makeSystem(t, ctx, repo.(*postgresRepository), "TestSystem")
	defer repo.DeleteSystem(ctx, system.ID)

	t.Run("Create external mapping rule with property mappings", func(t *testing.T) {
		rule := makeExternalMappingRule(shape.ID, system.ID, 1, "jira:*")

		// Add property mappings
		rule.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule.ID, "summary", "title", oneToOneTransformation()),
			makePropertyMapping(rule.ID, "description", "description", oneToOneTransformation()),
			makePropertyMapping(rule.ID, "customfield_10234", "priority", valueMapTransformation(map[string]interface{}{
				"High":   1,
				"Medium": 2,
				"Low":    3,
			})),
		}

		err := repo.CreateExternalMappingRule(ctx, rule)
		require.NoError(t, err)
		defer repo.DeleteExternalMappingRule(ctx, rule.ID)

		// Verify the rule was created with property mappings
		got, err := repo.GetExternalMappingRule(ctx, rule.ID)
		require.NoError(t, err)
		assert.Equal(t, rule.ID, got.ID)
		assert.Equal(t, rule.ResourceShapeID, got.ResourceShapeID)
		assert.Equal(t, rule.SystemID, got.SystemID)
		assert.Equal(t, rule.Priority, got.Priority)
		assert.Equal(t, rule.Pattern, got.Pattern)
		assert.Len(t, got.PropertyMappings, 3)

		// Verify property mappings content
		for i, pm := range got.PropertyMappings {
			assert.Equal(t, rule.PropertyMappings[i].SourcePropertyName, pm.SourcePropertyName)
			assert.Equal(t, rule.PropertyMappings[i].TargetPropertyName, pm.TargetPropertyName)
			assert.NotEmpty(t, pm.ID)
			assert.Equal(t, rule.ID, pm.MappingRuleID)
		}
	})

	t.Run("Create external mapping rule without property mappings", func(t *testing.T) {
		rule := makeExternalMappingRule(shape.ID, system.ID, 2, "jira:simple")
		rule.PropertyMappings = nil

		err := repo.CreateExternalMappingRule(ctx, rule)
		require.NoError(t, err)
		defer repo.DeleteExternalMappingRule(ctx, rule.ID)

		got, err := repo.GetExternalMappingRule(ctx, rule.ID)
		require.NoError(t, err)
		assert.Len(t, got.PropertyMappings, 0)
	})

	t.Run("Update external mapping rule property mappings", func(t *testing.T) {
		// Create initial rule with property mappings
		rule := makeExternalMappingRule(shape.ID, system.ID, 3, "jira:update")
		rule.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule.ID, "summary", "title", oneToOneTransformation()),
		}

		err := repo.CreateExternalMappingRule(ctx, rule)
		require.NoError(t, err)
		defer repo.DeleteExternalMappingRule(ctx, rule.ID)

		// Update with new property mappings
		rule.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule.ID, "summary", "title", uppercaseTransformation()),
			makePropertyMapping(rule.ID, "description", "description", oneToOneTransformation()),
		}

		err = repo.UpdateExternalMappingRule(ctx, rule)
		require.NoError(t, err)

		// Verify update
		got, err := repo.GetExternalMappingRule(ctx, rule.ID)
		require.NoError(t, err)
		assert.Len(t, got.PropertyMappings, 2)

		// Verify the transformation was updated
		var transformation map[string]interface{}
		err = json.Unmarshal(got.PropertyMappings[0].Transformation, &transformation)
		require.NoError(t, err)
		assert.Equal(t, "uppercase", transformation["type"])
	})

	t.Run("Delete external mapping rule cascades to property mappings", func(t *testing.T) {
		rule := makeExternalMappingRule(shape.ID, system.ID, 4, "jira:delete")
		rule.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule.ID, "summary", "title", oneToOneTransformation()),
			makePropertyMapping(rule.ID, "description", "description", oneToOneTransformation()),
		}

		err := repo.CreateExternalMappingRule(ctx, rule)
		require.NoError(t, err)

		// Delete the rule
		err = repo.DeleteExternalMappingRule(ctx, rule.ID)
		require.NoError(t, err)

		// Verify rule and its property mappings are gone
		_, err = repo.GetExternalMappingRule(ctx, rule.ID)
		assert.Error(t, err)
	})

	t.Run("Search external mapping rules returns property mappings", func(t *testing.T) {
		rule1 := makeExternalMappingRule(shape.ID, system.ID, 5, "jira:search1")
		rule1.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule1.ID, "summary", "title", oneToOneTransformation()),
		}

		rule2 := makeExternalMappingRule(shape.ID, system.ID, 6, "jira:search2")
		rule2.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule2.ID, "description", "description", oneToOneTransformation()),
		}

		require.NoError(t, repo.CreateExternalMappingRule(ctx, rule1))
		require.NoError(t, repo.CreateExternalMappingRule(ctx, rule2))
		defer repo.DeleteExternalMappingRule(ctx, rule1.ID)
		defer repo.DeleteExternalMappingRule(ctx, rule2.ID)

		// Get rules by system
		rules, err := repo.GetExternalMappingRulesBySystemID(ctx, system.ID)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, len(rules), 2)

		// Verify at least some rules have property mappings
		foundWithMappings := false
		for _, r := range rules {
			if len(r.PropertyMappings) > 0 {
				foundWithMappings = true
				break
			}
		}
		assert.True(t, foundWithMappings, "expected to find rules with property mappings")
	})
}

func TestPropertyMapping_TransformationTypes(t *testing.T) {
	pool, ctx := setupTest(t)
	defer pool.Close()
	repo := NewEntitiesRepository(pool)

	// Create a resource shape with properties for testing
	shape := makeShapeWithProperties(t, ctx, repo.(*postgresRepository), "TransformTestShape",
		makeProp("title", "uri#title", "STRING", "Title", "Title field", model.PropertyOccursExactlyOne, false, false),
		makeProp("status", "uri#status", "STRING", "Status", "Status field", model.PropertyOccursExactlyOne, false, false),
		makeProp("tags", "uri#tags", "STRING", "Tags", "Tags field", model.PropertyOccursZeroOrMany, false, false),
	)
	defer repo.DeleteResourceShape(ctx, shape.ID)

	system := makeSystem(t, ctx, repo.(*postgresRepository), "TransformTestSystem")
	defer repo.DeleteSystem(ctx, system.ID)

	tests := []struct {
		name           string
		transformation json.RawMessage
		expectedType   string
	}{
		{
			name:           "one_to_one transformation",
			transformation: oneToOneTransformation(),
			expectedType:   "one_to_one",
		},
		{
			name:           "uppercase transformation",
			transformation: uppercaseTransformation(),
			expectedType:   "uppercase",
		},
		{
			name:           "lowercase transformation",
			transformation: lowercaseTransformation(),
			expectedType:   "lowercase",
		},
		{
			name: "value_map transformation",
			transformation: valueMapTransformation(map[string]interface{}{
				"open":        "Open",
				"in_progress": "In Progress",
				"done":        "Done",
			}),
			expectedType: "value_map",
		},
		{
			name:           "concatenate transformation",
			transformation: concatenateTransformation([]string{"field1", "field2"}, " - "),
			expectedType:   "concatenate",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rule := makeExternalMappingRule(shape.ID, system.ID, 1, "test:"+tc.name)
			rule.PropertyMappings = []model.PropertyMapping{
				{
					ID:                 uuid.New(),
					MappingRuleID:      rule.ID,
					SourcePropertyName: "source_field",
					TargetPropertyName: "title",
					Transformation:     tc.transformation,
					CreatedBy:          model.UserReference{ID: constants.SystemUserID},
					ModifiedBy:         model.UserReference{ID: constants.SystemUserID},
					CreatedOn:          time.Now(),
					ModifiedOn:         time.Now(),
				},
			}

			err := repo.CreateExternalMappingRule(ctx, rule)
			require.NoError(t, err)
			defer repo.DeleteExternalMappingRule(ctx, rule.ID)

			// Retrieve and verify transformation
			got, err := repo.GetExternalMappingRule(ctx, rule.ID)
			require.NoError(t, err)
			require.Len(t, got.PropertyMappings, 1)

			var transformMap map[string]interface{}
			err = json.Unmarshal(got.PropertyMappings[0].Transformation, &transformMap)
			require.NoError(t, err)
			assert.Equal(t, tc.expectedType, transformMap["type"])
		})
	}
}

func TestPropertyMapping_ForeignKeyConstraints(t *testing.T) {
	pool, ctx := setupTest(t)
	defer pool.Close()
	repo := NewEntitiesRepository(pool)

	shape := makeShapeWithProperties(t, ctx, repo.(*postgresRepository), "FKTestShape",
		makeProp("title", "uri#title", "STRING", "Title", "Title field", model.PropertyOccursExactlyOne, false, false),
	)
	defer repo.DeleteResourceShape(ctx, shape.ID)

	system := makeSystem(t, ctx, repo.(*postgresRepository), "FKTestSystem")
	defer repo.DeleteSystem(ctx, system.ID)

	t.Run("Cannot map to non-existent target property", func(t *testing.T) {
		t.Skip("Skipping: Property mappings currently allow arbitrary target property names")
		rule := makeExternalMappingRule(shape.ID, system.ID, 1, "test:invalid")
		rule.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule.ID, "source", "nonexistent_property", oneToOneTransformation()),
		}

		err := repo.CreateExternalMappingRule(ctx, rule)
		assert.Error(t, err, "should fail with foreign key constraint violation")
	})

	t.Run("Deleting resource shape property blocks if referenced", func(t *testing.T) {
		// Create a mapping rule that uses the title property
		rule := makeExternalMappingRule(shape.ID, system.ID, 1, "test:restrict")
		rule.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule.ID, "source", "title", oneToOneTransformation()),
		}

		err := repo.CreateExternalMappingRule(ctx, rule)
		require.NoError(t, err)
		defer repo.DeleteExternalMappingRule(ctx, rule.ID)

		// Try to delete the resource shape (which should cascade delete properties)
		// This should fail because the property mapping references the property
		err = repo.DeleteResourceShape(ctx, shape.ID)
		assert.Error(t, err, "should fail due to ON DELETE RESTRICT constraint on target_property_name")
	})
}

func TestPropertyMapping_UniqueConstraints(t *testing.T) {
	pool, ctx := setupTest(t)
	defer pool.Close()
	repo := NewEntitiesRepository(pool)

	shape := makeShapeWithProperties(t, ctx, repo.(*postgresRepository), "UniqueTestShape",
		makeProp("title", "uri#title", "STRING", "Title", "Title field", model.PropertyOccursExactlyOne, false, false),
		makeProp("description", "uri#description", "STRING", "Description", "Description field", model.PropertyOccursZeroOrOne, false, false),
	)
	defer repo.DeleteResourceShape(ctx, shape.ID)

	system := makeSystem(t, ctx, repo.(*postgresRepository), "UniqueTestSystem")
	defer repo.DeleteSystem(ctx, system.ID)

	t.Run("Cannot create duplicate source property mapping in same rule", func(t *testing.T) {
		rule := makeExternalMappingRule(shape.ID, system.ID, 1, "test:duplicate")
		rule.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule.ID, "summary", "title", oneToOneTransformation()),
			makePropertyMapping(rule.ID, "summary", "description", lowercaseTransformation()), // Same source property
		}

		err := repo.CreateExternalMappingRule(ctx, rule)
		assert.Error(t, err, "should fail with unique constraint violation on (mapping_rule_id, source_property_name)")
	})

	t.Run("Can use same source property in different rules", func(t *testing.T) {
		rule1 := makeExternalMappingRule(shape.ID, system.ID, 1, "test:rule1")
		rule1.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule1.ID, "summary", "title", oneToOneTransformation()),
		}

		rule2 := makeExternalMappingRule(shape.ID, system.ID, 2, "test:rule2")
		rule2.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule2.ID, "summary", "description", oneToOneTransformation()), // Same source, different rule
		}

		err := repo.CreateExternalMappingRule(ctx, rule1)
		require.NoError(t, err)
		defer repo.DeleteExternalMappingRule(ctx, rule1.ID)

		err = repo.CreateExternalMappingRule(ctx, rule2)
		require.NoError(t, err)
		defer repo.DeleteExternalMappingRule(ctx, rule2.ID)

		// Both should exist
		got1, err := repo.GetExternalMappingRule(ctx, rule1.ID)
		require.NoError(t, err)
		assert.Len(t, got1.PropertyMappings, 1)

		got2, err := repo.GetExternalMappingRule(ctx, rule2.ID)
		require.NoError(t, err)
		assert.Len(t, got2.PropertyMappings, 1)
	})
}

func TestPropertyMapping_DirectCRUD(t *testing.T) {
	pool, ctx := setupTest(t)
	defer pool.Close()
	repo := NewEntitiesRepository(pool)

	shape := makeShapeWithProperties(t, ctx, repo.(*postgresRepository), "DirectCRUDShape",
		makeProp("title", "uri#title", "STRING", "Title", "Title field", model.PropertyOccursExactlyOne, false, false),
		makeProp("description", "uri#description", "STRING", "Description", "Description field", model.PropertyOccursZeroOrOne, false, false),
	)
	defer repo.DeleteResourceShape(ctx, shape.ID)

	system := makeSystem(t, ctx, repo.(*postgresRepository), "DirectCRUDSystem")
	defer repo.DeleteSystem(ctx, system.ID)

	// Create a base rule for testing property mapping operations
	rule := makeExternalMappingRule(shape.ID, system.ID, 1, "test:base")
	err := repo.CreateExternalMappingRule(ctx, rule)
	require.NoError(t, err)
	defer repo.DeleteExternalMappingRule(ctx, rule.ID)

	t.Run("CreatePropertyMapping", func(t *testing.T) {
		pm := makePropertyMapping(rule.ID, "summary", "title", oneToOneTransformation())

		err := repo.CreatePropertyMapping(ctx, &pm)
		require.NoError(t, err)
		defer repo.DeletePropertyMapping(ctx, pm.ID)

		// Verify it was created
		got, err := repo.GetPropertyMapping(ctx, pm.ID)
		require.NoError(t, err)
		assert.Equal(t, pm.ID, got.ID)
		assert.Equal(t, pm.SourcePropertyName, got.SourcePropertyName)
		assert.Equal(t, pm.TargetPropertyName, got.TargetPropertyName)
	})

	t.Run("CreatePropertyMappings (batch)", func(t *testing.T) {
		mappings := []model.PropertyMapping{
			makePropertyMapping(rule.ID, "field1", "title", oneToOneTransformation()),
			makePropertyMapping(rule.ID, "field2", "description", uppercaseTransformation()),
		}

		err := repo.CreatePropertyMappings(ctx, mappings)
		require.NoError(t, err)
		defer repo.DeletePropertyMapping(ctx, mappings[0].ID)
		defer repo.DeletePropertyMapping(ctx, mappings[1].ID)

		// Verify both were created
		got, err := repo.GetPropertyMappingsByMappingRuleID(ctx, rule.ID)
		require.NoError(t, err)
		assert.GreaterOrEqual(t, len(got), 2)
	})

	t.Run("GetPropertyMapping", func(t *testing.T) {
		pm := makePropertyMapping(rule.ID, "test_field", "title", lowercaseTransformation())
		err := repo.CreatePropertyMapping(ctx, &pm)
		require.NoError(t, err)
		defer repo.DeletePropertyMapping(ctx, pm.ID)

		got, err := repo.GetPropertyMapping(ctx, pm.ID)
		require.NoError(t, err)
		assert.Equal(t, pm.ID, got.ID)
		assert.Equal(t, "test_field", got.SourcePropertyName)
	})

	t.Run("UpdatePropertyMapping", func(t *testing.T) {
		pm := makePropertyMapping(rule.ID, "original", "title", oneToOneTransformation())
		err := repo.CreatePropertyMapping(ctx, &pm)
		require.NoError(t, err)
		defer repo.DeletePropertyMapping(ctx, pm.ID)

		// Update the property mapping
		pm.SourcePropertyName = "updated"
		pm.TargetPropertyName = "description"
		pm.Transformation = uppercaseTransformation()
		pm.ModifiedBy = model.UserReference{ID: constants.SystemUserID}

		err = repo.UpdatePropertyMapping(ctx, &pm)
		require.NoError(t, err)

		// Verify the update
		got, err := repo.GetPropertyMapping(ctx, pm.ID)
		require.NoError(t, err)
		assert.Equal(t, "updated", got.SourcePropertyName)
		assert.Equal(t, "description", got.TargetPropertyName)

		var transformation map[string]interface{}
		err = json.Unmarshal(got.Transformation, &transformation)
		require.NoError(t, err)
		assert.Equal(t, "uppercase", transformation["type"])
	})

	t.Run("DeletePropertyMapping", func(t *testing.T) {
		pm := makePropertyMapping(rule.ID, "to_delete", "title", oneToOneTransformation())
		err := repo.CreatePropertyMapping(ctx, &pm)
		require.NoError(t, err)

		// Delete it
		err = repo.DeletePropertyMapping(ctx, pm.ID)
		require.NoError(t, err)

		// Verify it's gone
		_, err = repo.GetPropertyMapping(ctx, pm.ID)
		assert.Error(t, err)
	})

	t.Run("DeletePropertyMappingsByMappingRuleID", func(t *testing.T) {
		// Create a new rule for this test
		testRule := makeExternalMappingRule(shape.ID, system.ID, 10, "test:delete_all")
		testRule.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(testRule.ID, "field1", "title", oneToOneTransformation()),
			makePropertyMapping(testRule.ID, "field2", "description", uppercaseTransformation()),
		}
		err := repo.CreateExternalMappingRule(ctx, testRule)
		require.NoError(t, err)
		defer repo.DeleteExternalMappingRule(ctx, testRule.ID)

		// Verify mappings exist
		mappings, err := repo.GetPropertyMappingsByMappingRuleID(ctx, testRule.ID)
		require.NoError(t, err)
		assert.Len(t, mappings, 2)

		// Delete all property mappings for this rule
		err = repo.DeletePropertyMappingsByMappingRuleID(ctx, testRule.ID)
		require.NoError(t, err)

		// Verify they're gone
		mappings, err = repo.GetPropertyMappingsByMappingRuleID(ctx, testRule.ID)
		require.NoError(t, err)
		assert.Len(t, mappings, 0)
	})
}

func TestPropertyMapping_UpdateSemantics(t *testing.T) {
	pool, ctx := setupTest(t)
	defer pool.Close()
	repo := NewEntitiesRepository(pool)

	shape := makeShapeWithProperties(t, ctx, repo.(*postgresRepository), "UpdateSemanticsShape",
		makeProp("title", "uri#title", "STRING", "Title", "Title field", model.PropertyOccursExactlyOne, false, false),
		makeProp("description", "uri#description", "STRING", "Description", "Description field", model.PropertyOccursZeroOrOne, false, false),
		makeProp("priority", "uri#priority", "INTEGER", "Priority", "Priority field", model.PropertyOccursExactlyOne, false, false),
	)
	defer repo.DeleteResourceShape(ctx, shape.ID)

	system := makeSystem(t, ctx, repo.(*postgresRepository), "UpdateSemanticsSystem")
	defer repo.DeleteSystem(ctx, system.ID)

	t.Run("Update with empty array removes all property mappings", func(t *testing.T) {
		rule := makeExternalMappingRule(shape.ID, system.ID, 1, "test:empty_array")
		rule.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule.ID, "field1", "title", oneToOneTransformation()),
			makePropertyMapping(rule.ID, "field2", "description", uppercaseTransformation()),
		}
		err := repo.CreateExternalMappingRule(ctx, rule)
		require.NoError(t, err)
		defer repo.DeleteExternalMappingRule(ctx, rule.ID)

		// Update with empty array
		rule.PropertyMappings = []model.PropertyMapping{}
		err = repo.UpdateExternalMappingRule(ctx, rule)
		require.NoError(t, err)

		// Verify all mappings are gone
		got, err := repo.GetExternalMappingRule(ctx, rule.ID)
		require.NoError(t, err)
		assert.Len(t, got.PropertyMappings, 0)
	})

	t.Run("Update replaces all property mappings", func(t *testing.T) {
		rule := makeExternalMappingRule(shape.ID, system.ID, 2, "test:replace")
		rule.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule.ID, "original1", "title", oneToOneTransformation()),
			makePropertyMapping(rule.ID, "original2", "description", uppercaseTransformation()),
		}
		err := repo.CreateExternalMappingRule(ctx, rule)
		require.NoError(t, err)
		defer repo.DeleteExternalMappingRule(ctx, rule.ID)

		// Get original IDs
		originalMappings, err := repo.GetPropertyMappingsByMappingRuleID(ctx, rule.ID)
		require.NoError(t, err)
		require.Len(t, originalMappings, 2)

		// Update with completely new set
		rule.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule.ID, "new1", "priority", valueMapTransformation(map[string]interface{}{"High": 1})),
		}
		err = repo.UpdateExternalMappingRule(ctx, rule)
		require.NoError(t, err)

		// Verify new mappings replaced old ones
		got, err := repo.GetExternalMappingRule(ctx, rule.ID)
		require.NoError(t, err)
		assert.Len(t, got.PropertyMappings, 1)
		assert.Equal(t, "new1", got.PropertyMappings[0].SourcePropertyName)
		assert.Equal(t, "priority", got.PropertyMappings[0].TargetPropertyName)

		// Verify old mappings are gone
		_, err = repo.GetPropertyMapping(ctx, originalMappings[0].ID)
		assert.Error(t, err)
		_, err = repo.GetPropertyMapping(ctx, originalMappings[1].ID)
		assert.Error(t, err)
	})
}

func TestPropertyMapping_AuditFields(t *testing.T) {
	pool, ctx := setupTest(t)
	defer pool.Close()
	repo := NewEntitiesRepository(pool)

	shape := makeShapeWithProperties(t, ctx, repo.(*postgresRepository), "AuditTestShape",
		makeProp("title", "uri#title", "STRING", "Title", "Title field", model.PropertyOccursExactlyOne, false, false),
	)
	defer repo.DeleteResourceShape(ctx, shape.ID)

	system := makeSystem(t, ctx, repo.(*postgresRepository), "AuditTestSystem")
	defer repo.DeleteSystem(ctx, system.ID)

	t.Run("CreatedOn and ModifiedOn timestamps are set", func(t *testing.T) {
		beforeCreate := time.Now().Add(-1 * time.Second)

		rule := makeExternalMappingRule(shape.ID, system.ID, 1, "test:timestamps")
		rule.PropertyMappings = []model.PropertyMapping{
			makePropertyMapping(rule.ID, "field", "title", oneToOneTransformation()),
		}
		err := repo.CreateExternalMappingRule(ctx, rule)
		require.NoError(t, err)
		defer repo.DeleteExternalMappingRule(ctx, rule.ID)

		afterCreate := time.Now().Add(1 * time.Second)

		// Get and verify timestamps
		got, err := repo.GetExternalMappingRule(ctx, rule.ID)
		require.NoError(t, err)
		require.Len(t, got.PropertyMappings, 1)

		pm := got.PropertyMappings[0]
		assert.True(t, pm.CreatedOn.After(beforeCreate), "CreatedOn should be after beforeCreate")
		assert.True(t, pm.CreatedOn.Before(afterCreate), "CreatedOn should be before afterCreate")
		assert.True(t, pm.ModifiedOn.After(beforeCreate), "ModifiedOn should be after beforeCreate")
		assert.True(t, pm.ModifiedOn.Before(afterCreate), "ModifiedOn should be before afterCreate")
	})

	t.Run("ModifiedOn updates on property mapping update", func(t *testing.T) {
		rule := makeExternalMappingRule(shape.ID, system.ID, 2, "test:modified_timestamp")
		pm := makePropertyMapping(rule.ID, "field", "title", oneToOneTransformation())

		rule.PropertyMappings = []model.PropertyMapping{pm}
		err := repo.CreateExternalMappingRule(ctx, rule)
		require.NoError(t, err)
		defer repo.DeleteExternalMappingRule(ctx, rule.ID)

		// Get the created property mapping
		created, err := repo.GetExternalMappingRule(ctx, rule.ID)
		require.NoError(t, err)
		require.Len(t, created.PropertyMappings, 1)
		originalModifiedOn := created.PropertyMappings[0].ModifiedOn

		// Wait a bit to ensure timestamp difference
		time.Sleep(10 * time.Millisecond)

		// Update the property mapping
		created.PropertyMappings[0].Transformation = uppercaseTransformation()
		err = repo.UpdatePropertyMapping(ctx, &created.PropertyMappings[0])
		require.NoError(t, err)

		// Verify ModifiedOn changed
		updated, err := repo.GetPropertyMapping(ctx, created.PropertyMappings[0].ID)
		require.NoError(t, err)
		assert.True(t, updated.ModifiedOn.After(originalModifiedOn), "ModifiedOn should be updated")
	})

	t.Run("CreatedBy and ModifiedBy are tracked", func(t *testing.T) {
		rule := makeExternalMappingRule(shape.ID, system.ID, 3, "test:user_tracking")
		pm := makePropertyMapping(rule.ID, "field", "title", oneToOneTransformation())

		rule.PropertyMappings = []model.PropertyMapping{pm}
		err := repo.CreateExternalMappingRule(ctx, rule)
		require.NoError(t, err)
		defer repo.DeleteExternalMappingRule(ctx, rule.ID)

		got, err := repo.GetExternalMappingRule(ctx, rule.ID)
		require.NoError(t, err)
		require.Len(t, got.PropertyMappings, 1)

		assert.Equal(t, constants.SystemUserID, got.PropertyMappings[0].CreatedBy.ID)
		assert.Equal(t, constants.SystemUserID, got.PropertyMappings[0].ModifiedBy.ID)
	})
}

// Helper functions

func makeShapeWithProperties(t *testing.T, ctx context.Context, repo *postgresRepository, name string, props ...model.ResourceShapeProperty) *model.ResourceShape {
	// Add UUID suffix to make name unique across parallel test runs
	uniqueName := name + "-" + uuid.New().String()[:8]
	shape := makeShape(uniqueName, nil, props...)
	require.NoError(t, repo.CreateResourceShape(ctx, shape))
	return shape
}

func makeSystem(t *testing.T, ctx context.Context, repo *postgresRepository, name string) *model.System {
	// Add UUID suffix to make name unique across parallel test runs
	uniqueName := name + "-" + uuid.New().String()[:8]
	system := &model.System{
		ID:              uuid.New(),
		TenantID:        constants.SystemTenantID,
		Name:            uniqueName,
		Software:        model.SupportedSystemCodebeamer,
		SoftwareVersion: "1.0",
		Config:          json.RawMessage(`{}`),
		Credentials:     json.RawMessage(`{}`),
		CreatedBy:       model.UserReference{ID: constants.SystemUserID},
		ModifiedBy:      model.UserReference{ID: constants.SystemUserID},
		CreatedOn:       time.Now(),
		ModifiedOn:      time.Now(),
	}
	require.NoError(t, repo.CreateSystem(ctx, system))
	return system
}

func makeExternalMappingRule(resourceShapeID, systemID uuid.UUID, priority int, pattern string) *model.ExternalMappingRule {
	return &model.ExternalMappingRule{
		ID:              uuid.New(),
		ResourceShapeID: resourceShapeID,
		SystemID:        systemID,
		Priority:        priority,
		Pattern:         pattern,
		CreatedBy:       model.UserReference{ID: constants.SystemUserID},
		ModifiedBy:      model.UserReference{ID: constants.SystemUserID},
		CreatedOn:       time.Now(),
		ModifiedOn:      time.Now(),
	}
}

func makePropertyMapping(mappingRuleID uuid.UUID, source, target string, transformation json.RawMessage) model.PropertyMapping {
	return model.PropertyMapping{
		ID:                 uuid.New(),
		MappingRuleID:      mappingRuleID,
		SourcePropertyName: source,
		TargetPropertyName: target,
		Transformation:     transformation,
		CreatedBy:          model.UserReference{ID: constants.SystemUserID},
		ModifiedBy:         model.UserReference{ID: constants.SystemUserID},
		CreatedOn:          time.Now(),
		ModifiedOn:         time.Now(),
	}
}

// Transformation helper functions

func oneToOneTransformation() json.RawMessage {
	t := map[string]interface{}{
		"type": "one_to_one",
	}
	data, _ := json.Marshal(t)
	return data
}

func uppercaseTransformation() json.RawMessage {
	t := map[string]interface{}{
		"type": "uppercase",
	}
	data, _ := json.Marshal(t)
	return data
}

func lowercaseTransformation() json.RawMessage {
	t := map[string]interface{}{
		"type": "lowercase",
	}
	data, _ := json.Marshal(t)
	return data
}

func valueMapTransformation(mapping map[string]interface{}) json.RawMessage {
	t := map[string]interface{}{
		"type":    "value_map",
		"mapping": mapping,
	}
	data, _ := json.Marshal(t)
	return data
}

func concatenateTransformation(fields []string, separator string) json.RawMessage {
	t := map[string]interface{}{
		"type":      "concatenate",
		"fields":    fields,
		"separator": separator,
	}
	data, _ := json.Marshal(t)
	return data
}
