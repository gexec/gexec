package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Machiel/slugify"
	"github.com/dchest/uniuri"
	"github.com/gexec/gexec/pkg/model"
	"github.com/gexec/gexec/pkg/validate"
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/uptrace/bun"
)

// Runners provides all database operations related to runners.
type Runners struct {
	client *Store
}

// List implements the listing of all runners.
func (s *Runners) List(ctx context.Context, projectID string, params model.ListParams) ([]*model.Runner, int64, error) {
	records := make([]*model.Runner, 0)

	q := s.client.handle.NewSelect().
		Model(&records)

	if projectID != "" {
		q = q.Where("runner.project_id = ?", projectID)
	}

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

// Show implements the details for a specific runner.
func (s *Runners) Show(ctx context.Context, project *model.Project, name string) (*model.Runner, error) {
	record := &model.Runner{}

	q := s.client.handle.NewSelect().
		Model(record).
		Where("runner.id = ? OR runner.slug = ?", name, name)

	if project.ID != "" {
		q = q.Where("runner.project_id = ?", project.ID)
	}

	if err := q.Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return record, ErrRunnerNotFound
		}

		return record, err
	}

	return record, nil
}

// Create implements the create of a new runner.
func (s *Runners) Create(ctx context.Context, project *model.Project, record *model.Runner) (*model.Runner, error) {
	if record.Slug == "" {
		record.Slug = s.slugify(
			ctx,
			"slug",
			record.Name,
			"",
			project.ID,
		)
	}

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
				ObjectType:     model.EventTypeRunner,
				Action:         model.EventActionCreate,
			},
		)).
		Exec(ctx); err != nil {
		return nil, err
	}

	return s.Show(ctx, project, record.ID)
}

// Update implements the update of an existing runner.
func (s *Runners) Update(ctx context.Context, project *model.Project, record *model.Runner) (*model.Runner, error) {
	if record.Slug == "" {
		record.Slug = s.slugify(
			ctx,
			"slug",
			record.Name,
			record.ID,
			project.ID,
		)
	}

	if err := s.validate(ctx, record, true); err != nil {
		return nil, err
	}

	q := s.client.handle.NewUpdate().
		Model(record).
		Where("id = ?", record.ID)

	if project.ID != "" {
		q = q.Where("project_id = ?", project.ID)
	}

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
				ObjectType:     model.EventTypeRunner,
				Action:         model.EventActionUpdate,
			},
		)).
		Exec(ctx); err != nil {
		return nil, err
	}

	return s.Show(ctx, project, record.ID)
}

// Delete implements the deletion of a runner.
func (s *Runners) Delete(ctx context.Context, project *model.Project, name string) error {
	record, err := s.Show(ctx, project, name)

	if err != nil {
		return err
	}

	q := s.client.handle.NewDelete().
		Model((*model.Runner)(nil)).
		Where("id = ? OR slug = ?", name, name)

	if project.ID != "" {
		q = q.Where("project_id = ?", project.ID)
	}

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
				ObjectType:     model.EventTypeRunner,
				Action:         model.EventActionDelete,
			},
		)).
		Exec(ctx); err != nil {
		return err
	}

	return nil
}

// ShowByTokenHash implements the lookup of a runner by its token hash, used
// to authenticate a runner's websocket connection without ever decrypting
// the stored token.
func (s *Runners) ShowByTokenHash(ctx context.Context, hash string) (*model.Runner, error) {
	record := &model.Runner{}

	if err := s.client.handle.NewSelect().
		Model(record).
		Where("token_hash = ?", hash).
		Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return record, ErrRunnerNotFound
		}

		return record, err
	}

	return record, nil
}

// ClaimIdle atomically claims one idle runner, preferring a project-scoped
// one and falling back to an unassigned one. Returns ErrNoRunnerAvailable if
// nothing is currently claimable.
func (s *Runners) ClaimIdle(ctx context.Context, projectID string) (*model.Runner, error) {
	candidates, err := s.idleCandidateIDs(ctx, projectID)

	if err != nil {
		return nil, err
	}

	for _, id := range candidates {
		result, err := s.client.handle.NewUpdate().
			Model((*model.Runner)(nil)).
			Set("status = ?", model.RunnerStatusBusy).
			Where("id = ? AND status = ?", id, model.RunnerStatusIdle).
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

		record := &model.Runner{}

		if err := s.client.handle.NewSelect().
			Model(record).
			Where("id = ?", id).
			Scan(ctx); err != nil {
			return nil, err
		}

		return record, nil
	}

	return nil, ErrNoRunnerAvailable
}

func (s *Runners) idleCandidateIDs(ctx context.Context, projectID string) ([]string, error) {
	ids := make([]string, 0)

	if projectID != "" {
		if err := s.client.handle.NewSelect().
			Model((*model.Runner)(nil)).
			Column("id").
			Where("project_id = ? AND status = ?", projectID, model.RunnerStatusIdle).
			Scan(ctx, &ids); err != nil {
			return nil, err
		}

		if len(ids) > 0 {
			return ids, nil
		}
	}

	if err := s.client.handle.NewSelect().
		Model((*model.Runner)(nil)).
		Column("id").
		Where("project_id IS NULL AND status = ?", model.RunnerStatusIdle).
		Scan(ctx, &ids); err != nil {
		return nil, err
	}

	return ids, nil
}

// MarkOnline records that a runner's websocket connection came up. A runner
// that is currently busy (reconnecting mid-job) is left busy — only its
// last-seen timestamp is touched; the status flip to idle only happens for
// a runner that was offline.
func (s *Runners) MarkOnline(ctx context.Context, id, connectionID string) error {
	if _, err := s.client.handle.NewUpdate().
		Model((*model.Runner)(nil)).
		Set("last_seen_at = ?", time.Now()).
		Set("connection_id = ?", connectionID).
		Where("id = ?", id).
		Exec(ctx); err != nil {
		return err
	}

	_, err := s.client.handle.NewUpdate().
		Model((*model.Runner)(nil)).
		Set("status = ?", model.RunnerStatusIdle).
		Where("id = ? AND status != ?", id, model.RunnerStatusBusy).
		Exec(ctx)

	return err
}

// MarkOffline records that the websocket connection of a runner dropped, as
// long as that connection is still the one that brought the runner online.
// The runner may have connected to another server instance in the meantime,
// the one which only now notices the old connection is gone must not take
// the runner offline then.
func (s *Runners) MarkOffline(ctx context.Context, id, connectionID string) error {
	_, err := s.client.handle.NewUpdate().
		Model((*model.Runner)(nil)).
		Set("status = ?", model.RunnerStatusOffline).
		Where("id = ?", id).
		Where("connection_id = ? OR connection_id IS NULL", connectionID).
		Exec(ctx)

	return err
}

// MarkBusy makes sure a runner is recorded as busy, e.g. because it reconnected
// while still running a job.
func (s *Runners) MarkBusy(ctx context.Context, id string) error {
	_, err := s.client.handle.NewUpdate().
		Model((*model.Runner)(nil)).
		Set("status = ?", model.RunnerStatusBusy).
		Where("id = ?", id).
		Exec(ctx)

	return err
}

// MarkStaleOffline marks every runner as offline that was reported as
// connected but has not been seen for longer than staleAfter, which happens
// if the server holding its connection went away without cleaning up. It
// returns the ids of the runners it marked.
func (s *Runners) MarkStaleOffline(ctx context.Context, staleAfter time.Duration) ([]string, error) {
	ids := make([]string, 0)

	cutoff := time.Now().Add(-staleAfter)

	if err := s.client.handle.NewSelect().
		Model((*model.Runner)(nil)).
		Column("id").
		Where("status != ?", model.RunnerStatusOffline).
		Where("last_seen_at IS NULL OR last_seen_at < ?", cutoff).
		Scan(ctx, &ids); err != nil {
		return nil, err
	}

	marked := make([]string, 0, len(ids))

	for _, id := range ids {
		result, err := s.client.handle.NewUpdate().
			Model((*model.Runner)(nil)).
			Set("status = ?", model.RunnerStatusOffline).
			Where("id = ? AND status != ?", id, model.RunnerStatusOffline).
			Where("last_seen_at IS NULL OR last_seen_at < ?", cutoff).
			Exec(ctx)

		if err != nil {
			return marked, err
		}

		if affected, err := result.RowsAffected(); err == nil && affected > 0 {
			marked = append(marked, id)
		}
	}

	return marked, nil
}

// Heartbeat updates a runner's last-seen timestamp without touching status.
func (s *Runners) Heartbeat(ctx context.Context, id string) error {
	_, err := s.client.handle.NewUpdate().
		Model((*model.Runner)(nil)).
		Set("last_seen_at = ?", time.Now()).
		Where("id = ?", id).
		Exec(ctx)

	return err
}

// Release marks a runner idle again after it finished a job, win or lose.
func (s *Runners) Release(ctx context.Context, id string) error {
	_, err := s.client.handle.NewUpdate().
		Model((*model.Runner)(nil)).
		Set("status = ?", model.RunnerStatusIdle).
		Where("id = ?", id).
		Exec(ctx)

	return err
}

// ValidateExists simply provides a validator for this record type.
func (s *Runners) ValidateExists(ctx context.Context, projectID string) func(value interface{}) error {
	return func(value interface{}) error {
		val, _ := value.(string)

		if val == "" {
			return nil
		}

		q := s.client.handle.NewSelect().
			Model((*model.Runner)(nil)).
			Where("id = ? OR slug = ?", val, val)

		if projectID != "" {
			q = q.Where("project_id = ?", projectID)
		}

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

func (s *Runners) validate(ctx context.Context, record *model.Runner, _ bool) error {
	errs := validate.Errors{}

	if err := validation.Validate(
		record.Slug,
		validation.Required,
		validation.Length(3, 255),
		validation.By(s.uniqueValueIsPresent(ctx, "slug", record.ID, record.ProjectID)),
	); err != nil {
		errs.Errors = append(errs.Errors, validate.Error{
			Field: "slug",
			Error: err,
		})
	}

	if err := validation.Validate(
		record.Name,
		validation.Required,
		validation.Length(3, 255),
		validation.By(s.uniqueValueIsPresent(ctx, "name", record.ID, record.ProjectID)),
	); err != nil {
		errs.Errors = append(errs.Errors, validate.Error{
			Field: "name",
			Error: err,
		})
	}

	if err := validation.Validate(
		record.Token,
		validation.Required,
	); err != nil {
		errs.Errors = append(errs.Errors, validate.Error{
			Field: "token",
			Error: err,
		})
	}

	if len(errs.Errors) > 0 {
		return errs
	}

	return nil
}

func (s *Runners) uniqueValueIsPresent(ctx context.Context, key, id, projectID string) func(value interface{}) error {
	return func(value interface{}) error {
		val, _ := value.(string)

		q := s.client.handle.NewSelect().
			Model((*model.Runner)(nil)).
			Where("? = ?", bun.Ident(key), val)

		if projectID != "" {
			q = q.Where("project_id = ?", projectID)
		}

		if id != "" {
			q = q.Where(
				"id != ?",
				id,
			)
		}

		exists, err := q.Exists(ctx)

		if err != nil {
			return err
		}

		if exists {
			return errors.New("is already taken")
		}

		return nil
	}
}

func (s *Runners) slugify(ctx context.Context, column, value, id, projectID string) string {
	var (
		slug string
	)

	for i := 0; true; i++ {
		if i == 0 {
			slug = slugify.Slugify(value)
		} else {
			slug = slugify.Slugify(
				fmt.Sprintf("%s-%s", value, uniuri.NewLen(6)),
			)
		}

		query := s.client.handle.NewSelect().
			Model((*model.Runner)(nil)).
			Where("? = ?", bun.Ident(column), slug)

		if projectID != "" {
			query = query.Where("project_id = ?", projectID)
		}

		if id != "" {
			query = query.Where(
				"id != ?",
				id,
			)
		}

		if count, err := query.Count(
			ctx,
		); err == nil && count == 0 {
			break
		}
	}

	return slug
}

func (s *Runners) validSort(val string) (string, bool) {
	if val == "" {
		return "runner.name", true
	}

	val = strings.ToLower(val)

	for key, name := range map[string]string{
		"name":    "runner.name",
		"slug":    "runner.slug",
		"token":   "runner.token",
		"created": "runner.created_at",
		"updated": "runner.updated_at",
	} {
		if val == key {
			return name, true
		}
	}

	return "runner.name", true
}
