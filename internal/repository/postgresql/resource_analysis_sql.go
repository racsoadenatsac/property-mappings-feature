package postgresql

const (
	createResourceSnapshotSQL = `
		 INSERT INTO analytics.resource_snapshot (id, tenant_id, system_id, system_last_modified, system_resource_id, resource_hash, external_resource_shape_id, latest)
		 VALUES (@id, @tenant_id, @system_id, @system_last_modified, @system_resource_id, @resource_hash, @external_resource_shape_id, @latest);`

	baseResourceSnapshotSQL = `SELECT id, tenant_id, system_id, system_last_modified, system_resource_id, resource_hash, external_resource_shape_id, created_on, latest FROM analytics.resource_snapshot`
	getResourceSnapshotSQL  = baseResourceSnapshotSQL + ` WHERE system_id = @system_id AND system_resource_id = @system_resource_id AND resource_hash = @resource_hash;`

	deleteResourceSnapshotSQL = `DELETE FROM analytics.resource_snapshot WHERE id=@id;`

	createResourceAnalysisMetricSQL = `
         INSERT INTO analytics.resource_analysis_metric(resource_snapshot_id, type, value, data) 
         VALUES (@resource_snapshot_id, @type, @value, @data);`

	baseResourceAnalysisMetricSQL = `
			SELECT resource_snapshot_id, type, value, data, ram.created_on
			FROM analytics.resource_analysis_metric ram 
			    JOIN analytics.resource_snapshot rs on rs.id = ram.resource_snapshot_id`

	getResourceMetricsForResourceSQL       = baseResourceAnalysisMetricSQL + ` WHERE rs.system_id = @system_id AND rs.system_resource_id = @system_resource_id;`
	getResourceMetricsForResourceAtHashSQL = baseResourceAnalysisMetricSQL + ` WHERE rs.system_id = @system_id AND rs.system_resource_id = @system_resource_id AND rs.resource_hash = @resource_hash;`

	//language=SQL
	getLatestMetricsForResourcesSQL = `
			SELECT rss.system_resource_id,
				   rss.system_id,
				   rss.system_last_modified,
				   json_agg(
						   jsonb_build_object(
								   'timestamp', ram.created_on,
								   'type', ram.type,
								   'value', ram.value,
								   'metadata', ram.data
						   )
						   order by ram.type, ram.created_on DESC
				   ) AS metrics
			FROM analytics.resource_snapshot rss
					 JOIN analytics.resource_analysis_metric ram
						  ON rss.id = ram.resource_snapshot_id
			WHERE rss.latest = true
			  AND rss.tenant_id = @tenant_id AND (rss.system_id, rss.system_resource_id) = ANY(VALUES %s)
			GROUP BY rss.system_resource_id, rss.created_on, rss.system_id, rss.system_last_modified;`

	getAllMetricsForResourcesSQL = `
		SELECT rs.system_resource_id,
			   rs.system_id,
			   rs.system_last_modified,
			   json_agg(
					   jsonb_build_object(
							   'timestamp', ram.created_on,
							   'type', ram.type,
							   'value', ram.value,
							   'metadata', ram.data
					   )
			   order by ram.type, ram.created_on DESC) AS metrics
		FROM analytics.resource_snapshot rs
				 JOIN analytics.resource_analysis_metric ram ON rs.id = ram.resource_snapshot_id
				 JOIN integration.external_resource_shape ers on rs.external_resource_shape_id = ers.id
				 JOIN integration.external_project ep on ers.external_project_id = ep.id
				 JOIN iqnect.project on ep.project_id = project.id
		WHERE (rs.tenant_id = @tenant_id) 
		  AND ((ram.created_on BETWEEN @start_date AND @end_date) OR rs.latest = true)
		  AND (project.id = @project_id)
		  AND (ers.id = @resource_shape_id)
		  AND (rs.system_id, rs.system_resource_id) = ANY (VALUES %s)
		GROUP BY rs.system_resource_id, rs.system_id, rs.system_last_modified;`

	//language=SQL
	getAggregateMetricsForExtResourceShapesSQL = `WITH 
     -- Step 1: Get the list of snapshots for the given resource shapes
    snapshots as (SELECT system_resource_id, created_on, id
                   FROM analytics.resource_snapshot rs
                   WHERE rs.tenant_id = @tenant_id
			  AND rs.external_resource_shape_id = ANY (@resource_shapes)),
     snapshot_dates AS (
	 -- Step 2: Get the list of dates for the given date range
			SELECT DISTINCT rs.created_on::date AS metric_date
			FROM snapshots rs
			WHERE rs.created_on::date BETWEEN @start_date AND @end_date
			-- even if there are no snapshots, include the end date, the start date and 
			-- a date before the start date to calculate the change in metrics
			UNION ALL
			SELECT @end_date::date as metric_date
			UNION ALL
			SELECT @start_date::date as metric_date
			UNION ALL
			SELECT @start_date::date - (@end_date::date - @start_date::date) as metric_date
			),
			 latest_snapshots AS (
	 -- Step 3: For each date, find the latest snapshot per resource as of that date
				 SELECT sd.metric_date,
						rs.system_resource_id,
						ram.type  AS metric_type,
						ram.value AS metric_value,
						ROW_NUMBER() OVER (
							PARTITION BY sd.metric_date, rs.system_resource_id, ram.type
							ORDER BY rs.created_on DESC
							)     AS rn
				 FROM snapshot_dates sd
						  CROSS JOIN LATERAL (
					 SELECT *
					 FROM snapshots rs
					 WHERE rs.created_on::date <= sd.metric_date
					 ) rs
						  JOIN analytics.resource_analysis_metric ram
							   ON rs.id = ram.resource_snapshot_id
				 WHERE rs.system_resource_id IN (
					 -- Include only resources that have snapshots on the current date or before
					 SELECT rs2.system_resource_id
					 FROM snapshots rs2
					 WHERE rs2.created_on::date <= sd.metric_date)),
			 daily_latest_snapshots AS (
	   -- Step 4: Keep only the latest snapshot per resource per date
				 SELECT metric_date,
						system_resource_id,
						metric_type,
						metric_value
				 FROM latest_snapshots
				 WHERE rn = 1)
		-- Step 5: Aggregate the metrics for each date
		SELECT metric_type,
			   metric_date,
			   AVG(metric_value) AS avg_value,
			   SUM(metric_value) AS sum_value,
			   COUNT(*)          AS metric_count
		FROM daily_latest_snapshots
		GROUP BY metric_type,
				 metric_date
		ORDER BY metric_date,
				 metric_type;`

	// getExtResourceShapeAggregateMetricsSQL returns the average metric values on the latest resource snapshot for the given external resource shape
	getExtResourceShapeAggregateMetricsSQL = `
		SELECT ers.id,
			   rs.name        AS resource_shape_name,
			   ers.resource_shape_id,
			   ers.system_id,
			   ers.system_resource_shape_id,
			   ram.type       AS metric_type,
			   AVG(ram.value) AS avg_metric_value,
			   COUNT(DISTINCT rss.system_resource_id) AS resource_count
		FROM analytics.resource_snapshot rss
				 JOIN analytics.resource_analysis_metric ram ON rss.id = ram.resource_snapshot_id
				 JOIN integration.external_resource_shape ers ON rss.external_resource_shape_id = ers.id
				 JOIN iqnect.resource_shape rs ON ers.resource_shape_id = rs.id
		WHERE rss.tenant_id = @tenant_id
		    AND rss.latest = true
		   	AND ers.id = ANY (@resource_shapes)
			AND ram.created_on BETWEEN @start_date AND @end_date
		GROUP BY ers.id,
		         ers.resource_shape_id,
		         ers.system_id,
		         ers.system_resource_shape_id,
				 rs.name,
				 ram.type;`

	isShapeConfiguredForContinuousAnalysisSql = `
		SELECT DISTINCT ers.system_resource_shape_id
		FROM auth.user_analysis_dashboard_resource_shape adrs
			JOIN integration.external_resource_shape ers ON adrs.external_resource_shape_id = ers.id
			JOIN auth."user" u ON adrs.user_id = u.id
		WHERE u.tenant_id = @tenant_id
			AND ers.system_id = @system_id
			AND ers.system_resource_shape_id = @system_resource_shape_id`

	getConfiguredShapesForContinuousAnalysisByProjectSql = `
		SELECT
			ext_proj.project_id AS iqnect_project_id,
			ext_proj.system_project_id AS external_system_project_id,
			json_agg(DISTINCT jsonb_build_object(
					'id', ers.id,
					'system_resource_shape_id', ers.system_resource_shape_id)) AS resource_shapes
		FROM auth.user_analysis_dashboard_resource_shape adrs
			JOIN auth."user" u ON adrs.user_id = u.id
			JOIN integration.external_resource_shape ers ON adrs.external_resource_shape_id = ers.id
			JOIN integration.external_project ext_proj ON ext_proj.project_id = adrs.project_id
				AND ext_proj.system_id = @system_id
		WHERE u.tenant_id = @tenant_id
		GROUP BY ext_proj.project_id, ext_proj.system_project_id;`
)
