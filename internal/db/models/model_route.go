package models

import (
	"time"
)

// ModelRoute binds a client model to a candidate identified by its provider and upstream model.
// - ClientModel: The model name from client request (e.g., "gpt-4", "claude-3-sonnet")
// - TargetProvider: The registered API provider ID
// - TargetModel: The actual model name on the backend (e.g., "gemini-3-pro-high")
type ModelRoute struct {
	Role            string    `gorm:"type:text;not null;default:member" json:"-"`
	ID              uint      `gorm:"primaryKey" json:"id"`
	ClientModel     string    `gorm:"uniqueIndex:idx_model_route_target;not null" json:"client_model"`    // e.g., "gpt-4"
	TargetProvider  string    `gorm:"uniqueIndex:idx_model_route_target;not null" json:"target_provider"` // e.g., "gemini"
	TargetModel     string    `gorm:"uniqueIndex:idx_model_route_target;not null" json:"target_model"`    // e.g., "gemini-3-pro-high"
	Priority        int       `gorm:"default:0" json:"priority"`                                          // Lower value means higher priority
	IsActive        bool      `gorm:"default:true" json:"is_active"`
	ReasoningEffort string    `gorm:"not null;default:''" json:"-"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}
