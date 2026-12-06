package rrn_test

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/bowerbird-si/laravel-go-rijksregisternummer"
)

// loadPersonNumber is the third recipe of the cookbook (docs/cookbook.md). It
// is compiled here, not run: it needs a database. Its two calls are checked
// by TestSQL and TestSlogNeverLogsANumber.
func loadPersonNumber(ctx context.Context, db *sql.DB, id int64, logger *slog.Logger) (rrn.Number, error) {
	var n rrn.Number
	if err := db.QueryRowContext(ctx, `SELECT national_number FROM people WHERE id = ?`, id).Scan(&n); err != nil {
		return rrn.Number{}, err
	}
	logger.InfoContext(ctx, "loaded a person", "number", n)
	return n, nil
}

var _ = loadPersonNumber
