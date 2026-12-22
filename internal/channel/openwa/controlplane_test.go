package openwa_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/channel"
	"altalune.id/oagent/internal/channel/channeltest"
	"altalune.id/oagent/internal/channel/openwa"
)

const (
	cpToken   = "at_live_access_token_never_logged"
	cpProject = "7b2a4c1e-0000-4000-8000-000000000002"
	cpChat    = "cht_Dm4Kp7Wx2Rt9Ya1c"
	cpHooks   = "https://oagent.example/ingest/openwa/cnx_test"
	cpWebhook = "7b2a4c1e-0000-4000-8000-0000000000e1"
	procSend  = "message.v1.MessageService/Send"
	procGet   = "message.v1.MessageService/Get"
	procRead  = "message.v1.MessageService/MarkRead"
	procMedia = "message.v1.MessageService/GetMedia"
	procOrgs  = "org.v1.OrgService/ListOrgs"
	procProj  = "project.v1.ProjectService/ListProjects"
	procDev   = "device.v1.DeviceService/ListDevices"
	procWHCr  = "webhook.v1.WebhookService/CreateWebhook"
	procWHLs  = "webhook.v1.WebhookService/ListWebhooks"
	procWHUp  = "webhook.v1.WebhookService/UpdateWebhook"
	procWHRot = "webhook.v1.WebhookService/RotateWebhookSecret"
	procWHDel = "webhook.v1.WebhookService/DeleteWebhook"
)

type cpRequest struct {
	Proc, Path, Auth, ContentType, ConnectVersion, IdempotencyKey string
	Body                                                          map[string]any
}

type cpFailure struct {
	Status int
	Code   string
}

type fakeControlPlane struct {
	mu        sync.Mutex
	srv       *httptest.Server
	reqs      []cpRequest
	failures  map[string]cpFailure
	replies   map[string]any
	ids       map[string]string
	sent      []cpRequest
	read      []string
	lastGet   string
	msgDevice string
	media     []byte
	mediaMime string
}

func newFakeControlPlane(t *testing.T) *fakeControlPlane {
	t.Helper()
	f := &fakeControlPlane{
		failures: map[string]cpFailure{}, replies: map[string]any{}, ids: map[string]string{},
		msgDevice: deviceID, media: []byte("\xff\xd8\xff fake jpeg"), mediaMime: "image/jpeg",
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/{proc...}", f.serve)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeControlPlane) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	proc := r.PathValue("proc")
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	req := cpRequest{
		Proc: proc, Path: r.URL.Path, Auth: r.Header.Get("Authorization"), ContentType: r.Header.Get("Content-Type"),
		ConnectVersion: r.Header.Get("Connect-Protocol-Version"), IdempotencyKey: r.Header.Get("Idempotency-Key"), Body: body,
	}
	f.reqs = append(f.reqs, req)
	w.Header().Set("Content-Type", "application/json")
	if fail, ok := f.failures[proc]; ok {
		w.WriteHeader(fail.Status)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": fail.Code, "message": "detail " + r.Header.Get("Authorization")})
		return
	}
	if reply, ok := f.replies[proc]; ok {
		_ = json.NewEncoder(w).Encode(reply)
		return
	}
	switch proc {
	case procSend:
		key := req.IdempotencyKey
		id, seen := f.ids[key]
		if !seen {
			id = "msg_Out" + strconv.Itoa(len(f.ids)) + "xxxxxxxxxxxx"
			f.ids[key] = id
			f.sent = append(f.sent, req)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"id": id, "deviceId": fmt.Sprint(body["deviceId"])}})
	case procGet:
		f.lastGet = fmt.Sprint(body["messageId"])
		_ = json.NewEncoder(w).Encode(map[string]any{"message": map[string]string{"id": f.lastGet, "deviceId": f.msgDevice, "chatId": cpChat, "direction": "in"}})
	case procRead:
		f.read = append(f.read, f.lastGet)
		_, _ = w.Write([]byte("{}"))
	case procMedia:
		_ = json.NewEncoder(w).Encode(map[string]any{"data": base64.StdEncoding.EncodeToString(f.media), "mime": f.mediaMime})
	default:
		_, _ = w.Write([]byte("{}"))
	}
}

func (f *fakeControlPlane) requests(proc string) []cpRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []cpRequest
	for _, r := range f.reqs {
		if proc == "" || r.Proc == proc {
			out = append(out, r)
		}
	}
	return out
}

func (f *fakeControlPlane) replyList() []channel.Reply {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]channel.Reply, 0, len(f.sent))
	for _, s := range f.sent {
		replyTo, _ := s.Body["replyTo"].(string)
		out = append(out, channel.Reply{To: s.Body["to"].(string), Text: s.Body["text"].(string), ReplyTo: replyTo, IdempotencyKey: s.IdempotencyKey})
	}
	return out
}

func (f *fakeControlPlane) marked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.read...)
}

func tokenConn(base string) channel.Connection {
	c := conn(base)
	c.CredentialKind, c.OpenWAProject, c.OpenWAOrg = channel.CredentialToken, cpProject, "7b2a4c1e-0000-4000-8000-000000000001"
	return c
}

func tokenSecrets() channel.Secrets { return channel.Secrets{DeviceKey: cpToken} }

func TestToken_SendUsesControlPlane(t *testing.T) {
	f := newFakeControlPlane(t)
	p := openwa.New(true)

	id, err := p.Send(t.Context(), tokenConn(f.srv.URL), tokenSecrets(), channel.Reply{To: "628111222333", Text: "halo", ReplyTo: "wamid-9", IdempotencyKey: "run:R1:0"})
	require.NoError(t, err)

	assert.NotEmpty(t, id)
	reqs := f.requests("")
	require.Len(t, reqs, 1)
	r := reqs[0]
	assert.Equal(t, "/api/message.v1.MessageService/Send", r.Path)
	assert.Equal(t, "Bearer "+cpToken, r.Auth)
	assert.Equal(t, "application/json", r.ContentType)
	assert.Equal(t, "run:R1:0", r.IdempotencyKey)
	assert.Equal(t, "1", r.ConnectVersion)
	assert.Equal(t, map[string]any{"projectId": cpProject, "deviceId": deviceID, "to": "628111222333", "text": "halo", "replyTo": "wamid-9"}, r.Body)
	for _, q := range reqs {
		assert.NotContains(t, q.Path, "/api/v1/")
	}
}

func TestToken_SendWithoutAnIDIsUnavailable(t *testing.T) {
	f := newFakeControlPlane(t)
	f.replies[procSend] = map[string]any{"message": map[string]string{}}
	_, err := openwa.New(true).Send(t.Context(), tokenConn(f.srv.URL), tokenSecrets(), channel.Reply{To: "1", Text: "x", IdempotencyKey: "k"})
	assert.True(t, channel.IsProviderUnavailableError(err), "%v", err)
}

func TestToken_MarkReadMapsMessageToChat(t *testing.T) {
	f := newFakeControlPlane(t)
	require.NoError(t, openwa.New(true).MarkRead(t.Context(), tokenConn(f.srv.URL), tokenSecrets(), imageID))

	reqs := f.requests("")
	require.Len(t, reqs, 2)
	assert.Equal(t, procGet, reqs[0].Proc)
	assert.Equal(t, map[string]any{"projectId": cpProject, "messageId": imageID}, reqs[0].Body)
	assert.Equal(t, procRead, reqs[1].Proc)
	assert.Equal(t, map[string]any{"projectId": cpProject, "chatId": cpChat}, reqs[1].Body)
}

func TestToken_MarkReadRefusesOtherDevice(t *testing.T) {
	f := newFakeControlPlane(t)
	f.msgDevice = "dev_AAAAAAAAAAAAAAAA"

	err := openwa.New(true).MarkRead(t.Context(), tokenConn(f.srv.URL), tokenSecrets(), imageID)

	assert.True(t, openwa.IsDeviceMismatchError(err), "%v", err)
	assert.False(t, channel.IsProviderUnavailableError(err))
	assert.Empty(t, f.requests(procRead))
}

func TestToken_MarkReadRefusesABadMessageID(t *testing.T) {
	f := newFakeControlPlane(t)
	err := openwa.New(true).MarkRead(t.Context(), tokenConn(f.srv.URL), tokenSecrets(), "../x")
	assert.True(t, openwa.IsMessageIDError(err), "%v", err)
	assert.Empty(t, f.requests(""))
}

func TestToken_FetchMediaPassesDevice(t *testing.T) {
	f := newFakeControlPlane(t)
	p := openwa.New(true)
	ref := channel.MediaRef{MessageID: imageID, Mime: "image/jpeg", Size: int64(len(f.media))}

	body, mime, err := p.FetchMedia(t.Context(), tokenConn(f.srv.URL), tokenSecrets(), ref, int64(len(f.media)))
	require.NoError(t, err)
	got := make([]byte, len(f.media)+1)
	n, _ := body.Read(got)
	assert.Equal(t, f.media, got[:n])
	assert.Equal(t, "image/jpeg", mime)
	assert.Equal(t, map[string]any{"projectId": cpProject, "deviceId": deviceID, "messageId": imageID}, f.requests(procMedia)[0].Body)

	ref.Size = 0
	_, _, err = p.FetchMedia(t.Context(), tokenConn(f.srv.URL), tokenSecrets(), ref, int64(len(f.media))-1)
	assert.True(t, channel.IsTooLargeError(err), "decoded data over the limit: %v", err)

	f.media = make([]byte, 64<<10)
	_, _, err = p.FetchMedia(t.Context(), tokenConn(f.srv.URL), tokenSecrets(), ref, 1024)
	assert.True(t, channel.IsTooLargeError(err), "a body far over the limit: %v", err)

	f.media, f.mediaMime = []byte("x"), "application/pdf"
	_, _, err = p.FetchMedia(t.Context(), tokenConn(f.srv.URL), tokenSecrets(), ref, 1024)
	assert.True(t, channel.IsMediaTypeError(err), "%v", err)

	_, _, err = p.FetchMedia(t.Context(), tokenConn(f.srv.URL), tokenSecrets(), channel.MediaRef{MessageID: "x", Size: 1}, 10)
	assert.True(t, openwa.IsMessageIDError(err))
}

func TestToken_PickerLists(t *testing.T) {
	f := newFakeControlPlane(t)
	f.replies[procOrgs] = map[string]any{"orgs": []map[string]any{{"id": "o1", "slug": "acme", "name": "Acme", "manager": true}, {"id": "o2", "slug": "b", "name": "B"}}}
	f.replies[procProj] = map[string]any{"projects": []map[string]any{{"id": "p1", "slug": "main", "name": "Main", "orgId": "o1"}}}
	f.replies[procDev] = map[string]any{"devices": []map[string]any{{"id": deviceID, "name": "Phone", "phone": "628111", "state": "connected", "version": 3}}}
	p := openwa.New(true)
	c := tokenConn(f.srv.URL)

	orgs, err := p.Orgs(t.Context(), c, cpToken)
	require.NoError(t, err)
	assert.Equal(t, []channel.ProviderOrg{{ID: "o1", Slug: "acme", Name: "Acme", Manager: true}, {ID: "o2", Slug: "b", Name: "B"}}, orgs)
	projects, err := p.Projects(t.Context(), c, cpToken, "o1")
	require.NoError(t, err)
	assert.Equal(t, []channel.ProviderProject{{ID: "p1", Slug: "main", Name: "Main"}}, projects)
	assert.Equal(t, map[string]any{"org": "o1"}, f.requests(procProj)[0].Body)
	devices, err := p.Devices(t.Context(), c, cpToken, "p1")
	require.NoError(t, err)
	assert.Equal(t, []channel.ProviderDevice{{ID: deviceID, Name: "Phone", Phone: "628111", State: "connected"}}, devices)
	assert.Equal(t, map[string]any{"projectId": "p1"}, f.requests(procDev)[0].Body)
	assert.Equal(t, "Bearer "+cpToken, f.requests(procOrgs)[0].Auth)
}

func TestToken_PickerRefusedTokenIsKeyRefused(t *testing.T) {
	f := newFakeControlPlane(t)
	f.failures[procOrgs] = cpFailure{Status: http.StatusUnauthorized, Code: "unauthenticated"}
	_, err := openwa.New(true).Orgs(t.Context(), tokenConn(f.srv.URL), cpToken)
	assert.True(t, channel.IsKeyRefusedError(err), "%v", err)

	f.failures[procOrgs] = cpFailure{Status: http.StatusInternalServerError, Code: "internal"}
	_, err = openwa.New(true).Orgs(t.Context(), tokenConn(f.srv.URL), cpToken)
	assert.True(t, channel.IsProviderUnavailableError(err), "%v", err)
}

func TestToken_RegisterWebhookCreates(t *testing.T) {
	f := newFakeControlPlane(t)
	f.replies[procWHCr] = map[string]any{"webhook": map[string]any{"id": cpWebhook}, "secret": "whsec_new"}

	ep, err := openwa.New(true).RegisterWebhook(t.Context(), tokenConn(f.srv.URL), cpToken, cpHooks)

	require.NoError(t, err)
	assert.Equal(t, channel.Endpoint{ID: cpWebhook, Secret: "whsec_new"}, ep)
	assert.Equal(t, map[string]any{
		"projectId": cpProject, "deviceId": deviceID, "url": cpHooks, "description": "oagent", "eventTypes": []any{"message.matched"},
	}, f.requests(procWHCr)[0].Body)
	assert.Len(t, f.requests(""), 1)
}

func TestToken_RegisterWebhookReusesAndRotates(t *testing.T) {
	f := newFakeControlPlane(t)
	f.failures[procWHCr] = cpFailure{Status: http.StatusConflict, Code: "already_exists"}
	f.replies[procWHLs] = map[string]any{"webhooks": []map[string]any{
		{"id": "other-url", "url": "https://elsewhere.example/h", "deviceId": deviceID},
		{"id": "other-device", "url": cpHooks, "deviceId": "dev_AAAAAAAAAAAAAAAA"},
		{"id": cpWebhook, "url": cpHooks, "deviceId": deviceID},
	}}
	f.replies[procWHRot] = map[string]any{"webhook": map[string]any{"id": cpWebhook}, "secret": "whsec_rotated"}

	ep, err := openwa.New(true).RegisterWebhook(t.Context(), tokenConn(f.srv.URL), cpToken, cpHooks)

	require.NoError(t, err)
	assert.Equal(t, channel.Endpoint{ID: cpWebhook, Secret: "whsec_rotated"}, ep)
	assert.Equal(t, map[string]any{"projectId": cpProject}, f.requests(procWHLs)[0].Body)
	assert.Equal(t, map[string]any{
		"projectId": cpProject, "id": cpWebhook, "url": cpHooks, "description": "oagent", "eventTypes": []any{"message.matched"}, "active": true,
	}, f.requests(procWHUp)[0].Body)
	assert.Equal(t, map[string]any{"projectId": cpProject, "id": cpWebhook}, f.requests(procWHRot)[0].Body)
	var order []string
	for _, r := range f.requests("") {
		order = append(order, r.Proc)
	}
	assert.Equal(t, []string{procWHCr, procWHLs, procWHUp, procWHRot}, order)
}

func TestToken_RegisterWebhookReuseWithNoMatchIsUnavailable(t *testing.T) {
	f := newFakeControlPlane(t)
	f.failures[procWHCr] = cpFailure{Status: http.StatusConflict, Code: "already_exists"}
	f.replies[procWHLs] = map[string]any{"webhooks": []map[string]any{{"id": "x", "url": "https://elsewhere.example/h", "deviceId": deviceID}}}
	_, err := openwa.New(true).RegisterWebhook(t.Context(), tokenConn(f.srv.URL), cpToken, cpHooks)
	assert.True(t, channel.IsProviderUnavailableError(err), "%v", err)
	assert.Empty(t, f.requests(procWHRot))
}

func TestToken_RegisterWebhookManagerRequired(t *testing.T) {
	f := newFakeControlPlane(t)
	f.failures[procWHCr] = cpFailure{Status: http.StatusForbidden, Code: "permission_denied"}
	_, err := openwa.New(true).RegisterWebhook(t.Context(), tokenConn(f.srv.URL), cpToken, cpHooks)
	assert.True(t, channel.IsManagerRequiredError(err), "%v", err)
}

func TestToken_DeleteWebhookAbsentIsNil(t *testing.T) {
	f := newFakeControlPlane(t)
	p := openwa.New(true)
	require.NoError(t, p.DeleteWebhook(t.Context(), f.srv.URL, cpProject, cpWebhook, cpToken))
	assert.Equal(t, map[string]any{"projectId": cpProject, "id": cpWebhook}, f.requests(procWHDel)[0].Body)

	f.failures[procWHDel] = cpFailure{Status: http.StatusNotFound, Code: "not_found"}
	require.NoError(t, p.DeleteWebhook(t.Context(), f.srv.URL, cpProject, cpWebhook, cpToken))

	f.failures[procWHDel] = cpFailure{Status: http.StatusInternalServerError, Code: "internal"}
	err := p.DeleteWebhook(t.Context(), f.srv.URL, cpProject, cpWebhook, cpToken)
	assert.True(t, channel.IsProviderUnavailableError(err), "%v", err)
}

func TestToken_ErrorsCarryNoSecrets(t *testing.T) {
	f := newFakeControlPlane(t)
	p := openwa.New(true)
	c := tokenConn(f.srv.URL)
	f.failures[procSend] = cpFailure{Status: http.StatusBadGateway, Code: "unavailable"}
	f.failures[procMedia] = cpFailure{Status: http.StatusInternalServerError, Code: "internal"}
	f.replies[procGet] = "not an object"

	_, sendErr := p.Send(t.Context(), c, tokenSecrets(), channel.Reply{To: "1", Text: "x", IdempotencyKey: "k"})
	_, _, mediaErr := p.FetchMedia(t.Context(), c, tokenSecrets(), channel.MediaRef{MessageID: imageID, Size: 1}, 10)
	readErr := p.MarkRead(t.Context(), c, tokenSecrets(), imageID)
	gone := tokenConn("http://127.0.0.1:1")
	_, dialErr := p.Send(t.Context(), gone, tokenSecrets(), channel.Reply{To: "1", Text: "x", IdempotencyKey: "k"})

	for name, err := range map[string]error{"send": sendErr, "media": mediaErr, "read": readErr, "dial": dialErr} {
		require.Error(t, err, name)
		for _, secret := range []string{cpToken, f.srv.URL, "127.0.0.1", "detail", "not an object"} {
			assert.NotContains(t, err.Error(), secret, name)
		}
	}
}

func TestToken_ErrorBodyIsBounded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"code":"` + strings.Repeat("x", 1<<20) + `"}`))
	}))
	t.Cleanup(srv.Close)
	_, err := openwa.New(true).Orgs(t.Context(), tokenConn(srv.URL), cpToken)
	assert.True(t, channel.IsProviderUnavailableError(err), "%v", err)
}

func TestKey_Unchanged(t *testing.T) {
	f := newFakeOpenWA(t, "")
	var other []string
	var mu sync.Mutex
	inner := f.srv.Config.Handler
	f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v1/") {
			mu.Lock()
			other = append(other, r.URL.Path)
			mu.Unlock()
		}
		inner.ServeHTTP(w, r)
	})
	p := openwa.New(true)
	c, s := conn(f.srv.URL), secrets()

	_, err := p.Send(t.Context(), c, s, channel.Reply{To: "628111", Text: "halo", IdempotencyKey: "run:R1:0"})
	require.NoError(t, err)
	body, _, err := p.FetchMedia(t.Context(), c, s, channel.MediaRef{MessageID: imageID, Mime: "image/jpeg", Size: int64(len(f.media))}, int64(len(f.media)))
	require.NoError(t, err)
	_ = body.Close()
	require.NoError(t, p.MarkRead(t.Context(), c, s, imageID))

	mu.Lock()
	defer mu.Unlock()
	assert.Empty(t, other, "a key connection never reaches the control plane")
	assert.Equal(t, []string{imageID}, f.marked())
}

func TestProvider_TokenPassesTheContract(t *testing.T) {
	channeltest.Run(t, func(t *testing.T) channeltest.Harness {
		f := newFakeControlPlane(t)
		textBody := envelope(t, "message.matched", fixture(t, "text"))
		return channeltest.Harness{
			Provider: openwa.New(true), Conn: tokenConn(f.srv.URL), Secrets: channel.Secrets{Signing: []string{"whsec_primary", "whsec_secondary"}, DeviceKey: cpToken},
			Signed:  func(body []byte) *http.Request { return signed(body, "whsec_secondary", time.Now()) },
			Inbound: textBody,
			Want: channel.Inbound{
				EventType: "message.matched", DeviceID: deviceID, ExternalID: "msg_Tx1Bq8Lm3Np6Rs9d", ChatKey: "cht_Dm4Kp7Wx2Rt9Ya1c", Kind: channel.KindDM,
				Sender: channel.Sender{Phone: "628111222333", LID: "12345678901234", DisplayName: "Budi"}, Type: "text", Text: "Halo, stok kopi susu masih ada?",
				Time: time.Date(2026, 9, 28, 10, 15, 0, 0, time.UTC),
			},
			Ignored: envelope(t, "message.matched", fixture(t, "reaction")),
			Sent:    f.replyList,
			Media:   channel.MediaRef{MessageID: imageID, Mime: "image/jpeg", Size: int64(len(f.media))}, MediaBody: f.media, MediaMime: "image/jpeg",
			Read: f.marked,
		}
	})
}
