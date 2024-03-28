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
    ID          uint      `json:"id" gorm:"primarykey"`
    Name        string    `json:"name" binding:"required" gorm:"unique" gorm:"type:varchar(80)"`
    Status      string    `json:"status" gorm:"type:varchar(20)"`
    CreatedAt   time.Time `json:"created_at"` // UTC
    IngressUrls []string  `json:"ingressUrls" gorm:"type:varchar(500)"`
    Values      EnvValues `json:"values" binding:"required"`
}

type EnvValues struct {
    ID            uint          `json:"-" gorm:"primarykey"`
    MediawikiCore MediawikiCore `json:"mediawikiCore" binding:"required"`
    EnvironmentID uint          `json:"-"` // GORM's FK
}

type MediawikiCore struct {
    ID          uint   `json:"-" gorm:"primarykey"`
    Ingress     string `json:"ingress" binding:"required" gorm:"type:varchar(50)"`
    EnvValuesID uint   `json:"-"` // GORM's FK
}
