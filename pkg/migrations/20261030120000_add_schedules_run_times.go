package migrations

import (
	"context"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect"
)

func init() {
	Migrations.MustRegister(func(ctx context.Context, db *bun.DB) error {
		kind := "timestamp"

		switch db.Dialect().Name() {
		case dialect.PG:
			kind = "timestamptz"
		case dialect.MySQL:
			kind = "datetime"
		}

		for _, column := range []string{"next_run_at", "last_run_at"} {
			if _, err := db.NewAddColumn().
				Table("schedules").
				ColumnExpr("? ? NULL", bun.Ident(column), bun.Safe(kind)).
				Exec(ctx); err != nil {
				return err
			}
		}

		// Looked up on every tick of the scheduler.
		_, err := db.NewCreateIndex().
			Table("schedules").
			Index("schedules_next_run_at_idx").
			Column("next_run_at").
			IfNotExists().
			Exec(ctx)

		return err
	}, func(ctx context.Context, db *bun.DB) error {
		if _, err := db.NewDropIndex().
			Index("schedules_next_run_at_idx").
			IfExists().
			Exec(ctx); err != nil {
			return err
		}

		for _, column := range []string{"last_run_at", "next_run_at"} {
			if _, err := db.NewDropColumn().
				Table("schedules").
				Column(column).
				Exec(ctx); err != nil {
				return err
			}
		}

		return nil
	})
}
