package run

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// RunQuota is a widget's daily cap, counted in the transaction that accepts a message.
type RunQuota struct {
	WidgetID uuid.UUID
	Cap      int
}

// ThreadScope says which threads a caller may open.
type ThreadScope struct {
	Kind string
	// WidgetID and Visitor are set for a widget thread only.
	WidgetID uuid.UUID
	Visitor  string
}

// VisitorIdentity names a widget visitor's identity; with Prefix every value starting with Value matches.
type VisitorIdentity struct {
	Kind, Value string
	Prefix      bool
}

// Store persists threads' inboxes, leases, runs, checkpoints and snapshots; every method reads the tenant on ctx.
type Store interface {
	Reader
	Writer
}

// Reader reads runs and the threads a sweep must act on.
type Reader interface {
	Thread(ctx context.Context, threadID uuid.UUID) (*Thread, error)
	// History returns the thread's newest limit consumed messages in order, except run exceptRun's own.
	History(ctx context.Context, threadID, exceptRun uuid.UUID, limit int) ([]Message, error)
	// HistoryFrom returns the thread's consumed messages from its newest user message on, except run exceptRun's own.
	HistoryFrom(ctx context.Context, threadID, exceptRun uuid.UUID) ([]Message, error)
	// RunPublicIDs names runs of the org on ctx by public id in one read; a run that is gone is left out.
	RunPublicIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
	HasPending(ctx context.Context, threadID uuid.UUID) (bool, error)
	// PendingMessages lists speaker's pending messages in a thread after seq afterSeq, in channel order, at most limit.
	PendingMessages(ctx context.Context, threadID, speaker uuid.UUID, afterSeq int64, limit int) ([]Message, error)
	// HoldLease fails with a *LeaseLostError unless token still holds the thread's lease, taking the thread lock in ctx's unit of work.
	HoldLease(ctx context.Context, token string, threadID uuid.UUID) error
	// AnswerMessage consumes pending message msgID into runID, under the thread's lease token.
	AnswerMessage(ctx context.Context, token string, threadID, msgID, runID uuid.UUID) error
	// ThreadByKey loads the thread of agentID that scope's channel calls externalKey; only a widget scope also matches actor.
	ThreadByKey(ctx context.Context, scope ThreadScope, agentID uuid.UUID, externalKey string, actor uuid.UUID) (*Thread, error)
	// VisitorRuns reports whether the identity owns a thread of the widget, and lists its runs there that have not ended.
	VisitorRuns(ctx context.Context, widgetID uuid.UUID, v VisitorIdentity) (known bool, open []uuid.UUID, err error)
	RunByPublicID(ctx context.Context, publicID string) (*Run, error)
	RunByID(ctx context.Context, id uuid.UUID) (*Run, error)
	ThreadMessages(ctx context.Context, threadID uuid.UUID, afterSeq int64, limit int) ([]Message, error)
	// ThreadMessagesBefore returns up to limit of the thread's newest messages before beforeSeq, oldest first.
	ThreadMessagesBefore(ctx context.Context, threadID uuid.UUID, beforeSeq int64, limit int) ([]Message, error)
	ResolveThread(ctx context.Context, publicID string) (Ref, error)
	ResolveRun(ctx context.Context, publicID string) (Ref, error)
	ListThreads(ctx context.Context, projectID uuid.UUID, filter ThreadFilter, after Cursor, limit int) ([]ThreadSummary, error)
	ThreadSummary(ctx context.Context, threadID uuid.UUID) (*ThreadSummary, error)
	// ThreadTotals adds up every run of the thread, each priced as its own row is.
	ThreadTotals(ctx context.Context, threadID uuid.UUID) (Totals, error)
	// LatestRun returns the thread's newest run from the primary, or nil when there is none.
	LatestRun(ctx context.Context, threadID uuid.UUID) (*Run, error)
	ListRuns(ctx context.Context, threadID uuid.UUID, after Cursor, limit int) ([]Run, error)
	ListAgentRuns(ctx context.Context, agentID uuid.UUID, after Cursor, limit int) ([]Run, error)
	EndUserActivity(ctx context.Context, endUserIDs []uuid.UUID) (map[uuid.UUID]EndUserActivity, error)
	EndUserThreads(ctx context.Context, endUserID uuid.UUID) ([]ThreadSummary, error)
	RunByIdempotencyKey(ctx context.Context, threadID uuid.UUID, key string) (*Run, error)
	MessageByExternalID(ctx context.Context, threadID uuid.UUID, externalID string) (*Message, error)
	OpenRun(ctx context.Context, threadID uuid.UUID) (*Run, error)
	StoredResults(ctx context.Context, runID uuid.UUID) ([]StoredResult, error)
	Expired(ctx context.Context, now time.Time) ([]uuid.UUID, error)
	PendingUnleased(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error)
	ReplyTexts(ctx context.Context, connectionID uuid.UUID) (ReplyTexts, error)
}

// Writer writes the inbox and, fenced by the lease token, everything a turn changes.
type Writer interface {
	AppendMessage(ctx context.Context, threadID uuid.UUID, m Message) (seq int64, err error)
	AppendChannelMessage(ctx context.Context, in ChannelMessage) (ChannelAppend, error)
	Claim(ctx context.Context, threadID uuid.UUID, token string, ttl time.Duration) (ClaimResult, error)
	// ClaimAndAppend claims the thread and appends m as pending, after any history, which is stored as consumed.
	ClaimAndAppend(
		ctx context.Context, threadID uuid.UUID, token string, ttl time.Duration, m Message, quota *RunQuota, history ...Message,
	) (ClaimResult, int64, error)
	// UpsertThread returns scope's thread of agentID keyed externalKey, created bound to actor; another actor is a *ThreadActorMismatchError.
	UpsertThread(ctx context.Context, scope ThreadScope, projectID, agentID uuid.UUID, externalKey string, actor uuid.UUID) (*Thread, error)
	Heartbeat(ctx context.Context, threadID uuid.UUID, token string, ttl time.Duration) (cancel bool, err error)
	Release(ctx context.Context, threadID uuid.UUID, token string) error
	StartRun(ctx context.Context, token string, r *Run) ([]Message, error)
	// ResumeApproval moves an awaiting run back to running under token's lease, with the same attempt; it returns the run's messages.
	ResumeApproval(ctx context.Context, token string, r *Run) ([]Message, error)
	PutCheckpoint(ctx context.Context, token string, runID uuid.UUID, toolCallID string, msgs []Message) error
	// SkipPending consumes the thread's pending messages as stale, under the thread's lease token, so no run takes them.
	SkipPending(ctx context.Context, token string, threadID uuid.UUID) error
	// SetTakenMessageBody rewrites a message runID took and adds to its transcription seconds, under token's lease, in one transaction.
	SetTakenMessageBody(ctx context.Context, token string, runID, messageID uuid.UUID, body json.RawMessage, seconds int64) error
	Settle(ctx context.Context, token string, r *Run, u Usage, final []Message) error
	RequestCancel(ctx context.Context, threadID, runID uuid.UUID) error
	Reclaim(ctx context.Context, threadID uuid.UUID) (bool, error)
	// ForgetEndUser deletes the threads endUserID owns, blanks their messages elsewhere and returns every thread it touched.
	ForgetEndUser(ctx context.Context, endUserID uuid.UUID) ([]uuid.UUID, error)
}
