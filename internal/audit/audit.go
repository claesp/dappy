package audit

import (
	"context"
	"time"
)

type Event struct {
	ID, Actor, Action, TargetType, TargetID, TargetName, Result, Detail string
	CreatedAt                                                           time.Time
}

type Repository interface {
	Record(context.Context, Event) error
	Events(context.Context, int, int) ([]Event, int, error)
}
