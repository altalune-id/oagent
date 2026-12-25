package fakes

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/run"
)

// RunThread is a thread as the fake run store keeps it.
type RunThread struct {
	OrgID, ProjectID uuid.UUID
	LeaseOwner       string
	LeaseUntil       time.Time
	CancelRequested  bool
	NextSeq          int64
}

// RunStore is an in-memory run.Store, safe for concurrent use; Err fails every call and Now defaults to time.Now.
type RunStore struct {
	Err      error
	Now      func() time.Time
	mu       sync.Mutex
	Threads  map[uuid.UUID]*RunThread
	Runs     map[uuid.UUID]*run.Run
	Messages []run.Message
	// Agents holds each thread's agent, for Thread.
	Agents map[uuid.UUID]uuid.UUID
	// PublicIDs holds each thread's public id, for Thread.
	PublicIDs map[uuid.UUID]string
	// CheckpointErr and SettleErr fail only those calls.
	CheckpointErr, SettleErr error
	// ResumeGone makes a resume find its run no longer interrupted.
	ResumeGone bool
	// LeaseStolen makes every lease check fail, as if another claim took the thread.
	LeaseStolen bool
	// ClaimRefused makes every Claim lose, as a project at its concurrency cap does.
	ClaimRefused bool
	// DailyCapped makes every ClaimAndAppend find the daily cap used up.
	DailyCapped bool
	// Quota is the last ClaimAndAppend's quota.
	Quota *run.RunQuota
	// EndUsersOf answers VisitorRuns with the end users an identity names.
	EndUsersOf func(v run.VisitorIdentity) []uuid.UUID
	// RunPublicIDCalls and HistoryCalls count those calls.
	RunPublicIDCalls, HistoryCalls int
	// ExternalKeys and Actors hold each API thread's key and bound end user.
	ExternalKeys map[uuid.UUID]string
	Actors       map[uuid.UUID]uuid.UUID
	// Connections holds each channel thread's connection.
	Connections map[uuid.UUID]uuid.UUID
	// Texts holds each connection's set replies; TextsErr fails ReplyTexts.
	Texts    map[uuid.UUID]run.ReplyTexts
	TextsErr error
	// Kinds maps a thread to its kind; a thread not in it is an API thread.
	Kinds map[uuid.UUID]string
	// Widgets and Visitors hold each widget thread's widget and visitor.
	Widgets  map[uuid.UUID]uuid.UUID
	Visitors map[uuid.UUID]string
	// Activity holds each thread's last activity, for ListThreads; a missing thread reads as the zero time.
	Activity map[uuid.UUID]time.Time
	// Forgotten lists the end users ForgetEndUser was called for.
	Forgotten []uuid.UUID
}

var _ run.Store = (*RunStore)(nil)

// AddThread registers a thread of orgID and projectID.
func (f *RunStore) AddThread(id, orgID, projectID uuid.UUID) {
	f.AddAgentThread(id, orgID, projectID, uuid.Nil)
}

// AddAgentThread registers a thread of agentID in orgID and projectID.
func (f *RunStore) AddAgentThread(id, orgID, projectID, agentID uuid.UUID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Threads == nil {
		f.Threads = map[uuid.UUID]*RunThread{}
	}
	f.Threads[id] = &RunThread{OrgID: orgID, ProjectID: projectID, NextSeq: 1}
	if f.Agents == nil {
		f.Agents = map[uuid.UUID]uuid.UUID{}
	}
	f.Agents[id] = agentID
}

// Thread implements run.Store.
func (f *RunStore) Thread(ctx context.Context, threadID uuid.UUID) (*run.Thread, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	th, err := f.thread(ctx, threadID)
	if err != nil {
		return nil, err
	}
	return &run.Thread{
		ID: threadID, PublicID: f.PublicIDs[threadID], OrgID: th.OrgID, ProjectID: th.ProjectID, AgentID: f.Agents[threadID],
		Kind:            f.kind(threadID),
		CancelRequested: th.CancelRequested, ExternalKey: f.ExternalKeys[threadID], ActorEndUserID: f.Actors[threadID],
		ConnectionID: f.Connections[threadID], WidgetID: f.Widgets[threadID], Visitor: f.Visitors[threadID],
	}, nil
}

// History implements run.Store.
func (f *RunStore) History(ctx context.Context, threadID, exceptRun uuid.UUID, limit int) ([]run.Message, error) {
	f.mu.Lock()
	f.HistoryCalls++
	f.mu.Unlock()
	out, err := f.history(ctx, threadID, exceptRun)
	return out[max(len(out)-limit, 0):], err
}

// HistoryFrom implements run.Store.
func (f *RunStore) HistoryFrom(ctx context.Context, threadID, exceptRun uuid.UUID) ([]run.Message, error) {
	out, err := f.history(ctx, threadID, exceptRun)
	for i, m := range slices.Backward(out) {
		if m.Role == run.RoleUser {
			return out[i:], err
		}
	}
	return nil, err
}

func (f *RunStore) history(ctx context.Context, threadID, exceptRun uuid.UUID) ([]run.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.thread(ctx, threadID); err != nil {
		return nil, err
	}
	var out []run.Message
	for _, m := range f.Messages {
		if m.ThreadID == threadID && m.Status == run.MessageConsumed && (m.RunID == nil || *m.RunID != exceptRun) {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *RunStore) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

func (f *RunStore) thread(ctx context.Context, id uuid.UUID) (*RunThread, error) {
	if f.Err != nil {
		return nil, f.Err
	}
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	th, ok := f.Threads[id]
	if !ok || th.OrgID != tc.OrgID {
		return nil, &run.ThreadNotFoundError{ID: id.String()}
	}
	return th, nil
}

func (f *RunStore) fenced(ctx context.Context, id uuid.UUID, token string) (*RunThread, error) {
	th, err := f.thread(ctx, id)
	if run.IsThreadNotFoundError(err) || (err == nil && th.LeaseOwner != token) {
		return nil, &run.LeaseLostError{ThreadID: id.String()}
	}
	return th, err
}

func (f *RunStore) append(id uuid.UUID, th *RunThread, msgs []run.Message) {
	for _, m := range msgs {
		if m.ToolCallID != "" && m.RunID != nil && slices.ContainsFunc(f.Messages, func(o run.Message) bool {
			return o.RunID != nil && *o.RunID == *m.RunID && o.ToolCallID == m.ToolCallID
		}) {
			th.NextSeq++
			continue
		}
		if m.ID == uuid.Nil {
			m.ID = uuid.New()
		}
		m.OrgID, m.ProjectID, m.ThreadID, m.Seq, m.CreatedAt = th.OrgID, th.ProjectID, id, th.NextSeq, f.now()
		th.NextSeq++
		f.Messages = append(f.Messages, m)
	}
}

// AppendMessage implements run.Store.
func (f *RunStore) AppendMessage(ctx context.Context, threadID uuid.UUID, m run.Message) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	th, err := f.thread(ctx, threadID)
	if err != nil {
		return 0, err
	}
	for _, known := range f.Messages {
		if m.ExternalMessageID != "" && known.ThreadID == threadID && known.ExternalMessageID == m.ExternalMessageID {
			return known.Seq, nil
		}
	}
	m.Status, m.RunID = run.MessagePending, nil
	f.append(threadID, th, []run.Message{m})
	return th.NextSeq - 1, nil
}

// Claim implements run.Store; ClaimRefused answers ProjectBusy.
func (f *RunStore) Claim(ctx context.Context, threadID uuid.UUID, token string, ttl time.Duration) (run.ClaimResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.claim(ctx, threadID, token, ttl)
}

func (f *RunStore) claim(ctx context.Context, threadID uuid.UUID, token string, ttl time.Duration) (run.ClaimResult, error) {
	th, err := f.thread(ctx, threadID)
	if run.IsThreadNotFoundError(err) {
		return run.LeaseLive, nil
	}
	if err != nil {
		return run.LeaseLive, err
	}
	if th.LeaseOwner != "" && th.LeaseUntil.After(f.now()) {
		return run.LeaseLive, nil
	}
	if f.ClaimRefused {
		return run.ProjectBusy, nil
	}
	th.LeaseOwner, th.LeaseUntil = token, f.now().Add(ttl)
	return run.Claimed, nil
}

// ClaimAndAppend implements run.Store.
func (f *RunStore) ClaimAndAppend(
	ctx context.Context, threadID uuid.UUID, token string, ttl time.Duration, m run.Message, quota *run.RunQuota,
	history ...run.Message,
) (run.ClaimResult, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Quota = quota
	if f.DailyCapped {
		return run.LeaseLive, 0, &run.DailyCapError{RetryAfter: time.Hour}
	}
	if m.ExternalMessageID != "" {
		for _, known := range f.Messages {
			if known.ThreadID == threadID && known.ExternalMessageID == m.ExternalMessageID {
				return run.LeaseLive, 0, &run.DuplicateMessageError{Seq: known.Seq}
			}
		}
	}
	result, err := f.claim(ctx, threadID, token, ttl)
	if err != nil || result != run.Claimed {
		return result, 0, err
	}
	th := f.Threads[threadID]
	m.Status, m.RunID = run.MessagePending, nil
	rows := make([]run.Message, 0, len(history)+1)
	for _, earlier := range history {
		earlier.Status, earlier.RunID = run.MessageConsumed, nil
		rows = append(rows, earlier)
	}
	f.append(threadID, th, append(rows, m))
	return run.Claimed, th.NextSeq - 1, nil
}

// UpsertThread implements run.Store.
func (f *RunStore) UpsertThread(
	ctx context.Context, scope run.ThreadScope, projectID, agentID uuid.UUID, externalKey string, actor uuid.UUID,
) (*run.Thread, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	if id := f.find(tc.OrgID, scope, agentID, externalKey, actor); id != uuid.Nil {
		f.mu.Lock()
		bound := f.Actors[id]
		f.mu.Unlock()
		if actor == uuid.Nil || bound != actor {
			return nil, &run.ThreadActorMismatchError{ThreadID: id.String()}
		}
		return f.Thread(ctx, id)
	}
	id := uuid.New()
	f.AddAgentThread(id, tc.OrgID, projectID, agentID)
	f.mu.Lock()
	if f.ExternalKeys == nil {
		f.ExternalKeys, f.Actors = map[uuid.UUID]string{}, map[uuid.UUID]uuid.UUID{}
	}
	f.ExternalKeys[id], f.Actors[id] = externalKey, actor
	if scope.Kind != run.ThreadKindAPI {
		if f.Kinds == nil {
			f.Kinds = map[uuid.UUID]string{}
		}
		f.Kinds[id] = scope.Kind
	}
	if scope.Kind == run.ThreadKindWidget {
		if f.Widgets == nil {
			f.Widgets, f.Visitors = map[uuid.UUID]uuid.UUID{}, map[uuid.UUID]string{}
		}
		f.Widgets[id], f.Visitors[id] = scope.WidgetID, scope.Visitor
	}
	f.mu.Unlock()
	return f.Thread(ctx, id)
}

// ThreadByKey implements run.Store.
func (f *RunStore) ThreadByKey(
	ctx context.Context, scope run.ThreadScope, agentID uuid.UUID, externalKey string, actor uuid.UUID,
) (*run.Thread, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	found := f.find(tc.OrgID, scope, agentID, externalKey, actor)
	if found == uuid.Nil {
		return nil, &run.ThreadNotFoundError{ID: externalKey}
	}
	return f.Thread(ctx, found)
}

func (f *RunStore) find(orgID uuid.UUID, scope run.ThreadScope, agentID uuid.UUID, externalKey string, actor uuid.UUID) uuid.UUID {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, key := range f.ExternalKeys {
		if key != externalKey || f.Agents[id] != agentID || f.Threads[id].OrgID != orgID || f.kind(id) != scope.Kind {
			continue
		}
		if scope.Kind != run.ThreadKindWidget || (f.Widgets[id] == scope.WidgetID && f.Actors[id] == actor) {
			return id
		}
	}
	return uuid.Nil
}

// VisitorRuns implements run.Store over the end users EndUsersOf names.
func (f *RunStore) VisitorRuns(ctx context.Context, widgetID uuid.UUID, v run.VisitorIdentity) (bool, []uuid.UUID, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return false, nil, err
	}
	var users []uuid.UUID
	if f.EndUsersOf != nil {
		users = f.EndUsersOf(v)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	known := false
	var open []uuid.UUID
	for id, th := range f.Threads {
		if th.OrgID != tc.OrgID || f.Widgets[id] != widgetID || !slices.Contains(users, f.Actors[id]) {
			continue
		}
		known = true
		for _, r := range f.Runs {
			if r.ThreadID == id && !r.Status.Terminal() {
				open = append(open, r.ID)
			}
		}
	}
	return known, open, nil
}

// RunByPublicID implements run.Store.
func (f *RunStore) RunByPublicID(ctx context.Context, publicID string) (*run.Run, error) {
	return f.findRun(ctx, func(r *run.Run) bool { return r.PublicID == publicID }, &run.NotFoundError{ID: publicID})
}

// RunByIdempotencyKey implements run.Store.
func (f *RunStore) RunByIdempotencyKey(ctx context.Context, threadID uuid.UUID, key string) (*run.Run, error) {
	r, err := f.findRun(ctx, func(r *run.Run) bool { return r.ThreadID == threadID && r.IdempotencyKey == key }, nil)
	if run.IsNotFoundError(err) {
		return nil, nil
	}
	return r, err
}

func (f *RunStore) findRun(ctx context.Context, match func(*run.Run) bool, missing error) (*run.Run, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.Runs {
		if r.OrgID == tc.OrgID && match(r) {
			out := *r
			return &out, nil
		}
	}
	if missing == nil {
		missing = &run.NotFoundError{}
	}
	return nil, missing
}

// MessageByExternalID implements run.Store.
func (f *RunStore) MessageByExternalID(ctx context.Context, threadID uuid.UUID, externalID string) (*run.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.thread(ctx, threadID); err != nil {
		return nil, err
	}
	for _, m := range f.Messages {
		if m.ThreadID == threadID && m.ExternalMessageID == externalID {
			out := m
			return &out, nil
		}
	}
	return nil, nil
}

// Heartbeat implements run.Store.
func (f *RunStore) Heartbeat(ctx context.Context, threadID uuid.UUID, token string, ttl time.Duration) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	th, err := f.fenced(ctx, threadID, token)
	if err != nil {
		return false, err
	}
	th.LeaseUntil = f.now().Add(ttl)
	return th.CancelRequested, nil
}

// Release implements run.Store.
func (f *RunStore) Release(ctx context.Context, threadID uuid.UUID, token string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	th, err := f.fenced(ctx, threadID, token)
	if err != nil {
		return err
	}
	th.LeaseOwner, th.LeaseUntil = "", time.Time{}
	return nil
}

// RequestCancel implements run.Store.
func (f *RunStore) RequestCancel(ctx context.Context, threadID, runID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	th, err := f.thread(ctx, threadID)
	if err != nil {
		return err
	}
	if r, ok := f.Runs[runID]; ok && r.ThreadID == threadID && !r.Status.Terminal() {
		th.CancelRequested = true
	}
	return nil
}

// Reclaim implements run.Store.
func (f *RunStore) Reclaim(ctx context.Context, threadID uuid.UUID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	th, err := f.thread(ctx, threadID)
	if run.IsThreadNotFoundError(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if th.LeaseOwner != "" && !th.LeaseUntil.Before(f.now()) {
		return false, nil
	}
	reclaimed := th.LeaseOwner != ""
	th.LeaseOwner, th.LeaseUntil = "", time.Time{}
	for _, r := range f.Runs {
		if r.ThreadID == threadID && r.Status == run.StatusRunning {
			r.Status, r.UpdatedAt = run.StatusInterrupted, f.now()
			reclaimed = true
		}
	}
	return reclaimed, nil
}

// OpenRun implements run.Store.
func (f *RunStore) OpenRun(ctx context.Context, threadID uuid.UUID) (*run.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.thread(ctx, threadID); err != nil {
		if run.IsThreadNotFoundError(err) {
			return nil, nil
		}
		return nil, err
	}
	for _, r := range f.Runs {
		if r.ThreadID == threadID && (r.Status == run.StatusInterrupted || r.Status == run.StatusAwaitingApproval) {
			out := *r
			return &out, nil
		}
	}
	return nil, nil
}

// StartRun implements run.Store.
func (f *RunStore) StartRun(ctx context.Context, token string, r *run.Run) ([]run.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	th, err := f.fenced(ctx, r.ThreadID, token)
	if err != nil {
		return nil, err
	}
	if r.Attempt > 1 && f.ResumeGone {
		return nil, run.ErrNothingPending
	}
	if r.Attempt == 1 && !slices.ContainsFunc(f.Messages, func(m run.Message) bool {
		return m.ThreadID == r.ThreadID && m.Status == run.MessagePending
	}) {
		return nil, run.ErrNothingPending
	}
	if r.Attempt == 1 {
		th.CancelRequested = false
	}
	if f.Runs == nil {
		f.Runs = map[uuid.UUID]*run.Run{}
	}
	saved := *r
	f.Runs[r.ID] = &saved
	var taken []run.Message
	for i, m := range f.Messages {
		resumed := r.Attempt > 1 && m.RunID != nil && *m.RunID == r.ID && m.ToolCallID == ""
		fresh := r.Attempt == 1 && m.ThreadID == r.ThreadID && m.Status == run.MessagePending
		if fresh {
			f.Messages[i].Status, f.Messages[i].RunID = run.MessageConsumed, &r.ID
		}
		if fresh || resumed {
			taken = append(taken, f.Messages[i])
		}
	}
	if key := run.IdempotencyKeyOf(taken); key != "" && r.Attempt == 1 && r.IdempotencyKey == "" {
		r.IdempotencyKey = key
		f.Runs[r.ID].IdempotencyKey = key
	}
	return taken, nil
}

// ResumeApproval implements run.Store.
func (f *RunStore) ResumeApproval(ctx context.Context, token string, r *run.Run) ([]run.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.fenced(ctx, r.ThreadID, token); err != nil {
		return nil, err
	}
	cur, ok := f.Runs[r.ID]
	if !ok || cur.Status != run.StatusAwaitingApproval {
		return nil, run.ErrNothingPending
	}
	saved := *r
	f.Runs[r.ID] = &saved
	var taken []run.Message
	for _, m := range f.Messages {
		if m.RunID != nil && *m.RunID == r.ID && m.ToolCallID == "" {
			taken = append(taken, m)
		}
	}
	return taken, nil
}

// PutCheckpoint implements run.Store.
func (f *RunStore) PutCheckpoint(ctx context.Context, token string, runID uuid.UUID, toolCallID string, msgs []run.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return f.Err
	}
	if f.CheckpointErr != nil {
		return f.CheckpointErr
	}
	r, ok := f.Runs[runID]
	if !ok {
		return &run.NotFoundError{ID: runID.String()}
	}
	th, err := f.fenced(ctx, r.ThreadID, token)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(f.Messages, func(m run.Message) bool {
		return m.RunID != nil && *m.RunID == runID && m.ToolCallID == toolCallID
	}) {
		return nil
	}
	f.append(r.ThreadID, th, consumed(runID, msgs))
	return nil
}

// SetTakenMessageBody implements run.Store.
func (f *RunStore) SetTakenMessageBody(
	ctx context.Context, token string, runID, messageID uuid.UUID, body json.RawMessage, seconds int64,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return f.Err
	}
	r, ok := f.Runs[runID]
	if !ok {
		return &run.NotFoundError{ID: runID.String()}
	}
	if _, err := f.fenced(ctx, r.ThreadID, token); err != nil {
		return err
	}
	i := slices.IndexFunc(f.Messages, func(m run.Message) bool {
		return m.ID == messageID && m.RunID != nil && *m.RunID == runID && m.ThreadID == r.ThreadID
	})
	if i < 0 {
		return fmt.Errorf("fakes: run %s took no message %s", runID, messageID)
	}
	f.Messages[i].Body = slices.Clone(body)
	r.Usage.TranscriptionSeconds += seconds
	return nil
}

func consumed(runID uuid.UUID, msgs []run.Message) []run.Message {
	out := slices.Clone(msgs)
	for i := range out {
		out[i].Status, out[i].RunID = run.MessageConsumed, &runID
	}
	return out
}

// StoredResults implements run.Store.
func (f *RunStore) StoredResults(_ context.Context, runID uuid.UUID) ([]run.StoredResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return nil, f.Err
	}
	var out []run.StoredResult
	for _, m := range f.Messages {
		if m.RunID != nil && *m.RunID == runID && m.ToolCallID != "" {
			out = append(out, run.StoredResult{ToolUseID: m.ToolCallID, Body: m.Body})
		}
	}
	return out, nil
}

// Settle implements run.Store.
func (f *RunStore) Settle(ctx context.Context, token string, r *run.Run, u run.Usage, final []run.Message) error {
	if !r.Status.Terminal() && r.Status != run.StatusInterrupted && r.Status != run.StatusAwaitingApproval {
		return &run.UnsettledError{Status: r.Status}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.SettleErr != nil {
		return f.SettleErr
	}
	th, err := f.fenced(ctx, r.ThreadID, token)
	if err != nil {
		return err
	}
	f.append(r.ThreadID, th, consumed(r.ID, final))
	r.Usage = u
	saved := *r
	f.Runs[r.ID] = &saved
	th.CancelRequested = th.CancelRequested && !r.Status.Terminal()
	return nil
}

// Expired implements run.Store.
func (f *RunStore) Expired(ctx context.Context, now time.Time) ([]uuid.UUID, error) {
	return f.threads(ctx, func(id uuid.UUID, th *RunThread) bool {
		if th.LeaseOwner != "" {
			return th.LeaseUntil.Before(now)
		}
		for _, r := range f.Runs {
			if r.ThreadID == id && r.Status == run.StatusRunning {
				return true
			}
		}
		return false
	}, 0)
}

// PendingUnleased implements run.Store.
func (f *RunStore) PendingUnleased(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	return f.threads(ctx, func(id uuid.UUID, th *RunThread) bool {
		unleased := th.LeaseOwner == "" || th.LeaseUntil.Before(now)
		pending := slices.ContainsFunc(f.Messages, func(m run.Message) bool {
			return m.ThreadID == id && m.Status == run.MessagePending
		})
		resumable := false
		for _, r := range f.Runs {
			resumable = resumable || (r.ThreadID == id && r.Status == run.StatusInterrupted)
		}
		return unleased && (pending || resumable)
	}, limit)
}

func (f *RunStore) threads(ctx context.Context, keep func(uuid.UUID, *RunThread) bool, limit int) ([]uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return nil, f.Err
	}
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	var out []uuid.UUID
	for id, th := range f.Threads {
		if th.OrgID == tc.OrgID && keep(id, th) {
			out = append(out, id)
		}
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// AllRuns returns a copy of every stored run.
func (f *RunStore) AllRuns() []run.Run {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]run.Run, 0, len(f.Runs))
	for _, r := range f.Runs {
		out = append(out, *r)
	}
	return out
}

// LeaseOwner returns the token holding the thread's lease, empty when none does.
func (f *RunStore) LeaseOwner(threadID uuid.UUID) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if th, ok := f.Threads[threadID]; ok {
		return th.LeaseOwner
	}
	return ""
}

// HasPending implements run.Store.
func (f *RunStore) HasPending(ctx context.Context, threadID uuid.UUID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.thread(ctx, threadID); err != nil {
		return false, err
	}
	return slices.ContainsFunc(f.Messages, func(m run.Message) bool {
		return m.ThreadID == threadID && m.Status == run.MessagePending
	}), nil
}

// PendingMessages implements run.Store in channel order.
func (f *RunStore) PendingMessages(ctx context.Context, threadID, speaker uuid.UUID, afterSeq int64, limit int) ([]run.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.thread(ctx, threadID); err != nil {
		return nil, err
	}
	var out []run.Message
	for _, m := range f.Messages {
		if m.ThreadID == threadID && m.Status == run.MessagePending && m.SpeakerID != nil && *m.SpeakerID == speaker && m.Seq > afterSeq {
			out = append(out, m)
		}
	}
	slices.SortStableFunc(out, func(a, b run.Message) int {
		switch {
		case a.ChannelTime == nil && b.ChannelTime == nil:
			return cmp.Compare(a.Seq, b.Seq)
		case a.ChannelTime == nil:
			return 1
		case b.ChannelTime == nil:
			return -1
		}
		if c := a.ChannelTime.Compare(*b.ChannelTime); c != 0 {
			return c
		}
		return cmp.Compare(a.Seq, b.Seq)
	})
	return out[:min(len(out), max(limit, 1))], nil
}

// SkipPending implements run.Store.
func (f *RunStore) SkipPending(ctx context.Context, token string, threadID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.fenced(ctx, threadID, token); err != nil {
		return err
	}
	for i := range f.Messages {
		if m := &f.Messages[i]; m.ThreadID == threadID && m.Status == run.MessagePending {
			m.Status, m.SkipReason = run.MessageConsumed, run.SkipStale
		}
	}
	return nil
}

// AnswerMessage implements run.Store.
func (f *RunStore) AnswerMessage(ctx context.Context, _ string, threadID, msgID, runID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.thread(ctx, threadID); err != nil {
		return err
	}
	for i := range f.Messages {
		m := &f.Messages[i]
		if m.ID == msgID && m.ThreadID == threadID && m.Status == run.MessagePending {
			m.Status, m.RunID = run.MessageConsumed, &runID
			return nil
		}
	}
	return run.ErrNothingPending
}

// RunByID implements run.Store.
func (f *RunStore) RunByID(ctx context.Context, id uuid.UUID) (*run.Run, error) {
	return f.findRun(ctx, func(r *run.Run) bool { return r.ID == id }, &run.NotFoundError{ID: id.String()})
}

// RunPublicIDs implements run.Store; RunPublicIDCalls counts the calls.
func (f *RunStore) RunPublicIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.RunPublicIDCalls++
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		if r, ok := f.Runs[id]; ok && r.OrgID == tc.OrgID {
			out[id] = r.PublicID
		}
	}
	return out, f.Err
}

// ThreadMessages implements run.Store.
func (f *RunStore) ThreadMessages(ctx context.Context, threadID uuid.UUID, afterSeq int64, limit int) ([]run.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.thread(ctx, threadID); err != nil {
		if run.IsThreadNotFoundError(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []run.Message
	for _, m := range f.Messages {
		if m.ThreadID == threadID && m.Seq > afterSeq && len(out) < max(limit, 1) {
			out = append(out, m)
		}
	}
	return out, nil
}

// ThreadMessagesBefore implements run.Store.
func (f *RunStore) ThreadMessagesBefore(ctx context.Context, threadID uuid.UUID, beforeSeq int64, limit int) ([]run.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.thread(ctx, threadID); err != nil {
		if run.IsThreadNotFoundError(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []run.Message
	for _, m := range f.Messages {
		if m.ThreadID == threadID && m.Seq < beforeSeq {
			out = append(out, m)
		}
	}
	slices.SortFunc(out, func(a, b run.Message) int { return cmp.Compare(a.Seq, b.Seq) })
	return out[max(len(out)-max(limit, 1), 0):], nil
}

// ResolveThread implements run.Store; like the Postgres resolver it needs no tenant.
func (f *RunStore) ResolveThread(_ context.Context, publicID string) (run.Ref, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return run.Ref{}, f.Err
	}
	for id, pub := range f.PublicIDs {
		if th, ok := f.Threads[id]; ok && pub == publicID {
			return run.Ref{ID: id, OrgID: th.OrgID, ProjectID: th.ProjectID, AgentID: f.Agents[id]}, nil
		}
	}
	return run.Ref{}, &run.ThreadNotFoundError{ID: publicID}
}

// ResolveRun implements run.Store; like the Postgres resolver it needs no tenant.
func (f *RunStore) ResolveRun(_ context.Context, publicID string) (run.Ref, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return run.Ref{}, f.Err
	}
	for _, r := range f.Runs {
		if r.PublicID == publicID {
			return run.Ref{ID: r.ID, OrgID: r.OrgID, ProjectID: r.ProjectID, AgentID: f.Agents[r.ThreadID]}, nil
		}
	}
	return run.Ref{}, &run.NotFoundError{ID: publicID}
}

func (f *RunStore) summary(id uuid.UUID, th *RunThread) run.ThreadSummary {
	out := run.ThreadSummary{
		Thread: run.Thread{
			ID: id, PublicID: f.PublicIDs[id], OrgID: th.OrgID, ProjectID: th.ProjectID, AgentID: f.Agents[id], Kind: f.kind(id),
			ExternalKey: f.ExternalKeys[id], ActorEndUserID: f.Actors[id], CancelRequested: th.CancelRequested,
		},
		LastActivityAt: f.Activity[id],
	}
	for _, r := range f.Runs {
		if r.ThreadID == id {
			out.Runs++
			if !r.Status.Terminal() {
				out.OpenRun = r.Status
			}
		}
	}
	for _, m := range f.Messages {
		if m.ThreadID == id {
			out.Messages++
			out.LastSeq = max(out.LastSeq, m.Seq)
		}
	}
	return out
}

func newerFirst(aAt, bAt time.Time, aID, bID string) int {
	if c := bAt.Compare(aAt); c != 0 {
		return c
	}
	return strings.Compare(bID, aID)
}

func before(c run.Cursor, at time.Time, id string) bool {
	return c.At.IsZero() || newerFirst(at, c.At, id, c.PublicID) > 0
}

// ListThreads implements run.Store.
func (f *RunStore) ListThreads(
	ctx context.Context, projectID uuid.UUID, filter run.ThreadFilter, after run.Cursor, limit int,
) ([]run.ThreadSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return nil, f.Err
	}
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	var out []run.ThreadSummary
	for id, th := range f.Threads {
		if th.OrgID != tc.OrgID || th.ProjectID != projectID || (filter.AgentID != uuid.Nil && f.Agents[id] != filter.AgentID) ||
			(filter.Kind != "" && f.kind(id) != filter.Kind) {
			continue
		}
		sum := f.summary(id, th)
		if before(after, sum.LastActivityAt, sum.PublicID) {
			sum.Messages, sum.Runs, sum.LastSeq = 0, 0, 0
			out = append(out, sum)
		}
	}
	slices.SortFunc(out, func(a, b run.ThreadSummary) int {
		return newerFirst(a.LastActivityAt, b.LastActivityAt, a.PublicID, b.PublicID)
	})
	return out[:min(len(out), max(limit, 1))], nil
}

// ThreadSummary implements run.Store.
func (f *RunStore) ThreadSummary(ctx context.Context, threadID uuid.UUID) (*run.ThreadSummary, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	th, err := f.thread(ctx, threadID)
	if err != nil {
		return nil, err
	}
	sum := f.summary(threadID, th)
	return &sum, nil
}

// ThreadTotals implements run.Store, pricing each run with run.Cost.
func (f *RunStore) ThreadTotals(ctx context.Context, threadID uuid.UUID) (run.Totals, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.thread(ctx, threadID); err != nil {
		return run.Totals{}, err
	}
	var out run.Totals
	for _, r := range f.Runs {
		if r.ThreadID == threadID {
			out.Add(r)
		}
	}
	return out, nil
}

// LatestRun implements run.Store.
func (f *RunStore) LatestRun(ctx context.Context, threadID uuid.UUID) (*run.Run, error) {
	runs, err := f.ListRuns(ctx, threadID, run.Cursor{}, 1)
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	return &runs[0], nil
}

// ListRuns implements run.Store.
func (f *RunStore) ListRuns(ctx context.Context, threadID uuid.UUID, after run.Cursor, limit int) ([]run.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return nil, f.Err
	}
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	var out []run.Run
	for _, r := range f.Runs {
		if r.ThreadID == threadID && r.OrgID == tc.OrgID && before(after, r.StartedAt, r.PublicID) {
			out = append(out, *r)
		}
	}
	slices.SortFunc(out, func(a, b run.Run) int { return newerFirst(a.StartedAt, b.StartedAt, a.PublicID, b.PublicID) })
	return out[:min(len(out), max(limit, 1))], nil
}

// AppendChannelMessage implements run.Store; it is not modeled in memory.
func (f *RunStore) AppendChannelMessage(context.Context, run.ChannelMessage) (run.ChannelAppend, error) {
	return run.ChannelAppend{}, errors.New("fakes: AppendChannelMessage is not modeled")
}

func (f *RunStore) kind(id uuid.UUID) string {
	if k, ok := f.Kinds[id]; ok {
		return k
	}
	return "api"
}

// ReplyTexts implements run.Store.
func (f *RunStore) ReplyTexts(_ context.Context, connectionID uuid.UUID) (run.ReplyTexts, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.TextsErr != nil {
		return run.ReplyTexts{}, f.TextsErr
	}
	return f.Texts[connectionID], nil
}

// ListAgentRuns implements run.Store.
func (f *RunStore) ListAgentRuns(ctx context.Context, agentID uuid.UUID, after run.Cursor, limit int) ([]run.Run, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return nil, f.Err
	}
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	var out []run.Run
	for _, r := range f.Runs {
		if f.Agents[r.ThreadID] == agentID && r.OrgID == tc.OrgID && before(after, r.StartedAt, r.PublicID) {
			out = append(out, *r)
		}
	}
	slices.SortFunc(out, func(a, b run.Run) int { return newerFirst(a.StartedAt, b.StartedAt, a.PublicID, b.PublicID) })
	return out[:min(len(out), max(limit, 1))], nil
}

// EndUserActivity implements run.Store over the stored messages and thread actors.
func (f *RunStore) EndUserActivity(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]run.EndUserActivity, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[uuid.UUID]run.EndUserActivity{}
	for _, id := range ids {
		threads := map[uuid.UUID]bool{}
		var a run.EndUserActivity
		for _, m := range f.Messages {
			if m.SpeakerID != nil && *m.SpeakerID == id {
				threads[m.ThreadID] = true
				if m.CreatedAt.After(a.LastSeen) {
					a.LastSeen = m.CreatedAt
				}
			}
		}
		for thread, actor := range f.Actors {
			if actor == id {
				threads[thread] = true
			}
		}
		a.Threads = int64(len(threads))
		out[id] = a
	}
	return out, nil
}

// EndUserThreads implements run.Store over the stored messages and thread actors.
func (f *RunStore) EndUserThreads(ctx context.Context, id uuid.UUID) ([]run.ThreadSummary, error) {
	seen, err := f.EndUserActivity(ctx, []uuid.UUID{id})
	if err != nil || seen[id].Threads == 0 {
		return nil, err
	}
	f.mu.Lock()
	ids := map[uuid.UUID]bool{}
	for _, m := range f.Messages {
		if m.SpeakerID != nil && *m.SpeakerID == id {
			ids[m.ThreadID] = true
		}
	}
	for thread, actor := range f.Actors {
		if actor == id {
			ids[thread] = true
		}
	}
	f.mu.Unlock()
	var out []run.ThreadSummary
	for thread := range ids {
		th, err := f.Thread(ctx, thread)
		if err != nil {
			return nil, err
		}
		out = append(out, run.ThreadSummary{Thread: *th})
	}
	return out, nil
}

// HoldLease implements run.Store; LeaseStolen fails it.
func (f *RunStore) HoldLease(ctx context.Context, token string, threadID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	th, err := f.thread(ctx, threadID)
	if err != nil {
		return err
	}
	if f.LeaseStolen || th.LeaseOwner != token {
		return &run.LeaseLostError{ThreadID: threadID.String()}
	}
	return nil
}

// RunWebTools is an in-memory run.WebKeys; SecretHosts records each Secrets call's hosts.
type RunWebTools struct {
	Search      run.WebSearchProvider
	SearchErr   error
	searchCalls int
	Opened      []run.WebSecret
	Unsealable  int
	SecretsErr  error
	SecretHosts [][]string
}

var _ run.WebKeys = (*RunWebTools)(nil)

// SearchProvider implements run.WebKeys.
func (f *RunWebTools) SearchProvider(context.Context, uuid.UUID) (run.WebSearchProvider, error) {
	f.searchCalls++
	return f.Search, f.SearchErr
}

// SearchCalls counts SearchProvider calls.
func (f *RunWebTools) SearchCalls() int { return f.searchCalls }

// Secrets implements run.WebKeys; it returns every configured secret, whatever the hosts, so callers must filter.
func (f *RunWebTools) Secrets(_ context.Context, _ uuid.UUID, hosts []string) ([]run.WebSecret, int, error) {
	f.SecretHosts = append(f.SecretHosts, hosts)
	return f.Opened, f.Unsealable, f.SecretsErr
}

// ForgetEndUser implements run.Store: it records endUserID and returns the threads it owns or wrote in, and changes nothing else.
func (f *RunStore) ForgetEndUser(_ context.Context, endUserID uuid.UUID) ([]uuid.UUID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return nil, f.Err
	}
	f.Forgotten = append(f.Forgotten, endUserID)
	var touched []uuid.UUID
	for id, actor := range f.Actors {
		if actor == endUserID {
			touched = append(touched, id)
		}
	}
	for _, m := range f.Messages {
		if m.SpeakerID != nil && *m.SpeakerID == endUserID && !slices.Contains(touched, m.ThreadID) {
			touched = append(touched, m.ThreadID)
		}
	}
	return touched, nil
}
