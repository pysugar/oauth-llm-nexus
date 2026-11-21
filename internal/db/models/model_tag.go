package models

// ModelTag belongs to the exact backend model, independently of catalog refreshes and aliases.
type ModelTag struct {
	ProviderID string `gorm:"primaryKey;not null"`
	ModelID    string `gorm:"primaryKey;not null"`
	Tag        string `gorm:"primaryKey;not null"`
}
