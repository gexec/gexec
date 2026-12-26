package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/gexec/gexec/pkg/model"
	"github.com/gexec/gexec/pkg/validate"
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/uptrace/bun"
)

// Executions provides all database operations related to executions.
type Executions struct {
	client *Store
}

// List implements the listing of all executions.
func (s *Executions) List(ctx context.Context, projectID string, params model.ListParams) ([]*model.Execution, int64, error) {
	records := make([]*model.Execution, 0)

	q := s.client.handle.NewSelect().
		Model(&records).
		Relation("Template").
		Where("execution.project_id = ?", projectID)

	if val, ok := s.validSort(params.Sort); ok {
		q = q.Order(strings.Join(
			[]string{
				val,
				sortOrder(params.Order),
			},
			" ",
		))
	}

	if params.Search != "" {
		q = s.client.SearchQuery(q, params.Search)
	}

	counter, err := q.Count(ctx)

	if err != nil {
		return nil, 0, err
	}

	if params.Limit > 0 {
		q = q.Limit(params.Limit)
	}

	if params.Offset > 0 {
		q = q.Offset(params.Offset)
	}

	if err := q.Scan(ctx); err != nil {
		return nil, int64(counter), err
	}

	return records, int64(counter), nil
}

// Show implements the details for a specific execution.
func (s *Executions) Show(ctx context.Context, project *model.Project, name string) (*model.Execution, error) {
	record := &model.Execution{}

	q := s.client.handle.NewSelect().
		Model(record).
		Relation("Template").
		Where("execution.project_id = ?", project.ID).
		Where("execution.id = ?", name)

	if err := q.Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return record, ErrExecutionNotFound
		}

		return record, err
	}

	return record, nil
}

// Create implements the create of a new execution.
func (s *Executions) Create(ctx context.Context, project *model.Project, record *model.Execution) (*model.Execution, error) {
	if err := s.validate(ctx, record, false); err != nil {
		return nil, err
	}

	if _, err := s.client.handle.NewInsert().
		Model(record).
		Exec(ctx); err != nil {
		return nil, err
	}

	if _, err := s.client.handle.NewInsert().
		Model(model.PrepareEvent(
			s.client.principal,
			&model.Event{
				ProjectID:      project.ID,
				ProjectDisplay: project.Name,
				ObjectID:       record.ID,
				ObjectDisplay:  record.Name,
				ObjectType:     model.EventTypeExecution,
				Action:         model.EventActionCreate,
			},
		)).
		Exec(ctx); err != nil {
		return nil, err
	}

	if s.client.dispatcher != nil {
		if err := s.client.dispatcher.TryDispatch(ctx, project.ID); err != nil {
			slog.Error(
				"Failed to dispatch execution",
				slog.Any("error", err),
				slog.String("execution", record.ID),
			)
		}
	}

	return s.Show(ctx, project, record.ID)
}

// Update implements the update of an existing execution.
func (s *Executions) Update(ctx context.Context, project *model.Project, record *model.Execution) (*model.Execution, error) {
	if err := s.validate(ctx, record, true); err != nil {
		return nil, err
	}

	q := s.client.handle.NewUpdate().
		Model(record).
		Where("project_id = ?", project.ID).
		Where("id = ?", record.ID)

	if _, err := q.Exec(ctx); err != nil {
		return nil, err
	}

	if _, err := s.client.handle.NewInsert().
		Model(model.PrepareEvent(
			s.client.principal,
			&model.Event{
				ProjectID:      project.ID,
				ProjectDisplay: project.Name,
				ObjectID:       record.ID,
				ObjectDisplay:  record.Name,
				ObjectType:     model.EventTypeExecution,
				Action:         model.EventActionUpdate,
			},
		)).
		Exec(ctx); err != nil {
		return nil, err
	}

	return s.Show(ctx, project, record.ID)
}

// Delete implements the deletion of a execution.
func (s *Executions) Delete(ctx context.Context, project *model.Project, name string) error {
	record, err := s.Show(ctx, project, name)

	if err != nil {
		return err
	}

	if s.client.dispatcher != nil && isInFlight(record.Status) {
		if err := s.client.dispatcher.Cancel(ctx, record.ID); err != nil {
			slog.Error(
				"Failed to cancel execution before delete",
				slog.Any("error", err),
				slog.String("execution", record.ID),
			)
		}
	}

	q := s.client.handle.NewDelete().
		Model((*model.Execution)(nil)).
		Where("project_id = ?", project.ID).
		Where("id = ?", name)

	if _, err := q.Exec(ctx); err != nil {
		return err
	}

	if _, err := s.client.handle.NewInsert().
		Model(model.PrepareEvent(
			s.client.principal,
			&model.Event{
				ProjectID:      project.ID,
				ProjectDisplay: project.Name,
				ObjectID:       record.ID,
				ObjectDisplay:  record.Name,
				ObjectType:     model.EventTypeExecution,
				Action:         model.EventActionDelete,
			},
		)).
		Exec(ctx); err != nil {
		return err
	}

	return nil
}

// Purge implements the purge of the logs for an execution.
func (s *Executions) Purge(ctx context.Context, project *model.Project, name string) error {
	record, err := s.Show(ctx, project, name)

	if err != nil {
		return err
	}

	q := s.client.handle.NewDelete().
		Model((*model.Output)(nil)).
		Where("execution_id = ?", record.ID)

	if _, err := q.Exec(ctx); err != nil {
		return err
	}

	if _, err := s.client.handle.NewInsert().
		Model(model.PrepareEvent(
			s.client.principal,
			&model.Event{
				ProjectID:      project.ID,
				ProjectDisplay: project.Name,
				ObjectID:       record.ID,
				ObjectDisplay:  record.Name,
				ObjectType:     model.EventTypeOutput,
				Action:         model.EventActionDelete,
			},
		)).
		Exec(ctx); err != nil {
		return err
	}

	return nil
}

// UpdateStatus implements a bare status transition for an execution, used by
// the runner dispatch pipeline to record progress reported over the
// websocket connection, without touching any other field.
func (s *Executions) UpdateStatus(ctx context.Context, executionID string, status model.ExecutionStatus) error {
	_, err := s.TransitionStatus(ctx, executionID, status)

	return err
}

// TransitionStatus is UpdateStatus reporting whether the status actually
// changed. A final status is never left again: a runner reporting late, after
// the execution was already failed because the runner seemed gone, must not
// bring it back to life.
func (s *Executions) TransitionStatus(ctx context.Context, executionID string, status model.ExecutionStatus) (bool, error) {
	result, err := s.client.handle.NewUpdate().
		Model((*model.Execution)(nil)).
		Set("status = ?", status).
		Where("id = ?", executionID).
		Where("status NOT IN (?)", bun.List([]model.ExecutionStatus{
			model.ExecutionStatusSuccess,
			model.ExecutionStatusFailure,
			model.ExecutionStatusStopped,
			model.ExecutionStatusRejected,
		})).
		Exec(ctx)

	if err != nil {
		return false, err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return false, err
	}

	return affected > 0, nil
}

// Find loads an execution by its id alone, without a project, for the
// dispatch pipeline.
func (s *Executions) Find(ctx context.Context, executionID string) (*model.Execution, error) {
	record := &model.Execution{}

	if err := s.client.handle.NewSelect().
		Model(record).
		Where("id = ?", executionID).
		Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return record, ErrExecutionNotFound
		}

		return record, err
	}

	return record, nil
}

// ListInFlightByRunner returns the executions a runner is holding, i.e. which
// were handed to it and are not finished.
func (s *Executions) ListInFlightByRunner(ctx context.Context, runnerID string) ([]*model.Execution, error) {
	records := make([]*model.Execution, 0)

	if err := s.client.handle.NewSelect().
		Model(&records).
		Where("runner_id = ?", runnerID).
		Where("status IN (?)", bun.List([]model.ExecutionStatus{
			model.ExecutionStatusStarting,
			model.ExecutionStatusRunning,
			model.ExecutionStatusStopping,
		})).
		Scan(ctx); err != nil {
		return nil, err
	}

	return records, nil
}

// ListOrphaned returns the running executions whose runner is offline, and
// has been for longer than grace.
func (s *Executions) ListOrphaned(ctx context.Context, grace time.Duration) ([]*model.Execution, error) {
	records := make([]*model.Execution, 0)

	cutoff := time.Now().Add(-grace)

	if err := s.client.handle.NewSelect().
		Model(&records).
		Where("status IN (?)", bun.List([]model.ExecutionStatus{
			model.ExecutionStatusRunning,
			model.ExecutionStatusStopping,
		})).
		Where("runner_id IN (?)", s.client.handle.NewSelect().
			Model((*model.Runner)(nil)).
			Column("id").
			Where("status = ?", model.RunnerStatusOffline).
			Where("last_seen_at IS NULL OR last_seen_at < ?", cutoff)).
		Scan(ctx); err != nil {
		return nil, err
	}

	return records, nil
}

// MarkAcked records that a runner has acknowledged receipt of a job, distinct
// from the "starting" status NextWaiting already set on claim — this is the
// signal the dispatch watchdog needs to tell "claimed but never acknowledged"
// (stuck, the assignment was likely lost) apart from "acknowledged and
// legitimately still starting up" (fine, just slow).
func (s *Executions) MarkAcked(ctx context.Context, executionID string) error {
	_, err := s.client.handle.NewUpdate().
		Model((*model.Execution)(nil)).
		Set("acked_at = ?", time.Now()).
		Where("id = ?", executionID).
		Exec(ctx)

	return err
}

// isInFlight reports whether an execution's status represents a job that may
// currently be assigned to or running on a runner, as opposed to one that
// hasn't started yet or has already reached a terminal state.
func isInFlight(status model.ExecutionStatus) bool {
	switch status {
	case model.ExecutionStatusStarting, model.ExecutionStatusRunning, model.ExecutionStatusStopping:
		return true
	default:
		return false
	}
}

// StaleExecution identifies an execution the dispatch watchdog reset back to
// waiting because it was claimed but never acknowledged within the deadline.
type StaleExecution struct {
	ExecutionID string
	ProjectID   string
	RunnerID    string
}

// ResetStale finds executions stuck at "starting" with no acknowledgment
// past deadline and atomically reverts them to "waiting" (a compare-and-swap
// guarded by the same starting+unacked condition, in case a real ack races
// in between the query and the fix-up), so a lost job.assign publish — core
// NATS drops a message with no live subscriber, silently — doesn't strand a
// job forever. Returns the executions it actually reset, each naming the
// runner that was holding it so the caller can free that runner back to
// idle and retry dispatch.
func (s *Executions) ResetStale(ctx context.Context, deadline time.Duration) ([]StaleExecution, error) {
	cutoff := time.Now().Add(-deadline)

	var candidates []*model.Execution

	if err := s.client.handle.NewSelect().
		Model(&candidates).
		Column("id", "project_id", "runner_id").
		Where("status = ?", model.ExecutionStatusStarting).
		Where("acked_at IS NULL").
		Where("updated_at < ?", cutoff).
		Scan(ctx); err != nil {
		return nil, err
	}

	reset := make([]StaleExecution, 0, len(candidates))

	for _, candidate := range candidates {
		result, err := s.client.handle.NewUpdate().
			Model((*model.Execution)(nil)).
			Set("status = ?", model.ExecutionStatusWaiting).
			Where("id = ? AND status = ? AND acked_at IS NULL", candidate.ID, model.ExecutionStatusStarting).
			Exec(ctx)

		if err != nil {
			return reset, err
		}

		affected, err := result.RowsAffected()

		if err != nil {
			return reset, err
		}

		if affected == 0 {
			continue
		}

		reset = append(reset, StaleExecution{
			ExecutionID: candidate.ID,
			ProjectID:   candidate.ProjectID,
			RunnerID:    candidate.RunnerID,
		})
	}

	return reset, nil
}

// CreateOutput appends a single log chunk for an execution, used by the
// runner dispatch pipeline as output is streamed back over the websocket
// connection.
func (s *Executions) CreateOutput(ctx context.Context, executionID, content string) (string, error) {
	id, _, err := s.CreateOutputOnce(ctx, executionID, "", content)

	return id, err
}

// CreateOutputOnce stores one log chunk under the given id, or a fresh one if
// the id is empty. A chunk that is already stored is left alone, which makes
// sending the same chunk twice, as a runner does if it was unsure whether a
// chunk arrived, harmless. It reports whether the chunk is new.
func (s *Executions) CreateOutputOnce(ctx context.Context, executionID, id, content string) (string, bool, error) {
	record := &model.Output{
		ID:          id,
		ExecutionID: executionID,
		Content:     content,
	}

	result, err := s.client.handle.NewInsert().
		Model(record).
		Ignore().
		Exec(ctx)

	if err != nil {
		return "", false, err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return "", false, err
	}

	return record.ID, affected > 0, nil
}

// NextWaiting atomically claims the oldest execution still waiting to be
// dispatched, scoped to a project if projectID is given, or across every
// project otherwise (the fallback used when an unassigned runner comes
// available). Claiming flips its status straight to "starting" via a
// conditional update (same compare-and-swap shape as Runners.ClaimIdle) so
// two concurrent TryDispatch calls — e.g. two runners going idle at the same
// moment — can't both grab the same waiting execution and double-dispatch
// it to different runners.
func (s *Executions) NextWaiting(ctx context.Context, projectID, runnerID string) (*model.Execution, error) {
	ids := make([]string, 0)

	q := s.client.handle.NewSelect().
		Model((*model.Execution)(nil)).
		Column("id").
		Where("status = ?", model.ExecutionStatusWaiting).
		Order("created_at ASC")

	if projectID != "" {
		q = q.Where("project_id = ?", projectID)
	}

	if err := q.Scan(ctx, &ids); err != nil {
		return nil, err
	}

	for _, id := range ids {
		result, err := s.client.handle.NewUpdate().
			Model((*model.Execution)(nil)).
			Set("status = ?, runner_id = ?", model.ExecutionStatusStarting, runnerID).
			Where("id = ? AND status = ?", id, model.ExecutionStatusWaiting).
			Exec(ctx)

		if err != nil {
			return nil, err
		}

		affected, err := result.RowsAffected()

		if err != nil {
			return nil, err
		}

		if affected == 0 {
			continue
		}

		record := &model.Execution{}

		if err := s.client.handle.NewSelect().
			Model(record).
			Relation("Template.Repository.Credential").
			Relation("Template.Inventory.Repository.Credential").
			Relation("Template.Inventory.Credential").
			Relation("Template.Inventory.Become").
			Relation("Template.Environment.Secrets").
			Relation("Template.Environment.Values").
			Relation("Template.Surveys.Values").
			Relation("Template.Vaults.Credential").
			Where("execution.id = ?", id).
			Scan(ctx); err != nil {
			return nil, err
		}

		if err := record.DeserializeSecret(s.client.encrypt.Passphrase); err != nil {
			return nil, fmt.Errorf("failed to decrypt job secrets: %w", err)
		}

		// Template.DeserializeSecret cascades into every Vault, but
		// TemplateVault.DeserializeSecret is a pre-existing no-op that never
		// touches its own Credential field — decrypt each vault's credential
		// explicitly here rather than relying on that cascade.
		if record.Template != nil {
			for _, vault := range record.Template.Vaults {
				if vault.Credential == nil {
					continue
				}

				if err := vault.Credential.DeserializeSecret(s.client.encrypt.Passphrase); err != nil {
					return nil, fmt.Errorf("failed to decrypt vault credential: %w", err)
				}
			}
		}

		return record, nil
	}

	return nil, ErrExecutionNotFound
}

// Outputs implements the output of the logg for an execution.
func (s *Executions) Outputs(ctx context.Context, _ *model.Project, execution *model.Execution) ([]*model.Output, error) {
	records := make([]*model.Output, 0)

	q := s.client.handle.NewSelect().
		Model(&records).
		Order("output.created_at ASC").
		Where("output.execution_id = ?", execution.ID)

	if err := q.Scan(ctx); err != nil {
		return nil, err
	}

	return records, nil
}

// ValidateExists simply provides a validator for this record type.
func (s *Executions) ValidateExists(ctx context.Context, projectID string) func(value interface{}) error {
	return func(value interface{}) error {
		val, _ := value.(string)

		if val == "" {
			return nil
		}

		q := s.client.handle.NewSelect().
			Model((*model.Execution)(nil)).
			Where("project_id = ?", projectID).
			Where("id = ?", val)

		exists, err := q.Exists(ctx)

		if err != nil {
			return err
		}

		if !exists {
			return errors.New("does not exist")
		}

		return nil
	}
}

func (s *Executions) validate(ctx context.Context, record *model.Execution, _ bool) error {
	errs := validate.Errors{}

	if err := validation.Validate(
		record.TemplateID,
		validation.Required,
		validation.By(s.client.Templates.ValidateExists(ctx, record.ProjectID)),
	); err != nil {
		errs.Errors = append(errs.Errors, validate.Error{
			Field: "template_id",
			Error: err,
		})
	}

	if len(errs.Errors) > 0 {
		return errs
	}

	return nil
}

func (s *Executions) validSort(val string) (string, bool) {
	if val == "" {
		return "execution.created_at", true
	}

	val = strings.ToLower(val)

	for key, name := range map[string]string{
		"template": "template.name",
		"status":   "execution.status",
		"created":  "execution.created_at",
		"updated":  "execution.updated_at",
	} {
		if val == key {
			return name, true
		}
	}

	return "execution.created_at", true
}
