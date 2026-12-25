package dataplane_test

import (
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/toolcard"
)

func (wp *widgetPlane) grantCard() {
	wp.grantTool("Saving", "Saved")
	wp.agents.Versions[wp.version].MCPServers[0].Tools[0].Card = &toolcard.Template{
		Layout: toolcard.Detail, TitlePath: "/id",
		Fields: []toolcard.Field{{Label: "Amount", Path: "/amount", Kind: toolcard.Money, Currency: "IDR"}},
	}
}

func liveCards(t *testing.T, stream []byte) (out []string) {
	t.Helper()
	for line := range strings.SplitSeq(string(stream), "\n") {
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		var e struct {
			Type         string          `json:"type"`
			MessageID    string          `json:"messageId"`
			ActivityType string          `json:"activityType"`
			Replace      bool            `json:"replace"`
			Content      json.RawMessage `json:"content"`
		}
		require.NoError(t, json.Unmarshal([]byte(data), &e), data)
		if e.Type != "ACTIVITY_SNAPSHOT" {
			continue
		}
		assert.Equal(t, "a2ui-surface", e.ActivityType)
		assert.True(t, e.Replace)
		assert.True(t, strings.HasPrefix(e.MessageID, "card_"), e.MessageID)
		out = append(out, string(e.Content))
	}
	return out
}

func historyCards(t *testing.T, page []byte) (out []string) {
	t.Helper()
	var got struct {
		Messages []struct {
			Message struct {
				Role string          `json:"role"`
				Card json.RawMessage `json:"card"`
			} `json:"message"`
		} `json:"messages"`
	}
	require.NoError(t, json.Unmarshal(page, &got))
	for _, m := range got.Messages {
		if len(m.Message.Card) > 0 {
			assert.Equal(t, "tool", m.Message.Role)
			out = append(out, string(m.Message.Card))
		}
	}
	return out
}

func TestWidgetCards_StreamReplayAndHistoryGiveTheSameCard(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	wp.grantCard()

	got := wp.toolSurfaces(t, "success")

	for where, b := range got {
		assertNoUnmappedDetail(t, where, b)
	}
	live, replayed, history := liveCards(t, got["live"]), liveCards(t, got["replay"]), historyCards(t, got["history"])
	require.Len(t, live, 1)
	require.Len(t, replayed, 1)
	require.Len(t, history, 1)
	assert.JSONEq(t, live[0], replayed[0])
	assert.JSONEq(t, live[0], history[0])
	assert.Contains(t, live[0], `"title":"exp_1"`)
	assert.Contains(t, live[0], `"value":"25000"`)
	var content struct {
		ToolCallID string `json:"toolCallId"`
	}
	require.NoError(t, json.Unmarshal([]byte(live[0]), &content))
	assert.NotEqual(t, "call_1", content.ToolCallID)
	assert.Contains(t, string(got["live"]), `"type":"TOOL_CALL_START","toolCallId":"`+content.ToolCallID+`"`, "the id the browser has")
}

// SECURITY: unlike assertNoToolDetail this allows the one value the card maps.
func assertNoUnmappedDetail(t *testing.T, where string, body []byte) {
	t.Helper()
	for _, secret := range []string{marker, "record_expense", "yasaku", "TOOL_CALL_ARGS", "OAGENT_", `"account"`} {
		assert.NotContains(t, string(body), secret, where)
	}
}

func TestWidgetCards_AFailedCallHasNone(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	wp.grantCard()

	got := wp.toolSurfaces(t, "error")

	for where, b := range got {
		assert.NotContains(t, string(b), "ACTIVITY_SNAPSHOT", where)
		assert.NotContains(t, string(b), `"card"`, where)
		assert.NotContains(t, string(b), "25000", where)
	}
}

func TestWidgetCards_WithoutOneNothingChanges(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	wp.grantTool("Saving", "Saved")

	got := wp.toolSurfaces(t, "success")

	for where, b := range got {
		assertNoToolDetail(t, where, b)
		assert.NotContains(t, string(b), "ACTIVITY_SNAPSHOT", where)
		assert.NotContains(t, string(b), `"card"`, where)
	}
}

func TestWidgetCards_APageThatStartsAtTheResultStillHasIt(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	wp.grantCard()
	wp.toolSurfaces(t, "success")
	s := wp.session(t, `{}`)
	wp.reply(markedStream(t, "success"))
	wp.echoRunID()
	require.Equal(t, http.StatusOK, wp.as(t, s, http.MethodPost, "/runs", body("paged", "record lunch")).status)

	var cards []string
	after := int64(0)
	for range 10 {
		page := wp.as(t, s, http.MethodGet, "/threads/paged/messages?limit=1&after="+strconv.FormatInt(after, 10), "")
		require.Equal(t, http.StatusOK, page.status, "%s", page.body)
		cards = append(cards, historyCards(t, page.body)...)
		var p struct {
			Next int64 `json:"next_after"`
		}
		require.NoError(t, json.Unmarshal(page.body, &p))
		if p.Next == after {
			break
		}
		after = p.Next
	}
	assert.Len(t, cards, 1)
}

func TestWidgetCards_APublishedChangeLeavesEarlierRunsAlone(t *testing.T) {
	wp := newWidgetPlane(t, nil)
	wp.grantCard()
	s := wp.session(t, `{}`)
	wp.reply(markedStream(t, "success"))
	wp.echoRunID()
	require.Equal(t, http.StatusOK, wp.as(t, s, http.MethodPost, "/runs", body("main", "record lunch")).status)

	next := *wp.agents.Versions[wp.version]
	next.ID, next.Version = uuid.New(), next.Version+1
	next.MCPServers = slices.Clone(next.MCPServers)
	next.MCPServers[0].Tools = slices.Clone(next.MCPServers[0].Tools)
	next.MCPServers[0].Tools[0].Card = &toolcard.Template{Layout: toolcard.Detail, TitlePath: "/account"}
	wp.agents.Versions[next.ID] = &next
	page := wp.as(t, s, http.MethodGet, "/threads/main/messages", "")

	cards := historyCards(t, page.body)
	require.Len(t, cards, 1)
	assert.Contains(t, cards[0], `"title":"exp_1"`)
}

func TestWidgetCards_OnlyForAToolTheVisitorMayUse(t *testing.T) {
	cards := func(t *testing.T, open, signed bool) (live, history []string) {
		wp := newWidgetPlane(t, nil)
		wp.grantCard()
		wp.agents.Versions[wp.version].MCPServers[0].Tools[0].Visitors = open
		s := wp.session(t, `{}`)
		if signed {
			s = wp.signed(t, "customer-1")
		}
		wp.reply(markedStream(t, "success"))
		wp.echoRunID()
		posted := wp.as(t, s, http.MethodPost, "/runs", body("main", "record lunch"))
		require.Equal(t, http.StatusOK, posted.status, "%s", posted.body)
		page := wp.as(t, s, http.MethodGet, "/threads/main/messages", "")
		require.Equal(t, http.StatusOK, page.status, "%s", page.body)
		return liveCards(t, posted.body), historyCards(t, page.body)
	}
	anonLive, anonHistory := cards(t, true, false)
	signedLive, signedHistory := cards(t, true, true)
	require.Len(t, anonLive, 1)
	require.Len(t, signedLive, 1)
	assert.Len(t, anonHistory, 1)
	assert.Len(t, signedHistory, 1)
	strip := regexp.MustCompile(`v_[0-9a-f]+`)
	assert.Equal(t, strip.ReplaceAllString(anonLive[0], "id"), strip.ReplaceAllString(signedLive[0], "id"))

	// SECURITY: the runtime is never offered this tool for them; a call it makes anyway still shows them nothing.
	closedLive, closedHistory := cards(t, false, false)
	assert.Empty(t, closedLive)
	assert.Empty(t, closedHistory)
	signedLive, signedHistory = cards(t, false, true)
	assert.Len(t, signedLive, 1)
	assert.Len(t, signedHistory, 1)
}
