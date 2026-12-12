package db

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/pysugar/oauth-llm-nexus/internal/db/models"
	"gorm.io/gorm"
)

var ErrRoutingRevision = errors.New("routing document has changed")

// Hash only persisted semantics. Generated row IDs and timestamps must not
// change a revision when an identical document is saved again.
func RoutingRevision(tx *gorm.DB, name string) (string, error) {
	var policies []models.ModelPolicy
	if err := tx.Where("client_model = ?", name).Find(&policies).Error; err != nil {
		return "", err
	}
	var rows []models.ModelRoute
	if err := tx.Where("client_model = ?", name).Order("role, priority, CASE WHEN role = 'member' THEN id END, target_provider, target_model").Find(&rows).Error; err != nil {
		return "", err
	}
	type binding struct {
		Role, Provider, Model, Effort string
		Priority                      int
		Active                        bool
	}
	doc := struct {
		Strategy  string
		Discovery *string
		Bindings  []binding
	}{}
	if len(policies) > 0 {
		doc.Strategy = policies[0].Strategy
		doc.Discovery = policies[0].Discovery
	}
	for _, r := range rows {
		doc.Bindings = append(doc.Bindings, binding{r.Role, NormalizeProvider(r.TargetProvider), r.TargetModel, r.ReasoningEffort, r.Priority, r.IsActive})
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:8]), nil
}

// ReplaceRoutingName treats a nil document as a delete.
func ReplaceRoutingName(database *gorm.DB, name, match string, doc *ModelRouting) error {
	err := database.Transaction(func(tx *gorm.DB) error {
		// Acquire SQLite's writer reservation before checking the precondition.
		if err := tx.Exec("UPDATE model_policies SET strategy = strategy WHERE 0").Error; err != nil {
			return err
		}
		rev, err := RoutingRevision(tx, name)
		if err != nil {
			return err
		}
		if match != rev {
			return ErrRoutingRevision
		}
		if err := tx.Where("client_model = ?", name).Delete(&models.ModelRoute{}).Error; err != nil {
			return err
		}
		if err := tx.Where("client_model = ?", name).Delete(&models.ModelPolicy{}).Error; err != nil {
			return err
		}
		if doc == nil {
			return nil
		}
		if err := tx.Create(&models.ModelPolicy{ClientModel: name, Strategy: doc.Strategy, Discovery: doc.Discovery}).Error; err != nil {
			return err
		}
		rows := make([]models.ModelRoute, 0, len(doc.Members)+len(doc.Excludes))
		for i, m := range doc.Members {
			rows = append(rows, models.ModelRoute{ClientModel: name, Role: "member", TargetProvider: m.TargetProvider, TargetModel: m.TargetModel, ReasoningEffort: m.ReasoningEffort, Priority: i, IsActive: true})
		}
		for id := range doc.Excludes {
			rows = append(rows, models.ModelRoute{ClientModel: name, TargetProvider: id, Role: "exclude", IsActive: true})
		}
		if len(rows) == 0 {
			return nil
		}
		return tx.CreateInBatches(&rows, 100).Error
	})
	if err == nil {
		NotifyRoutesChanged(database)
	}
	return err
}
