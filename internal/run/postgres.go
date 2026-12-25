package run

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/schema/entity"
)

type postgresStore struct {
	pool          db.Pool
	maxPerProject int
	maxAge        time.Duration
	threads       *entity.Threads
	runs          *entity.Runs
	messages      *entity.Messages
	conns         *entity.ChannelConnections
	identities    *entity.EndUserIdentities
	approvals     *entity.Approvals
	resolveThread string
	resolveRun    string
	daily         *entity.WidgetDailyRuns
	busyRefused   metric.Int64Counter
	capRefused    metric.Int64Counter
	pruned        metric.Int64Counter
	tables        *strings.Replacer
}

var _ Windows = (*postgresStore)(nil)

// NewStore builds the Postgres store over pool.
func NewStore(pool db.Pool, schema, tablePrefix string) *postgresStore {
	if schema == "" {
		schema = "public"
	}
	return &postgresStore{
		pool:          pool,
		maxPerProject: DefaultMaxConcurrentPerProject,
		maxAge:        DefaultMaxMessageAge,
		threads:       entity.NewThreads(schema, tablePrefix),
		runs:          entity.NewRuns(schema, tablePrefix),
		messages:      entity.NewMessages(schema, tablePrefix),
		conns:         entity.NewChannelConnections(schema, tablePrefix),
		identities:    entity.NewEndUserIdentities(schema, tablePrefix),
		approvals:     entity.NewApprovals(schema, tablePrefix),
		resolveThread: resolveSQL(schema, tablePrefix, "thread"),
		resolveRun:    resolveSQL(schema, tablePrefix, "run"),
		daily:         entity.NewWidgetDailyRuns(schema, tablePrefix),
		tables: strings.NewReplacer("#threads", schema+"."+tablePrefix+"threads", "#end_users", schema+"."+tablePrefix+"end_users",
			"#identities", schema+"."+tablePrefix+"end_user_identities", "#revoked", schema+"."+tablePrefix+"widget_revoked_visitors"),
	}
}

// WithMaxConcurrentPerProject caps how many threads of one project hold a live lease at once; n below 1 keeps the default.
func (s *postgresStore) WithMaxConcurrentPerProject(n int) *postgresStore {
	if n > 0 {
		s.maxPerProject = n
	}
	return s
}

// WithMeter counts the claims the anonymous sub-cap and the daily cap refuse, and the threads pruned, on m; a nil m counts nothing.
func (s *postgresStore) WithMeter(m metric.Meter) *postgresStore {
	s.busyRefused = newCounter(m, "run.anonymous_busy_refused", "Claims refused by the anonymous sub-cap of the project's concurrency cap.")
	s.capRefused = newCounter(m, "run.daily_cap_refused", "Runs refused by a widget's daily cap.")
	s.pruned = newCounter(m, "run.threads_pruned", "Idle openai and anonymous widget threads deleted.")
	return s
}

// WithMaxMessageAge skips channel messages older than d when a turn takes them; d below 1 keeps the default.
func (s *postgresStore) WithMaxMessageAge(d time.Duration) *postgresStore {
	if d > 0 {
		s.maxAge = d
	}
	return s
}

type runRow struct {
	ID                          uuid.UUID  `alias:"runs.id"`
	PublicID                    string     `alias:"runs.public_id"`
	OrgID                       uuid.UUID  `alias:"runs.org_id"`
	ProjectID                   uuid.UUID  `alias:"runs.project_id"`
	ThreadID                    uuid.UUID  `alias:"runs.thread_id"`
	AgentVersionID              uuid.UUID  `alias:"runs.agent_version_id"`
	Status                      string     `alias:"runs.status"`
	IdempotencyKey              *string    `alias:"runs.idempotency_key"`
	Attempt                     int32      `alias:"runs.attempt"`
	IsGroup                     bool       `alias:"runs.is_group"`
	InputTokens                 int64      `alias:"runs.input_tokens"`
	OutputTokens                int64      `alias:"runs.output_tokens"`
	CacheReadTokens             int64      `alias:"runs.cache_read_tokens"`
	CacheWriteTokens            int64      `alias:"runs.cache_write_tokens"`
	UsageEstimated              bool       `alias:"runs.usage_estimated"`
	PriceInputMicros            *int64     `alias:"runs.price_input_micros"`
	PriceOutputMicros           *int64     `alias:"runs.price_output_micros"`
	PriceCacheReadMicros        *int64     `alias:"runs.price_cache_read_micros"`
	PriceCacheWriteMicros       *int64     `alias:"runs.price_cache_write_micros"`
	EmbeddingTokens             int64      `alias:"runs.embedding_tokens"`
	PriceEmbeddingMicros        *int64     `alias:"runs.embedding_price_input_micros"`
	HelperInputTokens           int64      `alias:"runs.helper_input_tokens"`
	HelperOutputTokens          int64      `alias:"runs.helper_output_tokens"`
	HelperCacheReadTokens       int64      `alias:"runs.helper_cache_read_tokens"`
	HelperCacheWriteTokens      int64      `alias:"runs.helper_cache_write_tokens"`
	HelperPriceInputMicros      *int64     `alias:"runs.helper_price_input_micros"`
	HelperPriceOutputMicros     *int64     `alias:"runs.helper_price_output_micros"`
	HelperPriceCacheReadMicros  *int64     `alias:"runs.helper_price_cache_read_micros"`
	HelperPriceCacheWriteMicros *int64     `alias:"runs.helper_price_cache_write_micros"`
	TranscriptionSeconds        int64      `alias:"runs.transcription_seconds"`
	WebSearchCalls              int64      `alias:"runs.web_search_calls"`
	TranscriptionPriceMicros    *int64     `alias:"runs.transcription_price_micros"`
	WebSearchPriceMicros        *int64     `alias:"runs.web_search_price_micros"`
	RetrieveCalls               int32      `alias:"runs.knowledge_retrieve_calls"`
	RetrieveMs                  int64      `alias:"runs.knowledge_retrieve_ms"`
	Passages                    int32      `alias:"runs.knowledge_passages"`
	ErrorCode                   *string    `alias:"runs.error_code"`
	NoReplyReason               *string    `alias:"runs.no_reply_reason"`
	StartedAt                   time.Time  `alias:"runs.started_at"`
	EndedAt                     *time.Time `alias:"runs.ended_at"`
	UpdatedAt                   time.Time  `alias:"runs.updated_at"`
}

func (r *runRow) toRun() *Run {
	out := &Run{
		ID: r.ID, PublicID: r.PublicID, OrgID: r.OrgID, ProjectID: r.ProjectID, ThreadID: r.ThreadID,
		AgentVersionID: r.AgentVersionID, Status: Status(r.Status), Attempt: r.Attempt, Group: r.IsGroup,
		Usage: Usage{
			InputTokens: r.InputTokens, OutputTokens: r.OutputTokens, CacheReadTokens: r.CacheReadTokens,
			CacheWriteTokens: r.CacheWriteTokens, EmbeddingTokens: r.EmbeddingTokens, Estimated: r.UsageEstimated,
			HelperInputTokens: r.HelperInputTokens, HelperOutputTokens: r.HelperOutputTokens,
			HelperCacheReadTokens: r.HelperCacheReadTokens, HelperCacheWriteTokens: r.HelperCacheWriteTokens,
			TranscriptionSeconds: r.TranscriptionSeconds, WebSearchCalls: r.WebSearchCalls,
		},
		KnowledgeRetrieveCalls: r.RetrieveCalls, KnowledgeRetrieveMs: r.RetrieveMs, KnowledgePassages: r.Passages,
		StartedAt: r.StartedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
	}
	if r.IdempotencyKey != nil {
		out.IdempotencyKey = *r.IdempotencyKey
	}
	if r.ErrorCode != nil {
		out.ErrorCode = *r.ErrorCode
	}
	if r.NoReplyReason != nil {
		out.NoReplyReason = *r.NoReplyReason
	}
	if r.EndedAt != nil {
		out.EndedAt = new(r.EndedAt.UTC())
	}
	if r.PriceInputMicros != nil || r.PriceOutputMicros != nil || r.PriceCacheReadMicros != nil || r.PriceCacheWriteMicros != nil ||
		r.PriceEmbeddingMicros != nil || r.HelperPriceInputMicros != nil || r.HelperPriceOutputMicros != nil ||
		r.HelperPriceCacheReadMicros != nil || r.HelperPriceCacheWriteMicros != nil || r.TranscriptionPriceMicros != nil ||
		r.WebSearchPriceMicros != nil {
		out.Prices = &Prices{
			Input: r.PriceInputMicros, Output: r.PriceOutputMicros,
			CacheRead: r.PriceCacheReadMicros, CacheWrite: r.PriceCacheWriteMicros, Embedding: r.PriceEmbeddingMicros,
			HelperInput: r.HelperPriceInputMicros, HelperOutput: r.HelperPriceOutputMicros,
			HelperCacheRead: r.HelperPriceCacheReadMicros, HelperCacheWrite: r.HelperPriceCacheWriteMicros,
			Transcription: r.TranscriptionPriceMicros, WebSearch: r.WebSearchPriceMicros,
		}
	}
	return out
}

type messageRow struct {
	ID                uuid.UUID  `alias:"messages.id"`
	OrgID             uuid.UUID  `alias:"messages.org_id"`
	ProjectID         uuid.UUID  `alias:"messages.project_id"`
	ThreadID          uuid.UUID  `alias:"messages.thread_id"`
	Seq               int64      `alias:"messages.seq"`
	Role              string     `alias:"messages.role"`
	Body              string     `alias:"messages.body"`
	SpeakerID         *uuid.UUID `alias:"messages.speaker_id"`
	Status            string     `alias:"messages.status"`
	ExternalMessageID *string    `alias:"messages.external_message_id"`
	RunID             *uuid.UUID `alias:"messages.run_id"`
	ToolCallID        *string    `alias:"messages.tool_call_id"`
	CreatedAt         time.Time  `alias:"messages.created_at"`
	RequestHash       []byte     `alias:"messages.request_hash"`
	ChannelTime       *time.Time `alias:"messages.channel_time"`
	SkipReason        *string    `alias:"messages.skip_reason"`
	DeletedAt         *time.Time `alias:"messages.deleted_at"`
}

func (r *messageRow) toMessage() Message {
	m := Message{
		ID: r.ID, OrgID: r.OrgID, ProjectID: r.ProjectID, ThreadID: r.ThreadID, Seq: r.Seq, Role: Role(r.Role),
		Body: json.RawMessage(r.Body), SpeakerID: r.SpeakerID, Status: MessageStatus(r.Status), RunID: r.RunID,
		CreatedAt: r.CreatedAt.UTC(), RequestHash: r.RequestHash, Deleted: r.DeletedAt != nil,
	}
	if r.ExternalMessageID != nil {
		m.ExternalMessageID = *r.ExternalMessageID
	}
	if r.ToolCallID != nil {
		m.ToolCallID = *r.ToolCallID
	}
	if r.ChannelTime != nil {
		at := r.ChannelTime.UTC()
		m.ChannelTime = &at
	}
	if r.SkipReason != nil {
		m.SkipReason = *r.SkipReason
	}
	return m
}

func toMessages(rows []messageRow) []Message {
	out := make([]Message, len(rows))
	for i := range rows {
		out[i] = rows[i].toMessage()
	}
	return out
}

func orNull[T any](v *T, expr func(T) postgres.Expression) postgres.Expression {
	if v == nil {
		return postgres.NULL
	}
	return expr(*v)
}

func textOrNull(s string) postgres.Expression {
	if s == "" {
		return postgres.NULL
	}
	return postgres.String(s)
}

func jsonb(body json.RawMessage) postgres.Expression {
	return postgres.CAST(postgres.String(string(body))).AS("jsonb")
}

func resolveSQL(schema, tablePrefix, what string) string {
	return `SELECT x.id AS "ref.id", x.org_id AS "ref.org_id", x.project_id AS "ref.project_id", x.agent_id AS "ref.agent_id" FROM ` +
		schema + "." + tablePrefix + "resolve_" + what + "_by_public_id(#publicID) x"
}
