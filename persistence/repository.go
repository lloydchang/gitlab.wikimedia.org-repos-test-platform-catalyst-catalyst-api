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

// SaveEnv Upsert-type function
func (rep *Repository) SaveEnv(env *model.Environment) error {
	res := rep.Save(env)
	if res.Error != nil {
		return res.Error
	}
	return nil
}

func (rep *Repository) GetEnv(id int64) (*model.Environment, error) {
	var env model.Environment
	// res := rep.Not("status = ?", "deleted").First(&env, id)
	res := rep.Limit(1).Find(&env, id)
	if res.Error != nil {
		return nil, res.Error
	}
	return &env, nil
}

func (rep *Repository) GetEnvs() (*[]model.Environment, error) {
	var env []model.Environment
	res := rep.Not("status = ?", "deleted").Find(&env)
	if res.Error != nil {
		return nil, res.Error
	}
	return &env, nil
}

func (rep *Repository) DeleteEnv(env *model.Environment, id int64) error {
	env.Status = model.EnvDeleted
	return rep.SaveEnv(env)
}
