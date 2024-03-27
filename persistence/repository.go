package persistence

import (
	"gitlab.wikimedia.org/repos/qte/catalyst/catalyst-api/model"
	"gorm.io/gorm"
)

type Repository struct {
	*gorm.DB
}

func NewRepository(db *gorm.DB) (*Repository, error) {
	repo := Repository{db}
	// Create/migrate DB tables
	err := repo.AutoMigrate(&model.Environment{})
	if err != nil {
		return nil, err
	}
	return &repo, nil
}

func (rep *Repository) CreateEnv(env *model.Environment) error {
	res := rep.Create(env)
	if res.Error != nil {
		return res.Error
	}
	return nil
}

func (rep *Repository) UpdateEnv(env *model.Environment) error {
	res := rep.Updates(env)
	if res.Error != nil {
		return res.Error
	}
	return nil
}

func (rep *Repository) GetEnvs(env *[]model.Environment) error {
	res := rep.Find(env)
	if res.Error != nil {
		return res.Error
	}
	return nil
}
