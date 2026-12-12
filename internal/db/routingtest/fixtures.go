// Package routingtest seeds routing fixtures without replacing existing row IDs.
package routingtest

import (
	"github.com/pysugar/oauth-llm-nexus/internal/db"
	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func Member(g *gorm.DB, row *models.ModelRoute) error {
	row.TargetProvider = db.NormalizeProvider(row.TargetProvider)
	if err := g.Create(row).Error; err != nil {
		return err
	}
	db.NotifyRoutesChanged(g)
	return nil
}
func Policy(g *gorm.DB, name, strategy string) error {
	row := models.ModelPolicy{ClientModel: name, Strategy: strategy}
	if err := g.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "client_model"}}, DoUpdates: clause.AssignmentColumns([]string{"strategy"})}).Create(&row).Error; err != nil {
		return err
	}
	db.NotifyRoutesChanged(g)
	return nil
}
