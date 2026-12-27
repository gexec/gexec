package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Machiel/slugify"
	"github.com/adhocore/gronx"
	"github.com/dchest/uniuri"
	"github.com/gexec/gexec/pkg/model"
	"github.com/gexec/gexec/pkg/validate"
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/uptrace/bun"
)

// Schedules provides all database operations related to schedules.
type Schedules struct {
	client *Store
}

// List implements the listing of all schedules.
func (s *Schedules) List(ctx context.Context, projectID string, params model.ListParams) ([]*model.Schedule, int64, error) {
	records := make([]*model.Schedule, 0)

	q := s.client.handle.NewSelect().
		Model(&records).
		Relation("Template").
		Where("schedule.project_id = ?", projectID)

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

// Show implements the details for a specific schedule.
func (s *Schedules) Show(ctx context.Context, project *model.Project, name string) (*model.Schedule, error) {
	record := &model.Schedule{}

	q := s.client.handle.NewSelect().
		Model(record).
		Relation("Template").
		Where("schedule.project_id = ?", project.ID).
		Where("schedule.id = ? OR schedule.slug = ?", name, name)

	if err := q.Scan(ctx); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return record, ErrScheduleNotFound
		}

		return record, err
	}

	return record, nil
}

// Create implements the create of a new schedule.
func (s *Schedules) Create(ctx context.Context, project *model.Project, record *model.Schedule) (*model.Schedule, error) {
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

	record.NextRunAt = nextRun(record, time.Now())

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
				ObjectType:     model.EventTypeSchedule,
				Action:         model.EventActionCreate,
			},
		)).
		Exec(ctx); err != nil {
		return nil, err
	}

	return s.Show(ctx, project, record.ID)
}

// Update implements the update of an existing schedule.
func (s *Schedules) Update(ctx context.Context, project *model.Project, record *model.Schedule) (*model.Schedule, error) {
	if record.Slug == "" {
		record.Slug = s.slugify(
			ctx,
			"slug",
			record.Name,
			"",
			project.ID,
		)
	}

	if err := s.validate(ctx, record, true); err != nil {
		return nil, err
	}

	// A changed expression or an activation must not be judged by the old
	// plan, so it starts over from now without catching up on anything.
	record.NextRunAt = nextRun(record, time.Now())

	q := s.client.handle.NewUpdate().
		Model(record).
		ExcludeColumn("last_run_at").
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
				ObjectType:     model.EventTypeSchedule,
				Action:         model.EventActionUpdate,
			},
		)).
		Exec(ctx); err != nil {
		return nil, err
	}

	return s.Show(ctx, project, record.ID)
}

// Delete implements the deletion of a schedule.
func (s *Schedules) Delete(ctx context.Context, project *model.Project, name string) error {
	record, err := s.Show(ctx, project, name)

	if err != nil {
		return err
	}

	q := s.client.handle.NewDelete().
		Model((*model.Schedule)(nil)).
		Where("project_id = ?", project.ID).
		Where("id = ? OR slug = ?", name, name)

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
				ObjectType:     model.EventTypeSchedule,
				Action:         model.EventActionDelete,
			},
		)).
		Exec(ctx); err != nil {
		return err
	}

	return nil
}

// NextRun computes the first occurrence of the cron expression after the
// given time, evaluated in UTC.
func NextRun(expression string, after time.Time) (time.Time, error) {
	next, err := gronx.NextTickAfter(expression, after.UTC(), false)

	if err != nil {
		return time.Time{}, err
	}

	return next.UTC(), nil
}

// PreviousRun computes the latest occurrence of the cron expression at or
// before the given time, evaluated in UTC.
func PreviousRun(expression string, before time.Time) (time.Time, error) {
	// Occurrences sit on full minutes, but the inclusive lookup hands back the
	// given time as is when its minute matches, seconds included.
	prev, err := gronx.PrevTickBefore(expression, before.UTC().Truncate(time.Minute), true)

	if err != nil {
		return time.Time{}, err
	}

	return prev.UTC(), nil
}

func nextRun(record *model.Schedule, after time.Time) *time.Time {
	if !record.Active {
		return nil
	}

	next, err := NextRun(record.Cron, after)

	if err != nil {
		return nil
	}

	return &next
}

// Due lists the active schedules whose planned run is reached, including the
// ones nothing has been planned for yet, oldest first.
func (s *Schedules) Due(ctx context.Context, now time.Time, limit int) ([]*model.Schedule, error) {
	records := make([]*model.Schedule, 0)

	if err := s.client.handle.NewSelect().
		Model(&records).
		Relation("Project").
		Where("schedule.active = ?", true).
		Where("schedule.next_run_at IS NULL OR schedule.next_run_at <= ?", now.UTC()).
		Order("schedule.next_run_at ASC").
		Limit(int64(limit)).
		Scan(ctx); err != nil {
		return nil, err
	}

	return records, nil
}

// Claim moves the plan of a schedule from the run the caller has seen to the
// next one, and records the run when ran is given. It is a compare-and-swap,
// so with multiple servers exactly one of them wins a due run.
func (s *Schedules) Claim(ctx context.Context, record *model.Schedule, next time.Time, ran *time.Time) (bool, error) {
	q := s.client.handle.NewUpdate().
		Model((*model.Schedule)(nil)).
		Set("next_run_at = ?", next.UTC()).
		Where("id = ?", record.ID).
		Where("active = ?", true)

	if ran != nil {
		q = q.Set("last_run_at = ?", ran.UTC())
	}

	if record.NextRunAt == nil {
		q = q.Where("next_run_at IS NULL")
	} else {
		q = q.Where("next_run_at = ?", record.NextRunAt.UTC())
	}

	res, err := q.Exec(ctx)

	if err != nil {
		return false, err
	}

	affected, err := res.RowsAffected()

	if err != nil {
		return false, err
	}

	return affected == 1, nil
}

// Trigger creates the execution for a schedule and hands it to the
// dispatcher. It deliberately doesn't use the principal of the store, a
// scheduled execution doesn't belong to any user.
func (s *Schedules) Trigger(ctx context.Context, record *model.Schedule) (*model.Execution, error) {
	execution := &model.Execution{
		ProjectID:  record.ProjectID,
		TemplateID: record.TemplateID,
	}

	if _, err := s.client.handle.NewInsert().
		Model(execution).
		Exec(ctx); err != nil {
		return nil, err
	}

	event := &model.Event{
		ProjectID:     record.ProjectID,
		ObjectID:      execution.ID,
		ObjectDisplay: execution.Name,
		ObjectType:    model.EventTypeExecution,
		Action:        model.EventActionCreate,
	}

	if record.Project != nil {
		event.ProjectDisplay = record.Project.Name
	}

	if _, err := s.client.handle.NewInsert().
		Model(event).
		Exec(ctx); err != nil {
		return execution, err
	}

	if s.client.dispatcher != nil {
		if err := s.client.dispatcher.TryDispatch(ctx, record.ProjectID); err != nil {
			return execution, err
		}
	}

	return execution, nil
}

// ValidateExists simply provides a validator for this record type.
func (s *Schedules) ValidateExists(ctx context.Context, projectID string) func(value interface{}) error {
	return func(value interface{}) error {
		val, _ := value.(string)

		if val == "" {
			return nil
		}

		q := s.client.handle.NewSelect().
			Model((*model.Schedule)(nil)).
			Where("project_id = ?", projectID).
			Where("id = ? OR slug = ?", val, val)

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

func (s *Schedules) validate(ctx context.Context, record *model.Schedule, _ bool) error {
	errs := validate.Errors{}

	if err := validation.Validate(
		record.TemplateID,
		validation.By(s.client.Templates.ValidateExists(ctx, record.ProjectID)),
	); err != nil {
		errs.Errors = append(errs.Errors, validate.Error{
			Field: "template_id",
			Error: err,
		})
	}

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
		record.Cron,
		validation.Required,
		validate.CronSyntax,
	); err != nil {
		errs.Errors = append(errs.Errors, validate.Error{
			Field: "cron",
			Error: err,
		})
	}

	if len(errs.Errors) > 0 {
		return errs
	}

	return nil
}

func (s *Schedules) uniqueValueIsPresent(ctx context.Context, key, id, projectID string) func(value interface{}) error {
	return func(value interface{}) error {
		val, _ := value.(string)

		q := s.client.handle.NewSelect().
			Model((*model.Schedule)(nil)).
			Where("project_id = ?", projectID).
			Where("? = ?", bun.Ident(key), val)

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

func (s *Schedules) slugify(ctx context.Context, column, value, id, projectID string) string {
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
			Model((*model.Schedule)(nil)).
			Where("project_id = ?", projectID).
			Where("? = ?", bun.Ident(column), slug)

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

func (s *Schedules) validSort(val string) (string, bool) {
	if val == "" {
		return "schedule.name", true
	}

	val = strings.ToLower(val)

	for key, name := range map[string]string{
		"template": "template.name",
		"name":     "schedule.name",
		"slug":     "schedule.slug",
		"cron":     "schedule.cron",
		"active":   "schedule.active",
		"created":  "schedule.created_at",
		"updated":  "schedule.updated_at",
	} {
		if val == key {
			return name, true
		}
	}

	return "schedule.name", true
}
