-- Add position column to property_mapping table to preserve user-specified ordering
ALTER TABLE integration.property_mapping
    ADD COLUMN "position" integer NOT NULL DEFAULT 0;

-- Add comment to document the new column
COMMENT ON COLUMN integration.property_mapping.position IS 'Defines the display order of property mappings within a rule. Lower values appear first.';

-- Create index for efficient ordering queries
CREATE INDEX idx_property_mapping_position
    ON integration.property_mapping (mapping_rule_id, position);
