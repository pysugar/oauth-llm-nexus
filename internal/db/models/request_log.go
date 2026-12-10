package models

// RequestLog stores API request/response logs for monitoring
type RequestLog struct {
	ID           string `gorm:"primaryKey" json:"id"`
	Timestamp    int64  `gorm:"index" json:"timestamp"`
	Method       string `json:"method"`
	URL          string `json:"url"`
	Status       int    `json:"status"`
	Duration     int64  `json:"duration"` // milliseconds
	Provider     string `gorm:"index" json:"provider,omitempty"`
	Model        string `gorm:"index" json:"model,omitempty"`
	MappedModel  string `json:"mapped_model,omitempty"`
	AccountEmail string `json:"account_email,omitempty"`
	CallerName   string `json:"caller_name,omitempty"`
	CallerID     uint   `json:"caller_id,omitempty"`
	PeerIP       string `json:"peer_ip,omitempty"`
	UserAgent    string `json:"user_agent,omitempty"`
	Error        string `json:"error,omitempty"`
	RequestBody  string `gorm:"type:text" json:"request_body,omitempty"`
	ResponseBody string `gorm:"type:text" json:"response_body,omitempty"`
	InputTokens  int    `json:"input_tokens,omitempty"`
	OutputTokens int    `json:"output_tokens,omitempty"`

	UpstreamTimings   []UpstreamTiming `gorm:"serializer:json;type:text" json:"upstream_timings,omitempty"`
	RouteMS           *int64           `json:"route_ms,omitempty"`
	RouteUS           *int64           `gorm:"column:route_us" json:"route_us,omitempty"`
	CatalogWaitMS     *int64           `json:"catalog_wait_ms,omitempty"`
	CatalogWaitReason string           `json:"catalog_wait_reason,omitempty"`
}

// UpstreamTiming describes one upstream HTTP attempt. A nil measurement means the phase was not observed.
type UpstreamTiming struct {
	Provider       string `json:"provider"`
	Status         int    `json:"status,omitempty"`
	Reused         *bool  `json:"reused,omitempty"`
	ConnectionMS   *int64 `json:"connection_ms,omitempty"`
	TCPMS          *int64 `json:"tcp_ms,omitempty"`
	TLSMS          *int64 `json:"tls_ms,omitempty"`
	FirstByteMS    *int64 `json:"first_byte_ms,omitempty"`
	ResponseBodyMS *int64 `json:"response_body_ms,omitempty"`
	BodyFullyRead  *bool  `json:"body_fully_read,omitempty"`
	TotalMS        int64  `json:"total_ms"`
	CancelStage    string `json:"cancel_stage,omitempty"`
}

// RequestStats holds aggregated statistics for request logs
type RequestStats struct {
	TotalRequests int64 `json:"total_requests"`
	SuccessCount  int64 `json:"success_count"`
	ErrorCount    int64 `json:"error_count"`
}
