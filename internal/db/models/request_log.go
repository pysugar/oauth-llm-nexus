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

	// UpstreamBody is what the last attempt sent, empty when that was RequestBody itself.
	UpstreamBody string       `gorm:"type:text" json:"upstream_body,omitempty"`
	Conversion   []Conversion `gorm:"serializer:json;type:text" json:"conversion,omitempty"`
	Routing      *RouteTrace  `gorm:"serializer:json;type:text" json:"routing,omitempty"`

	UpstreamTimings   []UpstreamTiming `gorm:"serializer:json;type:text" json:"upstream_timings,omitempty"`
	RouteUS           *int64           `gorm:"column:route_us" json:"route_us,omitempty"`
	CatalogWaitMS     *int64           `json:"catalog_wait_ms,omitempty"`
	CatalogWaitReason string           `json:"catalog_wait_reason,omitempty"`
}

// Conversion is one part of the request the last attempt dropped or rewrote, or a setting the
// gateway added to it.
type Conversion struct {
	Field  string `json:"field"`
	Action string `json:"action"`
	Reason string `json:"reason"`
	Value  string `json:"value,omitempty"`
}

// RouteTrace is how the model name was resolved.
type RouteTrace struct {
	Strategy   string        `json:"strategy,omitempty"`
	Candidates []RouteTarget `json:"candidates,omitempty"` // in the order they are tried
	Skipped    []RouteTarget `json:"skipped,omitempty"`
}

// RouteTarget is one backend of a RouteTrace. Reason says why it was skipped or moved back.
type RouteTarget struct {
	Provider string `json:"provider"`
	Model    string `json:"model,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// UpstreamTiming describes one upstream HTTP attempt, or a candidate that was passed over without
// one (Skipped). A nil measurement means the phase was not observed.
type UpstreamTiming struct {
	Provider       string `json:"provider"`
	Model          string `json:"model,omitempty"`
	Proto          string `json:"proto,omitempty"`
	Key            string `json:"key,omitempty"` // the end of the upstream key
	Code           string `json:"code,omitempty"`
	Error          string `json:"error,omitempty"`
	Skipped        bool   `json:"skipped,omitempty"`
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
