package db

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// gormLogger writes GORM's messages through the zerolog logger on the context,
// so every line carries the request fields the caller put there. Statements are
// logged at debug with placeholders (ParamsFilter), never values.
type gormLogger struct{}

func newGormLogger() gormlogger.Interface { return gormLogger{} }

func (l gormLogger) LogMode(gormlogger.LogLevel) gormlogger.Interface { return l }

func (gormLogger) Info(ctx context.Context, msg string, args ...any) {
	logger := log.FromCtx(ctx)
	logger.Info().Str("component", "gorm").Msgf(msg, args...)
}

func (gormLogger) Warn(ctx context.Context, msg string, args ...any) {
	logger := log.FromCtx(ctx)
	logger.Warn().Str("component", "gorm").Msgf(msg, args...)
}

func (gormLogger) Error(ctx context.Context, msg string, args ...any) {
	logger := log.FromCtx(ctx)
	logger.Error().Str("component", "gorm").Msgf(msg, args...)
}

// ParamsFilter drops the bound values, so GORM explains the statement with $n
// placeholders: values can be secrets or personal data and never reach a log.
func (gormLogger) ParamsFilter(_ context.Context, sql string, _ ...any) (string, []any) {
	return sql, nil
}

func (gormLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	logger := log.FromCtx(ctx)
	ev := logger.Debug()
	msg := "sql"
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		ev = logger.Error().Err(err)
		msg = "sql failed"
	}
	if !ev.Enabled() {
		return
	}
	stmt, rows := fc()
	ev.Str("component", "gorm").
		Dur("elapsed", time.Since(begin)).
		Int64("rows", rows).
		Str("sql", stmt).
		Msg(msg)
}
