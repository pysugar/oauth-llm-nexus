package models

// UsageRecord is one gateway call in the persisted usage ledger. Priced embeddings retain
// their input cost. NULL rows are priced at read time.
type UsageRecord struct {
	ID            uint     `gorm:"primaryKey" json:"id"`
	RequestID     string   `gorm:"index" json:"request_id,omitempty"`                    // also the call's RequestLog.ID
	TS            int64    `gorm:"index;index:idx_usage_ts_caller,priority:1" json:"ts"` // unix ms
	CallerID      uint     `json:"caller_id,omitempty"`
	CallerName    string   `gorm:"index:idx_usage_ts_caller,priority:2" json:"caller,omitempty"`
	Provider      string   `gorm:"index" json:"provider"`
	KeyFP         string   `json:"key_fp,omitempty"`
	ClientModel   string   `json:"client_model"`
	UpstreamModel string   `json:"upstream_model,omitempty"`
	Proto         string   `json:"proto,omitempty"`
	Kind          string   `json:"kind,omitempty"` // chat, embeddings, rerank, gemini_action, proxy
	Route         string   `json:"route,omitempty"`
	CostUSD       *float64 `gorm:"column:cost_usd" json:"cost_usd,omitempty"`
	InputTokens   int      `json:"input_tokens"`
	OutputTokens  int      `json:"output_tokens"`
	CacheRead     int      `json:"cache_read"`
	CacheWrite    int      `json:"cache_write"`
	Reasoning     int      `json:"reasoning"`
	LatencyMS     int64    `json:"latency_ms"`
	TTFTMS        int64    `json:"ttft_ms,omitempty"`
	Status        int      `json:"status"`
	Error         string   `json:"error,omitempty"`
	SessionID     string   `json:"session_id,omitempty"`
	Attempts      int      `json:"attempts,omitempty"`                           // upstream calls made
	Converted     int      `json:"converted,omitempty"`                          // parts translation dropped or rewrote
	Test          bool     `gorm:"not null;default:false" json:"test,omitempty"` // from the test console, or marked X-Nexus-Test
}
