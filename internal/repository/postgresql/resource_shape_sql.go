package postgresql

const (
	createResourceShapeSQL = `
	INSERT INTO iqnect.resource_shape (id, name, tenant_id, parent_resource_shape_id, title, description, writing_rules, created_on, modified_on, created_by, modified_by)
	VALUES (@id, @name, @tenant_id, @parent_resource_shape_id, @title, @description, @writing_rules, now(), now(), @created_by, @modified_by);`

	// Common subquery for properties to avoid duplication
	propertiesSubquery = `
		SELECT json_agg(
			json_build_object(
				'resource_shape_id', rsp.resource_shape_id,
				'name', rsp.name,
				'property_definition', rsp.property_definition,
				'title', rsp.title,
				'description', rsp.description,
				'occurs', rsp.occurs,
				'value_type', rsp.value_type,
				'read_only', rsp.read_only,
				'hidden', rsp.hidden,
				'max_size', rsp.max_size,
				'allowed_values', rsp.allowed_values,
				'default_value', rsp.default_value,
				'target_value_shape_id', rsp.target_value_shape_id,
				'created_on', rsp.created_on,
				'modified_on', rsp.modified_on,
				'created_by', auth.get_user_json(rsp_created_by),
				'modified_by', auth.get_user_json(rsp_modified_by)
			) ORDER BY rsp.name
		) AS properties
		FROM iqnect.resource_shape_property rsp
		JOIN auth."user" rsp_created_by ON rsp.created_by = rsp_created_by.id
		LEFT JOIN auth."user" rsp_modified_by ON rsp.modified_by = rsp_modified_by.id
		WHERE rsp.resource_shape_id = rs.id`

	getMinimalResourceShapeSQL = `
	SELECT rs.id, 
		   rs.writing_rules,
		   COALESCE(properties.properties, '[]') AS properties
	FROM iqnect.resource_shape rs
	LEFT JOIN LATERAL (` + propertiesSubquery + `
	) AS properties ON TRUE
	WHERE rs.id = ANY(@ids::uuid[])`

	baseResourceShapeSQL = `SELECT rs.id,
			   rs.tenant_id,
			   rs.name,
			   rs.created_on,
			   rs.modified_on,
			   rs.parent_resource_shape_id,
			   rs.writing_rules,
			   rs.title,
			   rs.description,
			   auth.get_user_json(u_created_by)  AS created_by,
			   auth.get_user_json(u_modified_by) AS modified_by,
			   COALESCE(parents.parents, '[]')   AS parents,
			   COALESCE(properties.properties, '[]') AS properties
		FROM iqnect.resource_shape rs
				 JOIN auth."user" u_created_by ON rs.created_by = u_created_by.id
				 LEFT JOIN auth."user" u_modified_by ON rs.modified_by = u_modified_by.id
				 LEFT JOIN LATERAL (
			WITH RECURSIVE chain AS (SELECT p.id, p.name, p.parent_resource_shape_id, 0 AS depth
									 FROM iqnect.resource_shape p
									 WHERE p.id = rs.parent_resource_shape_id
									 UNION ALL
									 SELECT gp.id, gp.name, gp.parent_resource_shape_id, depth + 1
									 FROM iqnect.resource_shape gp
											  JOIN chain c ON gp.id = c.parent_resource_shape_id)
			SELECT json_agg(json_build_object('id', chain.id, 'name', chain.name) ORDER BY chain.depth DESC) AS parents
			FROM chain
			) AS parents ON TRUE
				 LEFT JOIN LATERAL (` + propertiesSubquery + `
			) AS properties ON TRUE`
	getTenantResourceShapesSQL = baseResourceShapeSQL + ` WHERE rs.tenant_id = @tenant_id`
	getResourceShapeSQL        = baseResourceShapeSQL + ` WHERE rs.id = @id;`
	getResourceShapeByNameSQL  = baseResourceShapeSQL + ` WHERE rs.tenant_id = @tenant_id AND rs.name = @name`
	updateResourceShapeSQL     = `UPDATE iqnect.resource_shape
		SET name                     = @name,
			parent_resource_shape_id = @parent_resource_shape_id,
			title                    = @title,
			description              = @description,
			writing_rules			 = @writing_rules,
			modified_on              = now(),
			modified_by              = @modified_by
		WHERE id = @id;`
	deleteResourceShapeSQL = `DELETE FROM iqnect.resource_shape WHERE id=@id;`

	createExternalResourceShapeSQL = `
		 INSERT INTO integration.external_resource_shape (id, system_id, system_resource_shape_id, resource_shape_id, created_on, modified_on, created_by, modified_by, external_project_id)
		 VALUES (@id, @system_id, @system_resource_shape_id, @resource_shape_id, now(), now(), @created_by, @modified_by, @external_project_id);`

	baseExternalResourceShapeSQL = `SELECT ers.id, ers.system_id, ers.system_resource_shape_id, ers.resource_shape_id, ers.created_on, ers.modified_on, auth.get_user_json(u_created_by)  as created_by,
    auth.get_user_json(u_modified_by) as modified_by, external_project_id
	FROM integration.external_resource_shape ers
	JOIN auth."user" u_created_by on ers.created_by = u_created_by.id
	LEFT JOIN auth."user" u_modified_by on ers.modified_by = u_modified_by.id`
	getExternalResourceShapeSQL             = baseExternalResourceShapeSQL + ` WHERE ers.id = @id;`
	getExternalResourceShapeByExternalIDSQL = baseExternalResourceShapeSQL + ` WHERE ers.system_id = @system_id AND ers.system_resource_shape_id = @system_resource_shape_id;`

	deleteExternalResourceShapeSQL = `DELETE FROM integration.external_resource_shape WHERE id=@id;`

	updateExternalResourceShapeSQL = `
	UPDATE integration.external_resource_shape
	SET system_id = @system_id,
		system_resource_shape_id = @system_resource_shape_id,
		resource_shape_id = @resource_shape_id,
		modified_on = now(),
		modified_by = @modified_by,
		external_project_id = @external_project_id
	WHERE id = @id;`

	createExternalResourceShapeMappingRuleSQL = `
	INSERT INTO integration.external_resource_shape_mapping_rule (id, resource_shape_id, system_id, priority, pattern, created_on, modified_on, created_by, modified_by)
	VALUES (@id, @resource_shape_id, @system_id, @priority, @pattern, now(), now(), @created_by, @modified_by);`

	getExternalResourceShapeMappingRuleBaseSQL = `
	SELECT ersmr.id, ersmr.resource_shape_id, ersmr.system_id, ersmr.priority, ersmr.pattern, ersmr.created_on, ersmr.modified_on,
		auth.get_user_json(u_created_by)  as created_by,
		auth.get_user_json(u_modified_by) as modified_by
	FROM integration.external_resource_shape_mapping_rule ersmr
	JOIN auth."user" u_created_by on ersmr.created_by = u_created_by.id
	LEFT JOIN auth."user" u_modified_by on ersmr.modified_by = u_modified_by.id
	WHERE 1=1
	`

	getExternalResourceShapeMappingRuleSQL = getExternalResourceShapeMappingRuleBaseSQL + `
	AND ersmr.id = @id;`

	getExternalResourceShapeMappingRulesBySystemIDResourceShapeIDSQL = getExternalResourceShapeMappingRuleBaseSQL + `
	AND ersmr.resource_shape_id = @resource_shape_id
	AND ersmr.system_id = @system_id
	ORDER BY ersmr.priority DESC;`

	getExternalResourceShapeMappingRulesByResourceShapeIDSQL = getExternalResourceShapeMappingRuleBaseSQL + `
	AND ersmr.resource_shape_id = @resource_shape_id
	ORDER BY ersmr.priority DESC;`

	getExternalResourceShapeMappingRulesBySystemIDSQL = getExternalResourceShapeMappingRuleBaseSQL + `
	AND ersmr.system_id = @system_id
	ORDER BY ersmr.priority DESC;`

	updateExternalResourceShapeMappingRuleSQL = `
	UPDATE integration.external_resource_shape_mapping_rule
	SET resource_shape_id = @resource_shape_id,
		system_id = @system_id,
		priority = @priority,
		pattern = @pattern,
		modified_on = now(),
		modified_by = @modified_by
	WHERE id = @id;`

	deleteExternalResourceShapeMappingRuleSQL = `DELETE FROM integration.external_resource_shape_mapping_rule WHERE id=@id;`

	// Resource Shape Property SQL queries
	createResourceShapePropertySQL = `INSERT INTO iqnect.resource_shape_property (resource_shape_id, name, property_definition, title, description, occurs, value_type,
                                            read_only, hidden, max_size, allowed_values, default_value, target_value_shape_id, created_on,
                                            modified_on, created_by, modified_by)
VALUES (@resource_shape_id, @name, @property_definition, @title, @description, @occurs, @value_type, @read_only, @hidden, @max_size,
        @allowed_values, @default_value, @target_value_shape_id, now(), now(), @created_by, @modified_by)`

	deleteResourceShapePropertiesSQL = `DELETE FROM iqnect.resource_shape_property WHERE resource_shape_id=@resource_shape_id;`

	upsertResourceShapePropertySQL = createResourceShapePropertySQL + `  ON CONFLICT (resource_shape_id, name) DO UPDATE
		SET property_definition   = EXCLUDED.property_definition,
			title                 = EXCLUDED.title,
			description           = EXCLUDED.description,
			occurs                = EXCLUDED.occurs,
			value_type            = EXCLUDED.value_type,
			read_only             = EXCLUDED.read_only,
			hidden                = EXCLUDED.hidden,
			max_size              = EXCLUDED.max_size,
			allowed_values        = EXCLUDED.allowed_values,
			default_value         = EXCLUDED.default_value,
			target_value_shape_id = EXCLUDED.target_value_shape_id,
			modified_on           = now(),
			modified_by           = EXCLUDED.modified_by;`

	// delete only the properties that are **no longer** supplied by the caller
	deleteObsoleteResourceShapePropertiesSQL = `
		DELETE FROM iqnect.resource_shape_property
		WHERE resource_shape_id = @resource_shape_id
		  AND name <> ALL(@keep_names::text[]);`

	// PropertyMapping SQL queries
	createPropertyMappingSQL = `
		INSERT INTO integration.property_mapping (id, mapping_rule_id, source_property_name, target_property_name, transformation, position, created_on, modified_on, created_by, modified_by)
		VALUES (@id, @mapping_rule_id, @source_property_name, @target_property_name, @transformation, @position, now(), now(), @created_by, @modified_by)`

	getPropertyMappingSQL = `
		SELECT pm.id, pm.mapping_rule_id, pm.source_property_name, pm.target_property_name, pm.transformation, pm.position, pm.created_on, pm.modified_on,
			auth.get_user_json(u_created_by) as created_by,
			auth.get_user_json(u_modified_by) as modified_by
		FROM integration.property_mapping pm
		JOIN auth."user" u_created_by ON pm.created_by = u_created_by.id
		LEFT JOIN auth."user" u_modified_by ON pm.modified_by = u_modified_by.id
		WHERE pm.id = @id`

	getPropertyMappingsByMappingRuleIDSQL = `
		SELECT pm.id, pm.mapping_rule_id, pm.source_property_name, pm.target_property_name, pm.transformation, pm.position, pm.created_on, pm.modified_on,
			auth.get_user_json(u_created_by) as created_by,
			auth.get_user_json(u_modified_by) as modified_by
		FROM integration.property_mapping pm
		JOIN auth."user" u_created_by ON pm.created_by = u_created_by.id
		LEFT JOIN auth."user" u_modified_by ON pm.modified_by = u_modified_by.id
		WHERE pm.mapping_rule_id = @mapping_rule_id
		ORDER BY pm.position`

	updatePropertyMappingSQL = `
		UPDATE integration.property_mapping
		SET source_property_name = @source_property_name,
			target_property_name = @target_property_name,
			transformation = @transformation,
			position = @position,
			modified_on = now(),
			modified_by = @modified_by
		WHERE id = @id`

	deletePropertyMappingSQL = `
		DELETE FROM integration.property_mapping WHERE id = @id`

	deletePropertyMappingsByMappingRuleIDSQL = `
		DELETE FROM integration.property_mapping WHERE mapping_rule_id = @mapping_rule_id`
)
