package migrations

import (
	"context"
	"time"

	"github.com/uptrace/bun"
)

func init() {
	Migrations.MustRegister(func(ctx context.Context, db *bun.DB) error {
		type Schedule struct {
			bun.BaseModel `bun:"table:schedules"`

			ID         string     `bun:",pk,type:varchar(26)"`
			ProjectID  string     `bun:"type:varchar(26)"`
			TemplateID string     `bun:"type:varchar(26)"`
			Slug       string     `bun:"type:varchar(255)"`
			Name       string     `bun:"type:varchar(255)"`
			Cron       string     `bun:"type:varchar(255)"`
			Active     bool       `bun:"type:bool"`
			NextRunAt  *time.Time `bun:",nullzero"`
			LastRunAt  *time.Time `bun:",nullzero"`
			CreatedAt  time.Time  `bun:",nullzero,notnull,default:current_timestamp"`
			UpdatedAt  time.Time  `bun:",nullzero,notnull,default:current_timestamp"`
		}

		if _, err := db.NewCreateTable().
			Model((*Schedule)(nil)).
			WithForeignKeys().
			ForeignKey(`(project_id) REFERENCES projects (id) ON DELETE CASCADE`).
			ForeignKey(`(template_id) REFERENCES templates (id) ON DELETE CASCADE`).
			Exec(ctx); err != nil {
			return err
		}

		// Looked up on every tick of the scheduler.
		_, err := db.NewCreateIndex().
			Model((*Schedule)(nil)).
			Index("schedules_next_run_at_idx").
			Column("next_run_at").
			Exec(ctx)

		return err
	}, func(ctx context.Context, db *bun.DB) error {
		type Schedule struct {
			bun.BaseModel `bun:"table:schedules"`
		}

		if err := dropIndex(ctx, db, "schedules", "schedules_next_run_at_idx"); err != nil {
			return err
		}

		_, err := db.NewDropTable().
			Model((*Schedule)(nil)).
			IfExists().
			Exec(ctx)

		return err
	})
}
