package migrations

import (
	"context"

	"github.com/uptrace/bun"
)

func init() {
	Migrations.MustRegister(func(ctx context.Context, db *bun.DB) error {
		type Runner struct {
			bun.BaseModel `bun:"table:runners"`

			ID        string `bun:",pk,type:varchar(26)"`
			ProjectID string `bun:"type:varchar(26)"`
			Slug      string `bun:"type:varchar(255)"`
		}

		_, err := db.NewCreateIndex().
			Model((*Runner)(nil)).
			Index("runners_project_id_and_slug_idx").
			Column("project_id").
			Column("slug").
			Unique().
			Exec(ctx)

		return err
	}, func(ctx context.Context, db *bun.DB) error {
		return dropIndex(ctx, db, "runners", "runners_project_id_and_slug_idx")
	})
}
