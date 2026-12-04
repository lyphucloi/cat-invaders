package session

import (
	"errors"
	"time"
)

var (
	ErrNotFound          = errors.New("session not found")
	ErrInvalidPlayerID   = errors.New("invalid player ID")
	ErrInvalidSessionID  = errors.New("invalid session ID")
	ErrInvalidTransition = errors.New("invalid session status transition")
	ErrAlreadyCancelled  = errors.New("session already cancelled")
)

type ID string

type PlayerID string

type Status string

const (
	StatusQueued     Status = "QUEUED"
	StatusAllocating Status = "ALLOCATING"
	StatusReady      Status = "READY"
	StatusRunning    Status = "RUNNING"
	StatusCompleted  Status = "COMPLETED"
	StatusFailed     Status = "FAILED"
	StatusCancelled  Status = "CANCELLED"
)

type Session struct {
	ID        ID        `json:"id"`
	PlayerID  PlayerID  `json:"player_id"`
	Status    Status    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
