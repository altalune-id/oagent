// Package openwa is the WhatsApp channel provider that talks to a GOpenWA device.
package openwa

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type envelope struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	APIVersion string          `json:"api_version"`
	CreatedAt  time.Time       `json:"created_at"`
	Tenant     envelopeTenant  `json:"tenant"`
	Data       json.RawMessage `json:"data"`
}

type envelopeTenant struct {
	OrgID       uuid.UUID `json:"org_id"`
	ProjectID   uuid.UUID `json:"project_id"`
	ProjectSlug string    `json:"project_slug"`
}

type messageEvent struct {
	Device  deviceRef  `json:"device"`
	Chat    chatRef    `json:"chat"`
	Sender  sender     `json:"sender"`
	Message message    `json:"message"`
	Matched *matchedBy `json:"matched,omitempty"`
}

type deviceRef struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Phone string `json:"phone"`
}

type chatRef struct {
	ID   string `json:"id"`
	JID  string `json:"jid"`
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type sender struct {
	JID      string `json:"jid"`
	LID      string `json:"lid"`
	Phone    string `json:"phone"`
	PushName string `json:"push_name"`
	FromMe   bool   `json:"from_me"`
}

type quoted struct {
	WAID string `json:"wa_id"`
	Body string `json:"body"`
}

type media struct {
	Mime     string `json:"mime"`
	Size     int64  `json:"size"`
	Filename string `json:"filename"`
	URL      string `json:"url"`
	Voice    bool   `json:"voice"`
}

type location struct {
	Lat     float64 `json:"lat"`
	Lng     float64 `json:"lng"`
	Name    string  `json:"name"`
	Address string  `json:"address"`
}

type message struct {
	ID        string    `json:"id"`
	WAID      string    `json:"wa_id"`
	Type      string    `json:"type"`
	Body      string    `json:"body"`
	Caption   string    `json:"caption"`
	Timestamp time.Time `json:"timestamp"`
	Quoted    *quoted   `json:"quoted"`
	Mentions  []string  `json:"mentions"`
	Media     *media    `json:"media"`
	Location  *location `json:"location"`
}

type matchedBy struct {
	Reasons []string `json:"reasons"`
}

type sendRequest struct {
	ProjectID string `json:"projectId"`
	DeviceID  string `json:"deviceId"`
	To        string `json:"to"`
	Text      string `json:"text"`
	ReplyTo   string `json:"replyTo,omitempty"`
}

type sendResponse struct {
	Message struct {
		ID string `json:"id"`
	} `json:"message"`
}

type getMessageRequest struct {
	ProjectID string `json:"projectId"`
	MessageID string `json:"messageId"`
}

type getMessageResponse struct {
	Message struct {
		DeviceID string `json:"deviceId"`
		ChatID   string `json:"chatId"`
	} `json:"message"`
}

type markReadRequest struct {
	ProjectID string `json:"projectId"`
	ChatID    string `json:"chatId"`
}

type getMediaRequest struct {
	ProjectID string `json:"projectId"`
	DeviceID  string `json:"deviceId"`
	MessageID string `json:"messageId"`
}

type getMediaResponse struct {
	Data []byte `json:"data"`
	Mime string `json:"mime"`
	max  int64
}

func (r *getMediaResponse) readLimit() int64 { return r.max }

type listOrgsResponse struct {
	Orgs []struct {
		ID      string `json:"id"`
		Slug    string `json:"slug"`
		Name    string `json:"name"`
		Manager bool   `json:"manager"`
	} `json:"orgs"`
}

type listProjectsRequest struct {
	Org string `json:"org"`
}

type listProjectsResponse struct {
	Projects []struct {
		ID   string `json:"id"`
		Slug string `json:"slug"`
		Name string `json:"name"`
	} `json:"projects"`
}

type listDevicesRequest struct {
	ProjectID string `json:"projectId"`
}

type listDevicesResponse struct {
	Devices []struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Phone string `json:"phone"`
		State string `json:"state"`
	} `json:"devices"`
}

type createWebhookRequest struct {
	ProjectID   string   `json:"projectId"`
	DeviceID    string   `json:"deviceId"`
	URL         string   `json:"url"`
	Description string   `json:"description"`
	EventTypes  []string `json:"eventTypes"`
}

type webhookSecretResponse struct {
	Webhook struct {
		ID string `json:"id"`
	} `json:"webhook"`
	Secret string `json:"secret"`
}

type listWebhooksRequest struct {
	ProjectID string `json:"projectId"`
}

type listWebhooksResponse struct {
	Webhooks []struct {
		ID       string `json:"id"`
		URL      string `json:"url"`
		DeviceID string `json:"deviceId"`
	} `json:"webhooks"`
}

type updateWebhookRequest struct {
	ProjectID   string   `json:"projectId"`
	ID          string   `json:"id"`
	URL         string   `json:"url"`
	Description string   `json:"description"`
	EventTypes  []string `json:"eventTypes"`
	Active      bool     `json:"active"`
}

type webhookRef struct {
	ProjectID string `json:"projectId"`
	ID        string `json:"id"`
}
