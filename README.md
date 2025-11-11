# Property Mappings Feature - Changed Files

This directory contains all files that were modified or added in the `feat/property-mappings-data-model` branch.

## Overview

This feature adds property-level field mappings for external resource shape mapping rules, allowing fine-grained control over how properties from external systems (like Jira, Codebeamer) map to IQNECT resource shape properties.

## Key Changes

### Database Layer
- **Migrations:**
  - `V1.6.2.001__property_mappings.sql` - Core property_mapping table
  - `V1.6.2.002__add_position_to_property_mapping.sql` - Added position field for ordering
  - `database.dbml` - Updated DBML documentation

### Repository Layer
- `internal/repository/postgresql/property_mapping.go` - CRUD operations for property mappings
- `internal/repository/postgresql/external_mapping_rule_test.go` - Comprehensive test suite (7 test functions, 22+ test cases)

### Service Layer
- `internal/service/resource_shape.go` - Service methods updated to handle property mappings
- `internal/service/dto/resource_shape.go` - DTO definitions for property mappings

### Domain Models
- `internal/model/resource_shape.go` - PropertyMapping model with transformation types
- `internal/regexmapper/regex_mapper.go` - Regex-based field mapping engine
- `internal/regexmapper/regex_mapper_test.go` - Test suite for regex mapper

### API Documentation
- `api-docs/main.tsp` - TypeSpec definition for PropertyMapping model
- `api-docs/test/integration/property_mappings.http` - Integration tests for CRUD operations
- `api-docs/test/integration/property_mappings_apply.http` - Integration tests for applying mappings

## Transformation Types Supported

1. **one_to_one** - Direct field mapping
2. **uppercase** - Convert to uppercase
3. **lowercase** - Convert to lowercase
4. **value_map** - Map values using a dictionary
5. **concatenate** - Combine multiple fields

## Total Changes

- **82 files** modified or added
- **~2,800 lines** of code added
- **7 test functions** with comprehensive coverage
- **2 database migrations**

## Branch Information

- **Branch:** `feat/property-mappings-data-model`
- **Base Branch:** `main`
- **MR:** #175 (GitLab)
- **Status:** Ready for review and merge
