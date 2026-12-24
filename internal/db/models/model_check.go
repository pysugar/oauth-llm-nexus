package models

// ModelCheck is the latest result of testing one capability of a backend model through one client
// protocol.
type ModelCheck struct {
	Provider   string `gorm:"primaryKey;not null" json:"provider"`
	Model      string `gorm:"primaryKey;not null" json:"model"`
	Protocol   string `gorm:"primaryKey;not null" json:"protocol"`
	Capability string `gorm:"primaryKey;not null" json:"capability"`
	OK         bool   `json:"ok"`
	Status     int    `json:"status"`
	Error      string `json:"error,omitempty"`
	Converted  int    `json:"converted,omitempty"` // parts translation dropped or rewrote
	DurationMS int64  `json:"duration_ms"`
	RequestID  string `json:"request_id,omitempty"`
	CheckedAt  int64  `json:"checked_at"` // unix ms
}
