// Copyright (c) 2026 lingbyte. All rights reserved.

package workpool

import (
	"context"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type dbTaskLogger struct {
	ctx   context.Context
	db    *gorm.DB
	jobID string
}

func newDBTaskLogger(ctx context.Context, db *gorm.DB, jobID string) TaskLogger {
	return &dbTaskLogger{ctx: ctx, db: db, jobID: jobID}
}

func (l *dbTaskLogger) Info(msg string, kv ...string)  { l.write(LogInfo, msg, kv...) }
func (l *dbTaskLogger) Warn(msg string, kv ...string)  { l.write(LogWarn, msg, kv...) }
func (l *dbTaskLogger) Error(msg string, kv ...string) { l.write(LogError, msg, kv...) }
func (l *dbTaskLogger) Debug(msg string, kv ...string) { l.write(LogDebug, msg, kv...) }

func (l *dbTaskLogger) write(level LogLevel, msg string, kv ...string) {
	fields := map[string]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		fields[kv[i]] = kv[i+1]
	}
	_ = appendLogDB(l.db, TaskLog{
		ID:      uuid.NewString(),
		JobID:   l.jobID,
		Level:   level,
		Message: msg,
		Fields:  fields,
		At:      time.Now(),
	})
}
