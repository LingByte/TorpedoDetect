// Copyright (c) 2026 lingbyte. All rights reserved.

package scheduler

import (
	"fmt"
	"time"

	"github.com/LingByte/TorpedoDetect/pkg/common/cron"
)

func normalizeSpec(s *Spec) error {
	if s == nil {
		return ErrInvalidSpec
	}
	if s.Kind == "" {
		return fmt.Errorf("%w: empty kind", ErrInvalidSpec)
	}
	if s.Miss == "" {
		s.Miss = MissSkip
	}
	switch s.Kind {
	case KindCron:
		if s.Expr == "" {
			return fmt.Errorf("%w: cron expr required", ErrInvalidSpec)
		}
		if _, err := cron.Parse(s.Expr); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalidSpec, err)
		}
	case KindInterval:
		if s.Every <= 0 {
			return fmt.Errorf("%w: every must be > 0", ErrInvalidSpec)
		}
	case KindAt:
		if s.At.IsZero() {
			return fmt.Errorf("%w: at time required", ErrInvalidSpec)
		}
		if s.MaxRuns == 0 {
			s.MaxRuns = 1
		}
	case KindOnce:
		if s.MaxRuns == 0 {
			s.MaxRuns = 1
		}
	default:
		return fmt.Errorf("%w: unknown kind %q", ErrInvalidSpec, s.Kind)
	}
	return nil
}

// nextAfter returns the next fire time strictly after `from`.
func nextAfter(s Spec, from time.Time) (time.Time, error) {
	if from.IsZero() {
		from = time.Now()
	}
	switch s.Kind {
	case KindCron:
		expr, err := cron.Parse(s.Expr)
		if err != nil {
			return time.Time{}, err
		}
		return expr.Next(from)
	case KindInterval:
		return from.Add(s.Every), nil
	case KindAt:
		if !s.At.After(from) {
			return time.Time{}, nil // overdue / done
		}
		return s.At, nil
	case KindOnce:
		return from, nil // ASAP
	default:
		return time.Time{}, ErrInvalidSpec
	}
}

func exhausted(e *Entry) bool {
	if e.MaxRuns > 0 && e.RunCount >= e.MaxRuns {
		return true
	}
	return false
}
