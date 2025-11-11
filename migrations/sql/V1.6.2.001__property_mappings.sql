-- Create the property_mapping table in "integration" schema
-- This table stores field-level mappings between external system properties and IQNECT resource shape properties
CREATE TABLE integration.property_mapping (
    "id" uuid NOT NULL PRIMARY KEY,
    "mapping_rule_id" uuid NOT NULL,
    "source_property_name" text NOT NULL,
    "target_property_name" text NOT NULL,
    "transformation" jsonb NOT NULL DEFAULT '{"type": "one_to_one"}'::jsonb,
    "created_on" timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "modified_on" timestamp with time zone NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "created_by" uuid NOT NULL,
    "modified_by" uuid NOT NULL
);

-- Add comments to document the table and columns
COMMENT ON TABLE integration.property_mapping IS 'Stores field-level mappings between external system properties and IQNECT resource shape properties. Each mapping defines how a source property from an external system should be transformed and mapped to a target property in the IQNECT resource shape.';
COMMENT ON COLUMN integration.property_mapping.id IS 'Unique identifier for each property mapping';
COMMENT ON COLUMN integration.property_mapping.mapping_rule_id IS 'Reference to the parent mapping rule';
COMMENT ON COLUMN integration.property_mapping.source_property_name IS 'Name of the property in the external system (e.g., "custom_field_123", "title")';
COMMENT ON COLUMN integration.property_mapping.target_property_name IS 'Name of the property in the IQNECT resource shape (maps to resource_shape_property.name)';
COMMENT ON COLUMN integration.property_mapping.transformation IS 'JSON object defining the transformation rules. Supported types: "one_to_one", "uppercase", "lowercase", "value_map", "concatenate"';
COMMENT ON COLUMN integration.property_mapping.created_on IS 'Timestamp when the property mapping was created';
COMMENT ON COLUMN integration.property_mapping.modified_on IS 'Timestamp when the property mapping was last modified';
COMMENT ON COLUMN integration.property_mapping.created_by IS 'Identifier of the user who created the property mapping';
COMMENT ON COLUMN integration.property_mapping.modified_by IS 'Identifier of the user who last modified the property mapping';

-- Add foreign key constraints
ALTER TABLE integration.property_mapping
    ADD CONSTRAINT property_mapping_mapping_rule_id_fkey
    FOREIGN KEY (mapping_rule_id)
    REFERENCES integration.external_resource_shape_mapping_rule (id)
    ON DELETE CASCADE;

ALTER TABLE integration.property_mapping
    ADD CONSTRAINT property_mapping_created_by_fkey
    FOREIGN KEY (created_by)
    REFERENCES auth.user (id);

ALTER TABLE integration.property_mapping
    ADD CONSTRAINT property_mapping_modified_by_fkey
    FOREIGN KEY (modified_by)
    REFERENCES auth.user (id);

-- Create unique index to ensure each source property can only be mapped once per rule
CREATE UNIQUE INDEX property_mapping_rule_source_unique
    ON integration.property_mapping (mapping_rule_id, source_property_name);

-- Create index for fast lookup by mapping rule
CREATE INDEX idx_property_mapping_rule_id
    ON integration.property_mapping (mapping_rule_id);
