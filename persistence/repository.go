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
    err := repo.AutoMigrate(
        &model.Environment{},
        &model.EnvValues{},
        &model.MediawikiCore{},
    )
    if err != nil {
        return nil, err
    }
    return &repo, nil
}

// Save Upsert-type function
func (rep *Repository) Save(env *model.Environment) error {
    res := rep.Omit("IngressUrls").Save(env)
    if res.Error != nil {
        return res.Error
    }

    // For now, the only ingress URL is the one for MediaWiki
    ingressUrls := []string{env.Values.MediawikiCore.Ingress}
    res = rep.Model(env).Update("IngressUrls", ingressUrls)
    if res.Error != nil {
        return res.Error
    }

    return nil
}
