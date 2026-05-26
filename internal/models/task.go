package models

import "time"

type TaskStatus string

const (
	TaskPending   TaskStatus = "pending"
	TaskRunning   TaskStatus = "running"
	TaskCompleted TaskStatus = "completed"
	TaskFailed    TaskStatus = "failed"
)

type IndexTask struct {
	ID        string     `gorm:"primaryKey" json:"id"`
	RepoID    string     `gorm:"index;not null" json:"repo_id"`
	Status    TaskStatus `gorm:"default:'pending'" json:"status"`
	Progress  int        `json:"progress"`
	Error     string     `json:"error,omitempty"`
	StartedAt *time.Time `json:"started_at"`
	EndAt     *time.Time `json:"end_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}