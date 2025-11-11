package postgresql

const (
	baseTenantSQL = `
			SELECT t.id,
				   t.name,
				   t.logo,
				   t.sso_email_domains,
				   t.created_on,
				   t.expires_on,
				   t.modified_on,
				   t.state,
				   auth.get_user_json(u_created_by)  as created_by,
				   auth.get_user_json(u_modified_by) as modified_by,
				   auto_create_users
			FROM org.tenant t
					 JOIN auth."user" u_created_by on t.created_by = u_created_by.id
					 LEFT JOIN auth."user" u_modified_by on t.modified_by = u_modified_by.id`
	getTenantsSQL              = baseTenantSQL + " ORDER BY t.created_on DESC LIMIT @limit OFFSET @offset"
	getTenantSQL               = baseTenantSQL + " WHERE t.id = @id"
	getTenantsByEmailDomainSQL = baseTenantSQL + `
		WHERE EXISTS (
			SELECT 1 FROM unnest(t.sso_email_domains) domain WHERE lower(domain) = @domain
		)
		ORDER BY t.name`

	createTenantSQL = `
			INSERT INTO org.tenant (id, "name", logo, sso_email_domains, created_by, modified_by, expires_on, state, auto_create_users)
			VALUES (@id, @name, @logo, @sso_email_domains, @created_by, @created_by, @expires_on, @state::org.tenant_state, @auto_create_users);`

	deleteTenantSQL = "DELETE FROM org.tenant WHERE id = @id"

	updateTenantSQL = `
			UPDATE org.tenant
			SET
			name = @name,
			sso_email_domains = @sso_email_domains,
			modified_by = @modified_by,
			modified_on = now(),
			logo = @logo,
			state = @state::org.tenant_state,
			expires_on = @expires_on,
			auto_create_users = @auto_create_users
			WHERE id = @id`

	baseGetTenantSSOConfigs = `
			SELECT t.tenant_id,
			       t.name,
				   t.config,
				   t.type,
				   t.state,
				   t.created_on,
				   t.modified_on,
				   auth.get_user_json(u_created_by)  as created_by,
				   auth.get_user_json(u_modified_by) as modified_by
			FROM org.tenant_sso_config t
				 JOIN auth."user" u_created_by on t.created_by = u_created_by.id
				 LEFT JOIN auth."user" u_modified_by on t.modified_by = u_modified_by.id`

	getTenantSSOConfigsSQL = baseGetTenantSSOConfigs +
		` WHERE t.tenant_id = @tenant_id
         ORDER BY t.created_on DESC;`

	getTenantActiveSSOConfigSQL = baseGetTenantSSOConfigs +
		` WHERE t.tenant_id = @tenant_id AND t.state = 'ACTIVE' LIMIT 1;`

	getTenantSSOConfigSQL = baseGetTenantSSOConfigs +
		` WHERE t.tenant_id = @tenant_id AND t.name = @name;`

	createTenantSSOConfigSQL = `INSERT INTO org.tenant_sso_config (tenant_id, name, config, type, state, created_by, modified_by)
		VALUES (@tenant_id, @name, @config, @type::org.tenant_sso_config_type, @state::org.sso_config_state, @created_by, @created_by);`

	updateTenantSSOConfigSQL = `UPDATE org.tenant_sso_config SET
		name = @name,
		config = @config,
		type = @type::org.tenant_sso_config_type,
		state = @state::org.sso_config_state,
		modified_by = @modified_by,
		modified_on = now()
		WHERE tenant_id = @tenant_id AND name = @name;`

	deleteTenantSSOConfigSQL = `DELETE FROM org.tenant_sso_config WHERE tenant_id = @tenant_id AND name = @name;`
)
