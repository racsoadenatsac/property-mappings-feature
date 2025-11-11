package postgresql

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"iqnect.ai/api/internal/model"
)

func (r *postgresRepository) CreateSnapshot(ctx context.Context, snapshot *model.ResourceSnapshot) error {
	return execute(ctx, r.conn(ctx), createResourceSnapshotSQL, pgx.NamedArgs{
		"id":                         snapshot.ID,
		"tenant_id":                  snapshot.TenantID,
		"system_id":                  snapshot.SystemID,
		"system_last_modified":       snapshot.SystemLastModified,
		"system_resource_id":         snapshot.SystemResourceID,
		"resource_hash":              snapshot.ResourceHash,
		"external_resource_shape_id": snapshot.ExternalResourceShapeID,
		"latest":                     snapshot.Latest,
	})
}

func (r *postgresRepository) DeleteSnapshot(ctx context.Context, id uuid.UUID) error {
	return execute(ctx, r.conn(ctx), deleteResourceSnapshotSQL, pgx.NamedArgs{"id": id})
}

func (r *postgresRepository) GetSnapshot(ctx context.Context, systemID uuid.UUID, externalID, resourceHash string) (*model.ResourceSnapshot, error) {
	return getOne[model.ResourceSnapshot](ctx, r.conn(ctx), getResourceSnapshotSQL, pgx.NamedArgs{
		"system_id":          systemID,
		"system_resource_id": externalID,
		"resource_hash":      resourceHash,
	})
}

func (r *postgresRepository) CreateAnalysis(ctx context.Context, analysis *model.ResourceAnalysisMetric) error {
	return execute(ctx, r.conn(ctx), createResourceAnalysisMetricSQL, pgx.NamedArgs{
		"resource_snapshot_id": analysis.ResourceSnapshotID,
		"type":                 analysis.Type,
		"value":                analysis.Value,
		"data":                 analysis.Data,
	})
}

func (r *postgresRepository) GetAnalysisForResource(ctx context.Context, systemID uuid.UUID, externalID string) ([]model.ResourceAnalysisMetric, error) {
	return getMany[model.ResourceAnalysisMetric](ctx, r.conn(ctx), getResourceMetricsForResourceSQL, pgx.NamedArgs{
		"system_id":          systemID,
		"system_resource_id": externalID,
	})
}

func (r *postgresRepository) GetAnalysisForResources(ctx context.Context, tenantID uuid.UUID, resources []model.SystemResource) ([]model.ResourceMetricResult, error) {
	// Create the placeholders for the (system_id, system_resource_id) pairs
	placeholders := make([]string, len(resources))
	args := make(pgx.NamedArgs)
	args["tenant_id"] = tenantID

	// Build the tuple placeholders and fill the args map
	for i, pair := range resources {
		// Define the placeholder for the tuple
		placeholders[i] = fmt.Sprintf("(@system_id_%d::uuid, @system_resource_id_%d::text)", i+1, i+1)

		// Add named arguments for each system_id and system_resource_id pair
		args[fmt.Sprintf("system_id_%d", i+1)] = pair.SystemID
		args[fmt.Sprintf("system_resource_id_%d", i+1)] = pair.SystemResourceID
	}

	// Join the placeholders into the query
	query := fmt.Sprintf(getLatestMetricsForResourcesSQL, strings.Join(placeholders, ", "))

	return getMany[model.ResourceMetricResult](ctx, r.conn(ctx), query, args)
}

func (r *postgresRepository) GetAnalysisForResourcesInProjectWithShape(ctx context.Context, tenantID uuid.UUID,
	intervalStart time.Time, intervalEnd time.Time,
	projectID uuid.UUID, extResourceShapeID uuid.UUID, resources []model.SystemResource) ([]model.ResourceMetricResult, error) {
	// If there are no resources, return an empty slice
	if len(resources) == 0 {
		return []model.ResourceMetricResult{}, nil
	}
	// Create the placeholders for the (system_id, system_resource_id) pairs
	placeholders := make([]string, len(resources))
	args := make(pgx.NamedArgs)

	args["tenant_id"] = tenantID
	args["project_id"] = projectID
	args["resource_shape_id"] = extResourceShapeID
	args["start_date"] = intervalStart
	args["end_date"] = intervalEnd

	// Build the tuple placeholders and fill the args map
	for i, pair := range resources {
		// Define the placeholder for the tuple
		placeholders[i] = fmt.Sprintf("(@system_id_%d::uuid, @system_resource_id_%d::text)", i+1, i+1)

		// Add named arguments for each system_id and system_resource_id pair
		args[fmt.Sprintf("system_id_%d", i+1)] = pair.SystemID
		args[fmt.Sprintf("system_resource_id_%d", i+1)] = pair.SystemResourceID
	}

	// Join the placeholders into the query
	query := fmt.Sprintf(getAllMetricsForResourcesSQL, strings.Join(placeholders, ", "))

	return getMany[model.ResourceMetricResult](ctx, r.conn(ctx), query, args)
}

func (r *postgresRepository) GetAggregateForExtResourceShapes(ctx context.Context, tenantID uuid.UUID,
	intervalStart time.Time, intervalEnd time.Time, projectID uuid.UUID, extResourceShapeIDs []uuid.UUID) ([]model.AnalysisMetricAggregate, error) {
	return getMany[model.AnalysisMetricAggregate](ctx, r.conn(ctx), getAggregateMetricsForExtResourceShapesSQL, pgx.NamedArgs{
		"tenant_id":       tenantID,
		"project_id":      projectID,
		"resource_shapes": extResourceShapeIDs,
		"start_date":      intervalStart,
		"end_date":        intervalEnd,
	})
}

func (r *postgresRepository) GetPerExtResourceShapeAggregate(ctx context.Context, tenantID uuid.UUID,
	intervalStart time.Time, intervalEnd time.Time, extResourceShapes []uuid.UUID) ([]model.AnalysisMetricExtResourceShapeAggregate, error) {
	return getMany[model.AnalysisMetricExtResourceShapeAggregate](ctx, r.conn(ctx), getExtResourceShapeAggregateMetricsSQL, pgx.NamedArgs{
		"tenant_id":       tenantID,
		"resource_shapes": extResourceShapes,
		"start_date":      intervalStart,
		"end_date":        intervalEnd,
	})
}

func (r *postgresRepository) GetAnalysisForResourceAtHash(ctx context.Context, systemID uuid.UUID, systemResourceID, resourceHash string) ([]model.ResourceAnalysisMetric, error) {
	return getMany[model.ResourceAnalysisMetric](ctx, r.conn(ctx), getResourceMetricsForResourceAtHashSQL, pgx.NamedArgs{
		"system_id":          systemID,
		"system_resource_id": systemResourceID,
		"resource_hash":      resourceHash,
	})
}

func (r *postgresRepository) IsShapeConfiguredForContinuousAnalysis(ctx context.Context, tenantID uuid.UUID, systemID uuid.UUID, systemResourceShapeID string) (bool, error) {
	type resourceShape struct {
		ResourceShape string `db:"resource_shape"`
	}
	data, err := getMany[resourceShape](ctx, r.conn(ctx), isShapeConfiguredForContinuousAnalysisSql, pgx.NamedArgs{
		"tenant_id":                tenantID,
		"system_id":                systemID,
		"system_resource_shape_id": systemResourceShapeID,
	})
	if err != nil {
		return false, err
	} else if len(data) == 0 {
		return false, nil
	} else {
		return true, nil
	}
}

func (r *postgresRepository) GetConfiguredShapesForContinuousAnalysisByProject(ctx context.Context, tenantID uuid.UUID, systemID uuid.UUID) ([]model.ProjectWithContinuousAnalysis, error) {
	return getMany[model.ProjectWithContinuousAnalysis](ctx, r.conn(ctx), getConfiguredShapesForContinuousAnalysisByProjectSql, pgx.NamedArgs{
		"system_id": systemID,
		"tenant_id": tenantID,
	})
}
