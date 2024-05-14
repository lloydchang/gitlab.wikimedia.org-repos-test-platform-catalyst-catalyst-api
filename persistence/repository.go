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
	// unscoped queries include soft-deleted entries
	res := rep.Unscoped().First(&env, id)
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

// DeleteEnv soft-delete when model has gorm.DeleteAt field
func (rep *Repository) DeleteEnv(env *model.Environment) error {
	env.Status = model.EnvDeleted
	err := rep.SaveEnv(env)
	if err != nil {
		return err
	}
	res := rep.Delete(env)
	if res.Error != nil {
		return res.Error
	}
	return nil
}
