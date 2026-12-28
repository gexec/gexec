package migrations

import (
	"context"
	"time"

	"github.com/uptrace/bun"
)

func init() {
	Migrations.MustRegister(func(ctx context.Context, db *bun.DB) error {
		type Runner struct {
			bun.BaseModel `bun:"table:runners"`

			ID         string     `bun:",pk,type:varchar(26)"`
			ProjectID  string     `bun:",nullzero,type:varchar(26)"`
			Slug       string     `bun:"type:varchar(255)"`
			Name       string     `bun:"type:varchar(255)"`
			Token      string     `bun:"type:varchar(255)"`
			TokenHash  string     `bun:"type:varchar(64)"`
			Status     string     `bun:"type:varchar(32),default:'offline'"`
			LastSeenAt *time.Time `bun:",nullzero"`
			// ConnectionID is the connection that most recently registered.
			ConnectionID string    `bun:",nullzero,type:varchar(26)"`
			CreatedAt    time.Time `bun:",nullzero,notnull,default:current_timestamp"`
			UpdatedAt    time.Time `bun:",nullzero,notnull,default:current_timestamp"`
		}

		if _, err := db.NewCreateTable().
			Model((*Runner)(nil)).
			WithForeignKeys().
			ForeignKey(`(project_id) REFERENCES projects (id) ON DELETE CASCADE`).
			Exec(ctx); err != nil {
			return err
		}

		_, err := db.NewCreateIndex().
			Model((*Runner)(nil)).
			Index("runners_token_hash_idx").
			Column("token_hash").
			Exec(ctx)

		return err
	}, func(ctx context.Context, db *bun.DB) error {
		type Runner struct {
			bun.BaseModel `bun:"table:runners"`
		}

		_, err := db.NewDropTable().
			Model((*Runner)(nil)).
			IfExists().
			Exec(ctx)

		return err
	})
}
