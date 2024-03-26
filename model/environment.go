package model

import (
    "time"
)

//TODO: If our models become sufficiently complex, we should consider separating REST from persistence

const (
    EnvStarting = "starting"
    EnvRunning  = "running"
    EnvFailed   = "failed"
    EnvDeleted  = "deleted"
)

type Environment struct {
    ID        int64     `json:"id" gorm:"primarykey"`
    Name      string    `json:"name" binding:"required" gorm:"unique"`
    Status    string    `json:"status"`
    CreatedAt time.Time `json:"created_at"` // UTC
}
