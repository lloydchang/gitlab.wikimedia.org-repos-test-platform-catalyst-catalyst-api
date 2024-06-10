package model

import (
	"encoding/json"
	"time"

	"gorm.io/gorm"
)

const (
	EnvStarting = "starting"
	EnvRunning  = "running"
	EnvFailed   = "failed"
	EnvDeleted  = "deleted"
)

type Environment struct {
	BaseEnvironment
	ValuesAsObject Object `json:"-" gorm:"-"`
}

type BaseEnvironment struct {
	ID          uint            `json:"id" gorm:"primarykey"`
	Owner       Token           `gorm:"foreignkey:OwnerId"`
	OwnerId     uint            `json:"ownerId"`
	Name        string          `json:"name" binding:"required" gorm:"uniqueIndex:name_deletedAt" gorm:"type:varchar(80)"`
	ChartName   string          `json:"chartName" binding:"required,knownchart" gorm:"type:varchar(80)"`
	Status      string          `json:"status" gorm:"type:varchar(20)"`
	ReleaseName string          `json:"releaseName" gorm:"type:varchar(80)"`
	CreatedAt   time.Time       `json:"createdAt"` // UTC
	DeletedAt   gorm.DeletedAt  `json:"deletedAt" gorm:"uniqueIndex:name_deletedAt;default:'0000-00-00';not null"`
	Values      json.RawMessage `json:"values" binding:"required,validvalues"`
}

func (env *Environment) Persistable() {}

func (env *Environment) IsDeleted() bool {
	return env.Status == EnvDeleted
}

func (env *Environment) UnmarshalJSON(data []byte) error {
	baseEnv := BaseEnvironment{}
	if err := json.Unmarshal(data, &baseEnv); err != nil {
		return err
	}
	newEnv := Environment{
		BaseEnvironment: baseEnv,
		ValuesAsObject:  AsObject(baseEnv.Values),
	}

	*env = newEnv
	return newEnv.ValuesAsObject.Err
}
