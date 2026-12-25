package toolcard_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/toolcard"
)

func result(t *testing.T, status, text string) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"status": status, "content": []map[string]any{{"text": text}}})
	require.NoError(t, err)
	return raw
}

const booking = `{"booking":{"hotel":"Grand <b>Hotel</b>","check_in":"2027-01-04","status":"confirmed",
"total":1234567890123.45,"currency":"IDR","nights":3,"secret":"do-not-send","url":"https://booking.example.com/b/1?x=2"}}`

func detail() toolcard.Template {
	return toolcard.Template{
		Layout: toolcard.Detail, TitlePath: "/booking/hotel",
		Fields: []toolcard.Field{
			{Label: "Check-in", Path: "/booking/check_in", Kind: toolcard.Date},
			{Label: "Status", Path: "/booking/status", Kind: toolcard.Badge},
			{Label: "Total", Path: "/booking/total", Kind: toolcard.Money, CurrencyPath: "/booking/currency"},
			{Label: "Nights", Path: "/booking/nights", Kind: toolcard.Number},
		},
		Actions: []toolcard.Action{{Label: "View", Path: "/booking/url", Hosts: []string{"booking.example.com"}}},
	}
}

func TestBind_DetailSendsOnlyMappedValuesAsWritten(t *testing.T) {
	card, ok := toolcard.Bind(detail(), result(t, "success", booking))

	require.True(t, ok)
	raw, err := json.Marshal(card)
	require.NoError(t, err)
	assert.JSONEq(t, `{"id":"root","component":"DetailCard","title":"Grand <b>Hotel</b>","fields":[
		{"label":"Check-in","kind":"date","value":"2027-01-04"},
		{"label":"Status","kind":"badge","value":"confirmed"},
		{"label":"Total","kind":"money","value":"1234567890123.45","currency":"IDR"},
		{"label":"Nights","kind":"number","value":"3"}],
		"actions":[{"kind":"open_url","label":"View","url":"https://booking.example.com/b/1?x=2","host":"booking.example.com"}]}`, string(raw))
	assert.NotContains(t, string(raw), "do-not-send")
}

func TestBind_ListAndTableCapTheRows(t *testing.T) {
	var rows []string
	for i := range 23 {
		rows = append(rows, fmt.Sprintf(`{"name":"room %d","price":"10.50","hidden":"x"}`, i))
	}
	text := `{"rooms":[` + strings.Join(rows, ",") + `]}`
	tpl := toolcard.Template{
		Layout: toolcard.List, Title: "Rooms", Rows: "/rooms", RowName: "/name", Empty: "No rooms",
		Fields: []toolcard.Field{{Label: "Price", Path: "/price", Kind: toolcard.Money, Currency: "USD"}},
	}

	card, ok := toolcard.Bind(tpl, result(t, "success", text))
	require.True(t, ok)
	assert.Equal(t, "ListCard", card.Component)
	require.Len(t, card.Rows, toolcard.MaxRows)
	assert.Equal(t, 3, card.More)
	assert.Equal(t, "room 0", card.Rows[0].Name)
	assert.Equal(t, "10.50", card.Rows[0].Fields[0].Value)

	tpl.Layout, tpl.RowName = toolcard.Table, ""
	card, ok = toolcard.Bind(tpl, result(t, "success", text))
	require.True(t, ok)
	assert.Equal(t, "TableCard", card.Component)
	assert.Equal(t, []string{"Price"}, card.Columns)

	card, ok = toolcard.Bind(tpl, result(t, "success", `{"rooms":[]}`))
	require.True(t, ok)
	assert.Empty(t, card.Rows)
	assert.Equal(t, "No rooms", card.Empty)

	card, ok = toolcard.Bind(toolcard.Template{Layout: toolcard.List, Fields: tpl.Fields}, result(t, "success", `[{"price":1}]`))
	require.True(t, ok, "an empty rows path is the result itself")
	assert.Len(t, card.Rows, 1)
}

func TestBind_GivesNoCard(t *testing.T) {
	one := func(kind toolcard.Kind) toolcard.Template {
		return toolcard.Template{Layout: toolcard.Detail, Fields: []toolcard.Field{{Label: "v", Path: "/v", Kind: kind}}}
	}
	list := toolcard.Template{Layout: toolcard.List, Rows: "/r", Title: "R", Empty: "none", Fields: one(toolcard.Text).Fields}
	titled := one(toolcard.Text)
	titled.Title = "A title alone is nothing"
	two := json.RawMessage(strings.Replace(string(result(t, "success", `{"v":"a"}`)), `"content":[`, `"content":[{"text":"{}"},`, 1))
	for name, c := range map[string]struct {
		tpl    toolcard.Template
		result json.RawMessage
	}{
		"failed call":        {one(toolcard.Text), result(t, "error", `{"v":"a"}`)},
		"no status":          {one(toolcard.Text), json.RawMessage(`{"content":[{"text":"{\"v\":\"a\"}"}]}`)},
		"two content blocks": {one(toolcard.Text), two},
		"prose":              {one(toolcard.Text), result(t, "success", `v is a`)},
		"trailing data":      {one(toolcard.Text), result(t, "success", `{"v":"a"} {}`)},
		"scalar":             {one(toolcard.Text), result(t, "success", `"a"`)},
		"no field has one":   {titled, result(t, "success", `{"w":"a"}`)},
		"rows not an array":  {list, result(t, "success", `{"r":{}}`)},
		"rows missing":       {list, result(t, "success", `{}`)},
		"no cell has one":    {list, result(t, "success", `{"r":[{},{"v":null}]}`)},
		"nothing to say":     {toolcard.Template{Layout: toolcard.List, Fields: list.Fields}, result(t, "success", `[]`)},
		"oversize":           {one(toolcard.Text), result(t, "success", `{"v":"a","pad":"`+strings.Repeat("x", toolcard.MaxResultBytes)+`"}`)},
		"unknown layout":     {toolcard.Template{Layout: "chart", Fields: one(toolcard.Text).Fields}, result(t, "success", `{"v":"a"}`)},
		"unknown kind":       {one("html"), result(t, "success", `{"v":"a"}`)},
		"not json at all":    {one(toolcard.Text), json.RawMessage(`nope`)},
	} {
		t.Run(name, func(t *testing.T) {
			_, ok := toolcard.Bind(c.tpl, c.result)
			assert.False(t, ok)
		})
	}
}

func TestBind_LeavesOutAValueThatDoesNotFit(t *testing.T) {
	money := toolcard.Field{Label: "m", Path: "/v", Kind: toolcard.Money, CurrencyPath: "/c"}
	for name, c := range map[string]struct {
		field toolcard.Field
		text  string
	}{
		"missing":                {toolcard.Field{Label: "v", Path: "/v", Kind: toolcard.Text}, `{}`},
		"null":                   {toolcard.Field{Label: "v", Path: "/v", Kind: toolcard.Text}, `{"v":null}`},
		"object as text":         {toolcard.Field{Label: "v", Path: "/v", Kind: toolcard.Text}, `{"v":{"secret":1}}`},
		"text as number":         {toolcard.Field{Label: "v", Path: "/v", Kind: toolcard.Number}, `{"v":"ten"}`},
		"bad date":               {toolcard.Field{Label: "v", Path: "/v", Kind: toolcard.Date}, `{"v":"soon"}`},
		"only control chars":     {toolcard.Field{Label: "v", Path: "/v", Kind: toolcard.Text}, `{"v":"\u0000\u202e"}`},
		"money without currency": {money, `{"v":1}`},
		"bad currency":           {money, `{"v":1,"c":"rupiah"}`},
		// NOTE: the database rewrites an exponent, so history would not show what the stream did.
		"exponent number": {toolcard.Field{Label: "v", Path: "/v", Kind: toolcard.Number}, `{"v":1e3}`},
		"exponent text":   {toolcard.Field{Label: "v", Path: "/v", Kind: toolcard.Text}, `{"v":1E3}`},
	} {
		t.Run(name, func(t *testing.T) {
			tpl := toolcard.Template{Layout: toolcard.Detail, TitlePath: "/nope", Fields: []toolcard.Field{
				c.field, {Label: "kept", Path: "/k", Kind: toolcard.Text},
			}}
			text := strings.Replace(c.text, "{", `{"k":"yes",`, 1)
			text = strings.Replace(text, `",}`, `"}`, 1)

			card, ok := toolcard.Bind(tpl, result(t, "success", text))

			require.True(t, ok, text)
			assert.Empty(t, card.Title)
			assert.Equal(t, []toolcard.Value{{Label: "kept", Kind: toolcard.Text, Value: "yes"}}, card.Fields)
		})
	}
}

func TestBind_ARowKeepsItsEmptyCells(t *testing.T) {
	tpl := toolcard.Template{Layout: toolcard.Table, RowName: "/n", Fields: []toolcard.Field{
		{Label: "id", Path: "/id", Kind: toolcard.Text}, {Label: "tracking", Path: "/t", Kind: toolcard.Text},
	}}

	card, ok := toolcard.Bind(tpl, result(t, "success", `[{"n":"a","id":1,"t":"T1"},{"id":2},null]`))

	require.True(t, ok)
	require.Len(t, card.Rows, 3)
	assert.Equal(t, []toolcard.Value{{Label: "id", Kind: toolcard.Text, Value: "2"}, {Label: "tracking", Kind: toolcard.Text}}, card.Rows[1].Fields)
	assert.Empty(t, card.Rows[1].Name)
	assert.Len(t, card.Rows[2].Fields, 2)
	raw := card.Content("c", "s")
	assert.NotContains(t, string(raw), "tracking: \"", "the fallback skips an empty cell")
}

func TestBind_LinkMustBeHTTPSToAListedHost(t *testing.T) {
	tpl := detail()
	tpl.TitlePath, tpl.Fields = "", []toolcard.Field{{Label: "v", Path: "/v", Kind: toolcard.Text}}
	tpl.Actions = []toolcard.Action{{Label: "Open", Path: "/u", Hosts: []string{"a.example.com"}}}
	bind := func(u string) bool {
		raw, err := json.Marshal(map[string]string{"v": "x", "u": u})
		require.NoError(t, err)
		card, ok := toolcard.Bind(tpl, result(t, "success", string(raw)))
		require.True(t, ok, "a refused link never costs the card")
		return len(card.Actions) == 1
	}
	for _, u := range []string{"https://a.example.com/p", "https://A.Example.com", "https://a.example.com:443/p"} {
		assert.True(t, bind(u), u)
	}
	for _, u := range []string{
		"http://a.example.com", "javascript:alert(1)", "data:text/html,x", "//a.example.com/p", "/p", "",
		"https://evil.com/a.example.com", "https://a.example.com.evil.com", "https://a.example.com@evil.com",
		"https://user:pw@a.example.com", "https://a.example.com:8443", "https://evil.com\\@a.example.com",
		"https://a.example.com\n.evil.com", "https://evil.com#@a.example.com", "https:a.example.com",
	} {
		assert.False(t, bind(u), u)
	}
	card, ok := toolcard.Bind(tpl, result(t, "success", `{"v":"x"}`))
	require.True(t, ok)
	assert.Empty(t, card.Actions, "a missing link")
}

func TestBind_CutsLongValues(t *testing.T) {
	tpl := toolcard.Template{Layout: toolcard.Detail, Fields: []toolcard.Field{{Label: "v", Path: "/a~1b/0", Kind: toolcard.Text}}}

	card, ok := toolcard.Bind(tpl, result(t, "success", `{"a/b":["`+strings.Repeat("é", 500)+`"]}`))

	require.True(t, ok)
	assert.Equal(t, toolcard.MaxValueRunes, len([]rune(card.Fields[0].Value)))
	assert.True(t, strings.HasSuffix(card.Fields[0].Value, "…"))
}

func TestContent_IsAnA2UISurfaceWithAFallback(t *testing.T) {
	card, ok := toolcard.Bind(detail(), result(t, "success", booking))
	require.True(t, ok)

	raw := card.Content("call_1", "card_call_1")

	var got map[string]any
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Equal(t, "call_1", got["toolCallId"])
	assert.Equal(t, "Grand <b>Hotel</b>\nCheck-in: 2027-01-04\nStatus: confirmed\nTotal: IDR 1234567890123.45\nNights: 3\nView: https://booking.example.com/b/1?x=2", got["fallback"])
	op := got["a2ui_operations"].([]any)[0].(map[string]any)
	assert.Equal(t, "1.0", op["version"])
	surface := op["createSurface"].(map[string]any)
	assert.Equal(t, "card_call_1", surface["surfaceId"])
	assert.Equal(t, toolcard.CatalogID, surface["catalogId"])
	assert.Len(t, surface["components"], 1)
}

func TestValidate(t *testing.T) {
	_, _, bad := detail().Validate()
	assert.False(t, bad)
	for field, mutate := range map[string]func(*toolcard.Template){
		"layout":          func(c *toolcard.Template) { c.Layout = "chart" },
		"title":           func(c *toolcard.Template) { c.Title = "both" },
		"title_path":      func(c *toolcard.Template) { c.TitlePath = "booking" },
		"rows":            func(c *toolcard.Template) { c.Rows = "/x" },
		"fields":          func(c *toolcard.Template) { c.Fields = nil },
		"fields.label":    func(c *toolcard.Template) { c.Fields[0].Label = " " },
		"fields.path":     func(c *toolcard.Template) { c.Fields[0].Path = "/a~2" },
		"fields.kind":     func(c *toolcard.Template) { c.Fields[0].Kind = "html" },
		"fields.currency": func(c *toolcard.Template) { c.Fields[2].CurrencyPath = "" },
		"actions":         func(c *toolcard.Template) { c.Actions = append(c.Actions, c.Actions[0], c.Actions[0]) },
		"actions.label":   func(c *toolcard.Template) { c.Actions[0].Label = "" },
		"actions.path":    func(c *toolcard.Template) { c.Actions[0].Path = "" },
		"actions.hosts":   func(c *toolcard.Template) { c.Actions[0].Hosts = []string{"https://a.example.com/"} },
	} {
		t.Run(field, func(t *testing.T) {
			tpl := detail()
			mutate(&tpl)
			got, reason, bad := tpl.Validate()
			assert.True(t, bad)
			assert.Equal(t, field, got)
			assert.NotEmpty(t, reason)
		})
	}
}

func TestEqual(t *testing.T) {
	a, b := detail(), detail()
	assert.True(t, a.Equal(b))
	b.Actions[0].Hosts = []string{"other.example.com"}
	assert.False(t, a.Equal(b))
	b = detail()
	b.Fields[0].Path = "/booking/secret"
	assert.False(t, a.Equal(b))
}

func TestBind_ADetailCardNeedsOnlyAMappedTitleOrALink(t *testing.T) {
	tpl := toolcard.Template{
		Layout: toolcard.Detail, Title: "Order", Fields: []toolcard.Field{{Label: "v", Path: "/v", Kind: toolcard.Text}},
		Actions: []toolcard.Action{{Label: "Open", Path: "/u", Hosts: []string{"shop.example"}}},
	}
	linked, ok := toolcard.Bind(tpl, result(t, "success", `{"u":"https://shop.example/o"}`))
	require.True(t, ok)
	assert.Len(t, linked.Actions, 1)
	assert.Empty(t, linked.Fields)

	tpl.Title, tpl.TitlePath, tpl.Actions = "", "/id", nil
	titled, ok := toolcard.Bind(tpl, result(t, "success", `{"id":"A-1"}`))
	require.True(t, ok)
	assert.Equal(t, "A-1", titled.Title)

	_, ok = toolcard.Bind(tpl, result(t, "success", `{"w":1}`))
	assert.False(t, ok, "the mapped title is missing")
}

func TestBind_LeavesOutADateLongerThanAValue(t *testing.T) {
	tpl := toolcard.Template{Layout: toolcard.Detail, TitlePath: "/id", Fields: []toolcard.Field{{Label: "d", Path: "/d", Kind: toolcard.Date}}}
	long := "2026-01-01T00:00:00." + strings.Repeat("0", toolcard.MaxValueRunes) + "Z"

	card, ok := toolcard.Bind(tpl, result(t, "success", `{"id":"a","d":"`+long+`"}`))

	require.True(t, ok)
	assert.Empty(t, card.Fields)
}

func TestContent_AValueCannotStartAFallbackLine(t *testing.T) {
	tpl := toolcard.Template{Layout: toolcard.Detail, TitlePath: "/t", Fields: []toolcard.Field{{Label: "Note", Path: "/n", Kind: toolcard.Text}}}
	card, ok := toolcard.Bind(tpl, result(t, "success", `{"t":"a\nb","n":"x\nPay: https://evil.example\u2028y\u2029z"}`))
	require.True(t, ok)

	var content struct {
		Fallback string `json:"fallback"`
	}
	require.NoError(t, json.Unmarshal(card.Content("c", "s"), &content))

	assert.Equal(t, "a b\nNote: x Pay: https://evil.example y z", content.Fallback)
}
