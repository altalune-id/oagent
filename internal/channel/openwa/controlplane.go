package openwa

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"altalune.id/oagent/internal/channel"
)

const (
	procSend          = "message.v1.MessageService/Send"
	procGet           = "message.v1.MessageService/Get"
	procMarkRead      = "message.v1.MessageService/MarkRead"
	procGetMedia      = "message.v1.MessageService/GetMedia"
	procListOrgs      = "org.v1.OrgService/ListOrgs"
	procListProjects  = "project.v1.ProjectService/ListProjects"
	procListDevices   = "device.v1.DeviceService/ListDevices"
	procCreateWebhook = "webhook.v1.WebhookService/CreateWebhook"
	procListWebhooks  = "webhook.v1.WebhookService/ListWebhooks"
	procUpdateWebhook = "webhook.v1.WebhookService/UpdateWebhook"
	procRotateWebhook = "webhook.v1.WebhookService/RotateWebhookSecret"
	procDeleteWebhook = "webhook.v1.WebhookService/DeleteWebhook"

	webhookDescription   = "oagent"
	codeUnauthenticated  = "unauthenticated"
	codeAlreadyExists    = "already_exists"
	codeNotFound         = "not_found"
	codePermissionDenied = "permission_denied"
)

var (
	errBodyTooLarge = errors.New("openwa: response too large")
	codePattern     = regexp.MustCompile(`^[a-z_]{1,32}$`)
)

// SECURITY: a Connect error answer carries the status and a short code only, never the response body.
type connectError struct {
	Code   string
	Status int
}

func (e *connectError) Error() string {
	return fmt.Sprintf("control plane answered status %d", e.Status)
}

type limitedBody interface{ readLimit() int64 }

func call(ctx context.Context, client *http.Client, baseURL, procedure, token string, in, out any) error {
	return callWith(ctx, client, baseURL, procedure, token, "", in, out)
}

func callWith(ctx context.Context, client *http.Client, baseURL, procedure, token, idempotencyKey string, in, out any) error {
	payload, err := json.Marshal(in)
	if err != nil {
		return unavailable("request", errors.New("encode"))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/api/"+procedure, bytes.NewReader(payload))
	if err != nil {
		return unavailable("request", errors.New("invalid GOpenWA URL"))
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	req.Header.Set("Authorization", "Bearer "+token)
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		if ue, ok := errors.AsType[*url.Error](err); ok {
			err = ue.Err
		}
		if oe, ok := errors.AsType[*net.OpError](err); ok {
			err = oe.Err
		}
		return unavailable("request", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return failure(resp)
	}
	limit := int64(maxResponseBytes)
	if l, ok := out.(limitedBody); ok {
		limit = l.readLimit()
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return unavailable("response", errors.New("read"))
	}
	if int64(len(body)) > limit {
		return errBodyTooLarge
	}
	if err := json.Unmarshal(body, out); err != nil {
		return unavailable("response", errors.New("decode"))
	}
	return nil
}

func failure(resp *http.Response) error {
	var body struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, maxErrorBodyBytes)).Decode(&body)
	if resp.StatusCode == http.StatusUnauthorized || body.Code == codeUnauthenticated {
		return &channel.KeyRefusedError{}
	}
	code := body.Code
	if !codePattern.MatchString(code) {
		code = ""
	}
	return &connectError{Code: code, Status: resp.StatusCode}
}

func connectCode(err error) string {
	if e, ok := errors.AsType[*connectError](err); ok {
		return e.Code
	}
	return ""
}

func rpc(ctx context.Context, client *http.Client, baseURL, op, procedure, token string, in, out any) error {
	err := call(ctx, client, baseURL, procedure, token, in, out)
	if ce, ok := errors.AsType[*connectError](err); ok {
		return unavailable(op, ce)
	}
	if errors.Is(err, errBodyTooLarge) {
		return unavailable(op, err)
	}
	return err
}

func (p *Provider) sendToken(ctx context.Context, conn channel.Connection, secrets channel.Secrets, r channel.Reply) (string, error) {
	var out sendResponse
	err := callWith(ctx, p.send, conn.BaseURL, procSend, secrets.DeviceKey, r.IdempotencyKey,
		sendRequest{ProjectID: conn.OpenWAProject, DeviceID: conn.DeviceID, To: r.To, Text: r.Text, ReplyTo: r.ReplyTo}, &out)
	if uerr := asUnavailable("send", err); uerr != nil {
		return "", uerr
	}
	if out.Message.ID == "" {
		return "", unavailable("send", errors.New("no message id in the response"))
	}
	return out.Message.ID, nil
}

func (p *Provider) markReadToken(ctx context.Context, conn channel.Connection, secrets channel.Secrets, externalID string) error {
	var got getMessageResponse
	lookup := getMessageRequest{ProjectID: conn.OpenWAProject, MessageID: externalID}
	if err := rpc(ctx, p.read, conn.BaseURL, "read", procGet, secrets.DeviceKey, lookup, &got); err != nil {
		return err
	}
	if got.Message.DeviceID != conn.DeviceID || got.Message.ChatID == "" {
		return &DeviceMismatchError{}
	}
	var none struct{}
	mark := markReadRequest{ProjectID: conn.OpenWAProject, ChatID: got.Message.ChatID}
	return rpc(ctx, p.read, conn.BaseURL, "read", procMarkRead, secrets.DeviceKey, mark, &none)
}

func (p *Provider) fetchMediaToken(
	ctx context.Context, conn channel.Connection, secrets channel.Secrets, ref channel.MediaRef, maxBytes int64,
) (io.ReadCloser, string, error) {
	out := getMediaResponse{max: maxBytes*4/3 + 4096}
	err := rpc(ctx, p.media, conn.BaseURL, "media", procGetMedia, secrets.DeviceKey,
		getMediaRequest{ProjectID: conn.OpenWAProject, DeviceID: conn.DeviceID, MessageID: ref.MessageID}, &out)
	if errors.Is(err, errBodyTooLarge) || (err == nil && int64(len(out.Data)) > maxBytes) {
		return nil, "", &channel.TooLargeError{Limit: maxBytes}
	}
	if err != nil {
		var unavail *channel.ProviderUnavailableError
		if errors.As(err, &unavail) && errors.Is(unavail.Cause, errBodyTooLarge) {
			return nil, "", &channel.TooLargeError{Limit: maxBytes}
		}
		return nil, "", err
	}
	mimeType := baseMime(out.Mime)
	switch mimeType {
	case "image/jpeg", "image/png", "image/webp", "audio/ogg":
	default:
		return nil, "", &channel.MediaTypeError{}
	}
	return io.NopCloser(bytes.NewReader(out.Data)), mimeType, nil
}

// Orgs lists the GOpenWA orgs of the person the token belongs to.
func (p *Provider) Orgs(ctx context.Context, conn channel.Connection, token string) ([]channel.ProviderOrg, error) {
	var out listOrgsResponse
	if err := rpc(ctx, p.read, conn.BaseURL, "orgs", procListOrgs, token, struct{}{}, &out); err != nil {
		return nil, err
	}
	orgs := make([]channel.ProviderOrg, len(out.Orgs))
	for i, o := range out.Orgs {
		orgs[i] = channel.ProviderOrg{ID: o.ID, Slug: o.Slug, Name: o.Name, Manager: o.Manager}
	}
	return orgs, nil
}

// Projects lists the person's GOpenWA projects in org.
func (p *Provider) Projects(ctx context.Context, conn channel.Connection, token, org string) ([]channel.ProviderProject, error) {
	var out listProjectsResponse
	if err := rpc(ctx, p.read, conn.BaseURL, "projects", procListProjects, token, listProjectsRequest{Org: org}, &out); err != nil {
		return nil, err
	}
	projects := make([]channel.ProviderProject, len(out.Projects))
	for i, pr := range out.Projects {
		projects[i] = channel.ProviderProject{ID: pr.ID, Slug: pr.Slug, Name: pr.Name}
	}
	return projects, nil
}

// Devices lists the person's GOpenWA devices in project.
func (p *Provider) Devices(ctx context.Context, conn channel.Connection, token, project string) ([]channel.ProviderDevice, error) {
	var out listDevicesResponse
	if err := rpc(ctx, p.read, conn.BaseURL, "devices", procListDevices, token, listDevicesRequest{ProjectID: project}, &out); err != nil {
		return nil, err
	}
	devices := make([]channel.ProviderDevice, len(out.Devices))
	for i, d := range out.Devices {
		devices[i] = channel.ProviderDevice{ID: d.ID, Name: d.Name, Phone: d.Phone, State: d.State}
	}
	return devices, nil
}

// RegisterWebhook creates conn's webhook for message.matched, or reuses and rotates the one already at hookURL on conn's device.
func (p *Provider) RegisterWebhook(ctx context.Context, conn channel.Connection, token, hookURL string) (channel.Endpoint, error) {
	events := []string{eventMatched}
	var out webhookSecretResponse
	err := call(ctx, p.send, conn.BaseURL, procCreateWebhook, token, createWebhookRequest{
		ProjectID: conn.OpenWAProject, DeviceID: conn.DeviceID, URL: hookURL, Description: webhookDescription, EventTypes: events,
	}, &out)
	switch {
	case err == nil:
		return endpointOf(out)
	case connectCode(err) == codePermissionDenied:
		return channel.Endpoint{}, &channel.ManagerRequiredError{}
	case connectCode(err) != codeAlreadyExists:
		return channel.Endpoint{}, asUnavailable("webhook", err)
	}
	var list listWebhooksResponse
	if err := rpc(ctx, p.send, conn.BaseURL, "webhook", procListWebhooks, token, listWebhooksRequest{conn.OpenWAProject}, &list); err != nil {
		return channel.Endpoint{}, err
	}
	id := ""
	for _, w := range list.Webhooks {
		if w.URL == hookURL && w.DeviceID == conn.DeviceID {
			id = w.ID
			break
		}
	}
	if id == "" {
		return channel.Endpoint{}, unavailable("webhook", errors.New("the existing webhook is not listed"))
	}
	var updated struct{}
	if err := rpc(ctx, p.send, conn.BaseURL, "webhook", procUpdateWebhook, token, updateWebhookRequest{
		ProjectID: conn.OpenWAProject, ID: id, URL: hookURL, Description: webhookDescription, EventTypes: events, Active: true,
	}, &updated); err != nil {
		return channel.Endpoint{}, err
	}
	var rotated webhookSecretResponse
	ref := webhookRef{ProjectID: conn.OpenWAProject, ID: id}
	if err := rpc(ctx, p.send, conn.BaseURL, "webhook", procRotateWebhook, token, ref, &rotated); err != nil {
		return channel.Endpoint{}, err
	}
	rotated.Webhook.ID = id
	return endpointOf(rotated)
}

func endpointOf(out webhookSecretResponse) (channel.Endpoint, error) {
	if out.Webhook.ID == "" || out.Secret == "" {
		return channel.Endpoint{}, unavailable("webhook", errors.New("no webhook id or secret in the response"))
	}
	return channel.Endpoint{ID: out.Webhook.ID, Secret: out.Secret}, nil
}

func asUnavailable(op string, err error) error {
	if ce, ok := errors.AsType[*connectError](err); ok {
		return unavailable(op, ce)
	}
	if errors.Is(err, errBodyTooLarge) {
		return unavailable(op, err)
	}
	return err
}

// DeleteWebhook removes a webhook endpoint; one that is already gone is nil.
func (p *Provider) DeleteWebhook(ctx context.Context, baseURL, project, endpointID, token string) error {
	var none struct{}
	err := call(ctx, p.send, baseURL, procDeleteWebhook, token, webhookRef{ProjectID: project, ID: endpointID}, &none)
	if connectCode(err) == codeNotFound {
		return nil
	}
	return asUnavailable("webhook", err)
}
