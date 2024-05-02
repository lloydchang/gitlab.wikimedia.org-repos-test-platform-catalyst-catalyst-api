package model

import (
	"encoding/json"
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
	ID             uint            `json:"id" gorm:"primarykey"`
	Name           string          `json:"name" binding:"required" gorm:"unique" gorm:"type:varchar(80)"`
	ChartName      string          `json:"chartName" binding:"required,knownchart" gorm:"type:varchar(80)"`
	Status         string          `json:"status" gorm:"type:varchar(20)"`
	CreatedAt      time.Time       `json:"createdAt"` // UTC
	Values         json.RawMessage `json:"values" binding:"required,validvalues"`
	ValuesAsObject Object          `json:"-" gorm:"-"`
}

func (env Environment) IsDeleted() bool {
	return env.Status == EnvDeleted
}
