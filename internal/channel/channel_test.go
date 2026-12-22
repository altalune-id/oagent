package channel_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/channel"
)

func input() channel.Input {
	return channel.Input{BaseURL: "https://wa.example.com", OpenWAOrg: "acme", OpenWAProject: "main", DeviceID: "dev_V1StGXR8Z5jdHi6B"}
}

func TestNew_Defaults(t *testing.T) {
	c, err := channel.New(uuid.New(), uuid.New(), uuid.New(), input(), time.Now())
	require.NoError(t, err)
	assert.Len(t, c.PublicID, 21)
	assert.Equal(t, channel.ProviderOpenWA, c.Provider)
	assert.Equal(t, channel.StatusActive, c.Status)
	assert.Equal(t, 3*time.Second, c.QuietWindow)
	assert.Equal(t, 10*time.Second, c.QuietMax)
	assert.NotEmpty(t, c.ReplyFailure)
	assert.NotEmpty(t, c.ReplyVoice)
	assert.NotEmpty(t, c.ReplyPhotoUnreadable)
	assert.Equal(t, "waiting", c.ReportedStatus(), "no verified outcome yet")
}

func TestNew_Validates(t *testing.T) {
	for name, c := range map[string]struct {
		edit         func(*channel.Input)
		allowPrivate bool
		field        string
	}{
		"http without the operator flag":   {edit: func(in *channel.Input) { in.BaseURL = "http://wa.internal" }, field: "base_url"},
		"a CR or LF":                       {edit: func(in *channel.Input) { in.BaseURL = "https://wa.example.com/\r\nX: y" }, field: "base_url"},
		"not absolute":                     {edit: func(in *channel.Input) { in.BaseURL = "/api" }, field: "base_url"},
		"over 2048":                        {edit: func(in *channel.Input) { in.BaseURL = "https://wa.example.com/" + strings.Repeat("p", 2030) }, field: "base_url"},
		"a device id that isn't GOpenWA's": {edit: func(in *channel.Input) { in.DeviceID = "device-1" }, field: "device_id"},
		"no org":                           {edit: func(in *channel.Input) { in.OpenWAOrg = "" }, field: "openwa_org"},
		"no project":                       {edit: func(in *channel.Input) { in.OpenWAProject = " " }, field: "openwa_project"},
		"quiet window over 10 s":           {edit: func(in *channel.Input) { in.QuietWindow = new(11 * time.Second) }, field: "quiet_window_ms"},
		"quiet max below the window":       {edit: func(in *channel.Input) { in.QuietWindow, in.QuietMax = new(5*time.Second), new(4*time.Second) }, field: "quiet_max_ms"},
		"a set reply over 1000":            {edit: func(in *channel.Input) { in.ReplyFailure = strings.Repeat("x", 1001) }, field: "reply_failure"},
		"an unknown status":                {edit: func(in *channel.Input) { in.Status = "paused" }, field: "status"},
		"a query":                          {edit: func(in *channel.Input) { in.BaseURL = "https://wa.example.com/?x=1" }, field: "base_url"},
		"an empty query":                   {edit: func(in *channel.Input) { in.BaseURL = "https://wa.example.com/?" }, field: "base_url"},
		"a fragment":                       {edit: func(in *channel.Input) { in.BaseURL = "https://wa.example.com/#x" }, field: "base_url"},
	} {
		t.Run(name, func(t *testing.T) {
			in := input()
			c.edit(&in)
			_, err := channel.New(uuid.New(), uuid.New(), uuid.New(), in, time.Now(), channel.AllowPrivateHosts(c.allowPrivate))
			var invalid *channel.InvalidError
			require.ErrorAs(t, err, &invalid)
			assert.Equal(t, c.field, invalid.Field)
		})
	}
	in := input()
	in.BaseURL = "http://wa.internal:8080/prefix"
	_, err := channel.New(uuid.New(), uuid.New(), uuid.New(), in, time.Now(), channel.AllowPrivateHosts(true))
	assert.NoError(t, err, "http is allowed only with the operator flag")
}

func TestConnection_ReportedStatusComesFromVerifiedOutcomes(t *testing.T) {
	c, err := channel.New(uuid.New(), uuid.New(), uuid.New(), input(), time.Now())
	require.NoError(t, err)
	c.LastResult = channel.ResultConnected
	assert.Equal(t, "connected", c.ReportedStatus())
	c.LastBadSignatureAt = new(time.Now())
	assert.Equal(t, "connected", c.ReportedStatus(), "a bad signature never changes the status")
}

func TestApply_ApprovalTexts(t *testing.T) {
	c, err := channel.New(uuid.New(), uuid.New(), uuid.New(), input(), time.Now())
	require.NoError(t, err)
	assert.Equal(t, channel.DefaultApprovalPrompt, c.ApprovalPrompt)
	assert.Equal(t, channel.DefaultApprovalExpired, c.ApprovalExpired)

	require.NoError(t, c.Apply(input(), time.Now()))
	assert.Equal(t, channel.DefaultApprovalPrompt, c.ApprovalPrompt, "unset keeps the stored text")

	in := input()
	in.ApprovalPrompt, in.ApprovalExpired = new(" {preview}\n\nBalas YA atau TIDAK "), new("Permintaan ini kedaluwarsa.")
	require.NoError(t, c.Apply(in, time.Now()))
	assert.Equal(t, "{preview}\n\nBalas YA atau TIDAK", c.ApprovalPrompt)
	assert.Equal(t, "Permintaan ini kedaluwarsa.", c.ApprovalExpired)

	for name, v := range map[string]string{"blank": "  ", "1001 runes": strings.Repeat("é", 1001)} {
		for field, set := range map[string]func(*channel.Input){
			"approval_prompt":  func(i *channel.Input) { i.ApprovalPrompt = &v },
			"approval_expired": func(i *channel.Input) { i.ApprovalExpired = &v },
		} {
			bad := input()
			set(&bad)
			err := c.Apply(bad, time.Now())
			var invalid *channel.InvalidError
			require.ErrorAs(t, err, &invalid, "%s %s", field, name)
			assert.Equal(t, field, invalid.Field)
		}
	}
	assert.Equal(t, "{preview}\n\nBalas YA atau TIDAK", c.ApprovalPrompt, "a refused update changes nothing")
}

func TestNewToken_StartsInSetupWithNoDevice(t *testing.T) {
	in := input()
	c, err := channel.NewToken(uuid.New(), uuid.New(), uuid.New(), in, time.Now())
	require.NoError(t, err)
	assert.Equal(t, channel.StatusSetup, c.Status)
	assert.Equal(t, channel.CredentialToken, c.CredentialKind)
	assert.Empty(t, c.OpenWAOrg)
	assert.Empty(t, c.OpenWAProject)
	assert.Empty(t, c.DeviceID)
	assert.Nil(t, c.DeviceKeySealed)

	_, err = channel.NewToken(uuid.New(), uuid.New(), uuid.New(), channel.Input{BaseURL: "http://wa.internal"}, time.Now())
	var invalid *channel.InvalidError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, "base_url", invalid.Field)
}

func TestApply_SetupRowKeepsItsStatus(t *testing.T) {
	c, err := channel.NewToken(uuid.New(), uuid.New(), uuid.New(), channel.Input{BaseURL: "https://wa.example.com"}, time.Now())
	require.NoError(t, err)
	for _, status := range []string{channel.StatusActive, channel.StatusDisabled} {
		err := c.Apply(channel.Input{BaseURL: "https://wa.example.com", Status: status}, time.Now())
		var invalid *channel.InvalidError
		require.ErrorAs(t, err, &invalid, status)
		assert.Equal(t, "status", invalid.Field)
	}
	require.NoError(t, c.Apply(channel.Input{BaseURL: "https://wa2.example.com"}, time.Now()))
	assert.Equal(t, channel.StatusSetup, c.Status)
}

func TestNew_RefusesSetupAsInputStatus(t *testing.T) {
	in := input()
	in.Status = channel.StatusSetup
	_, err := channel.New(uuid.New(), uuid.New(), uuid.New(), in, time.Now())
	var invalid *channel.InvalidError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, "status", invalid.Field)
}
