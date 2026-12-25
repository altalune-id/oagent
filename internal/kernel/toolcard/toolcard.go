// Package toolcard is the card a tool result is shown as: the template on a tool grant, and the one function that fills it.
package toolcard

import (
	"bytes"
	"encoding/json"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"altalune.id/oagent/apperror"
)

// CatalogID names the card components a client must know to draw a surface.
const CatalogID = "urn:oagent:cards:v1"

// Layout is how a card arranges its values.
type Layout string

// The layouts.
const (
	Detail Layout = "detail"
	List   Layout = "list"
	Table  Layout = "table"
)

// Kind is what a field's value is.
type Kind string

// The field kinds.
const (
	Text   Kind = "text"
	Date   Kind = "date"
	Badge  Kind = "badge"
	Number Kind = "number"
	Money  Kind = "money"
)

// Field maps one value; Path is a JSON Pointer from the result, or from the row in a list or table.
type Field struct {
	Label        string `json:"label"`
	Path         string `json:"path"`
	Kind         Kind   `json:"kind"`
	Currency     string `json:"currency,omitempty"`
	CurrencyPath string `json:"currency_path,omitempty"`
}

// Action is a link the card offers; its URL comes from the result and must be on one of Hosts.
type Action struct {
	Label string   `json:"label"`
	Path  string   `json:"path"`
	Hosts []string `json:"hosts"`
}

// Template is the card designed for one tool.
type Template struct {
	Layout    Layout   `json:"layout"`
	Title     string   `json:"title,omitempty"`
	TitlePath string   `json:"title_path,omitempty"`
	Rows      string   `json:"rows,omitempty"`
	RowName   string   `json:"row_name,omitempty"`
	Empty     string   `json:"empty,omitempty"`
	Fields    []Field  `json:"fields"`
	Actions   []Action `json:"actions,omitempty"`
}

// Value is one filled field; every value travels as a string, so a number keeps the digits the tool sent.
type Value struct {
	Label    string `json:"label"`
	Kind     Kind   `json:"kind"`
	Value    string `json:"value"`
	Currency string `json:"currency,omitempty"`
}

// Row is one filled row of a list or table.
type Row struct {
	Name   string  `json:"name,omitempty"`
	Fields []Value `json:"fields"`
}

// Link is a filled action.
type Link struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	URL   string `json:"url"`
	Host  string `json:"host"`
}

// Card is the filled root component of a surface; nothing of the result is in it but what the template maps.
type Card struct {
	ID        string   `json:"id"`
	Component string   `json:"component"`
	Title     string   `json:"title,omitempty"`
	Fields    []Value  `json:"fields,omitempty"`
	Columns   []string `json:"columns,omitempty"`
	Rows      []Row    `json:"rows,omitempty"`
	More      int      `json:"more,omitempty"`
	Empty     string   `json:"empty,omitempty"`
	Actions   []Link   `json:"actions,omitempty"`
}

var (
	currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)
	decimalRe  = regexp.MustCompile(`^-?(0|[1-9]\d*)(\.\d+)?$`)
	hostRe     = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
	pointerRe  = regexp.MustCompile(`^(/([^~/]|~[01])*)+$`)
)

// Equal reports whether t and o are the same template.
func (t Template) Equal(o Template) bool {
	return t.Layout == o.Layout && t.Title == o.Title && t.TitlePath == o.TitlePath && t.Rows == o.Rows &&
		t.RowName == o.RowName && t.Empty == o.Empty && slices.Equal(t.Fields, o.Fields) &&
		slices.EqualFunc(t.Actions, o.Actions, func(a, b Action) bool {
			return a.Label == b.Label && a.Path == b.Path && slices.Equal(a.Hosts, b.Hosts)
		})
}

// Validate names the first field of the template that is wrong, and why.
func (t Template) Validate() (field string, reason apperror.FieldReason, bad bool) {
	no := func(field string, reason apperror.FieldReason) (string, apperror.FieldReason, bool) {
		return field, reason, true
	}
	flat := t.Layout == Detail
	switch {
	case t.Layout != Detail && t.Layout != List && t.Layout != Table:
		return no("layout", apperror.FieldInvalid)
	case t.Title != "" && t.TitlePath != "":
		return no("title", apperror.FieldInvalid)
	case utf8.RuneCountInString(t.Title) > MaxLabelRunes:
		return no("title", apperror.FieldTooLong)
	case t.TitlePath != "" && !validPath(t.TitlePath):
		return no("title_path", apperror.FieldInvalidFormat)
	case flat && (t.Rows != "" || t.RowName != "" || t.Empty != ""):
		return no("rows", apperror.FieldNotAllowed)
	case t.Rows != "" && !validPath(t.Rows):
		return no("rows", apperror.FieldInvalidFormat)
	case t.RowName != "" && !validPath(t.RowName):
		return no("row_name", apperror.FieldInvalidFormat)
	case utf8.RuneCountInString(t.Empty) > MaxValueRunes:
		return no("empty", apperror.FieldTooLong)
	case len(t.Fields) == 0:
		return no("fields", apperror.FieldRequired)
	case len(t.Fields) > MaxFields:
		return no("fields", apperror.FieldTooMany)
	case len(t.Actions) > MaxActions:
		return no("actions", apperror.FieldTooMany)
	}
	for _, f := range t.Fields {
		switch {
		case strings.TrimSpace(f.Label) == "":
			return no("fields.label", apperror.FieldRequired)
		case utf8.RuneCountInString(f.Label) > MaxLabelRunes:
			return no("fields.label", apperror.FieldTooLong)
		case !validPath(f.Path):
			return no("fields.path", apperror.FieldInvalidFormat)
		case f.Kind != Text && f.Kind != Date && f.Kind != Badge && f.Kind != Number && f.Kind != Money:
			return no("fields.kind", apperror.FieldInvalid)
		case f.Kind != Money && (f.Currency != "" || f.CurrencyPath != ""):
			return no("fields.currency", apperror.FieldNotAllowed)
		case f.Kind == Money && (f.Currency == "") == (f.CurrencyPath == ""):
			return no("fields.currency", apperror.FieldRequired)
		case f.Currency != "" && !currencyRe.MatchString(f.Currency):
			return no("fields.currency", apperror.FieldInvalidFormat)
		case f.CurrencyPath != "" && !validPath(f.CurrencyPath):
			return no("fields.currency", apperror.FieldInvalidFormat)
		}
	}
	for _, a := range t.Actions {
		switch {
		case strings.TrimSpace(a.Label) == "":
			return no("actions.label", apperror.FieldRequired)
		case utf8.RuneCountInString(a.Label) > MaxLabelRunes:
			return no("actions.label", apperror.FieldTooLong)
		case !validPath(a.Path):
			return no("actions.path", apperror.FieldInvalidFormat)
		case len(a.Hosts) == 0:
			return no("actions.hosts", apperror.FieldRequired)
		case len(a.Hosts) > MaxHosts:
			return no("actions.hosts", apperror.FieldTooMany)
		case slices.ContainsFunc(a.Hosts, func(h string) bool { return len(h) > 253 || !hostRe.MatchString(h) }):
			return no("actions.hosts", apperror.FieldInvalidFormat)
		}
	}
	return "", "", false
}

func validPath(p string) bool { return len(p) <= MaxPathBytes && pointerRe.MatchString(p) }

// Bind fills t from one tool result, `{"status","content"}`, leaving out what does not fit; false means nothing is left to show.
func Bind(t Template, result json.RawMessage) (Card, bool) {
	// SECURITY: a template stored by any route is checked again, so a bad one draws nothing.
	if _, _, bad := t.Validate(); bad {
		return Card{}, false
	}
	doc, ok := document(result)
	if !ok {
		return Card{}, false
	}
	card := Card{ID: "root", Title: plain(t.Title, MaxLabelRunes)}
	if t.TitlePath != "" {
		card.Title = textAt(doc, t.TitlePath)
	}
	for _, a := range t.Actions {
		// NOTE: a link that is missing or refused is left out, never shown dead.
		if link, ok := linkAt(doc, a); ok {
			card.Actions = append(card.Actions, link)
		}
	}
	if t.Layout == Detail {
		card.Component = "DetailCard"
		for _, v := range values(doc, t.Fields) {
			if v.Value != "" {
				card.Fields = append(card.Fields, v)
			}
		}
		titled := t.TitlePath != "" && card.Title != ""
		return card, titled || len(card.Fields) > 0 || len(card.Actions) > 0
	}
	card.Component = "ListCard"
	if t.Layout == Table {
		card.Component = "TableCard"
		for _, f := range t.Fields {
			card.Columns = append(card.Columns, plain(f.Label, MaxLabelRunes))
		}
	}
	at, ok := lookup(doc, t.Rows)
	rows, isArray := at.([]any)
	if !ok || !isArray {
		return Card{}, false
	}
	if len(rows) == 0 {
		card.Empty = plain(t.Empty, MaxValueRunes)
	}
	card.More = max(len(rows)-MaxRows, 0)
	filled := false
	for _, r := range rows[:len(rows)-card.More] {
		row := Row{Fields: values(r, t.Fields)}
		if t.RowName != "" {
			row.Name = textAt(r, t.RowName)
		}
		filled = filled || row.Name != "" || slices.ContainsFunc(row.Fields, func(v Value) bool { return v.Value != "" })
		card.Rows = append(card.Rows, row)
	}
	return card, filled || (len(rows) == 0 && card.Empty != "")
}

// NOTE: only a successful call with exactly one block holding a JSON object or array has a document.
func document(result json.RawMessage) (any, bool) {
	if len(result) > 2*MaxResultBytes {
		return nil, false
	}
	var res struct {
		Status  string `json:"status"`
		Content []struct {
			Text *string         `json:"text"`
			JSON json.RawMessage `json:"json"`
		} `json:"content"`
	}
	if json.Unmarshal(result, &res) != nil || res.Status != "success" || len(res.Content) != 1 {
		return nil, false
	}
	raw := []byte(res.Content[0].JSON)
	if text := res.Content[0].Text; text != nil {
		raw = []byte(*text)
	}
	if len(raw) > MaxResultBytes {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var doc any
	if dec.Decode(&doc) != nil {
		return nil, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, false
	}
	switch doc.(type) {
	case map[string]any, []any:
		return doc, true
	}
	return nil, false
}

func lookup(doc any, path string) (any, bool) {
	if path == "" {
		return doc, true
	}
	for part := range strings.SplitSeq(path[1:], "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		switch node := doc.(type) {
		case map[string]any:
			next, ok := node[part]
			if !ok {
				return nil, false
			}
			doc = next
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(node) || strconv.Itoa(i) != part {
				return nil, false
			}
			doc = node[i]
		default:
			return nil, false
		}
	}
	return doc, true
}

func scalar(v any) (string, bool) {
	switch s := v.(type) {
	case string:
		return s, true
	case json.Number:
		return s.String(), decimalRe.MatchString(s.String())
	case bool:
		return strconv.FormatBool(s), true
	}
	return "", false
}

func textAt(doc any, path string) string {
	at, ok := lookup(doc, path)
	if !ok {
		return ""
	}
	s, ok := scalar(at)
	if !ok {
		return ""
	}
	return plain(s, MaxValueRunes)
}

// NOTE: one value per field, so a row's cells stay under their columns; a value that does not fit is empty.
func values(doc any, fields []Field) []Value {
	out := make([]Value, 0, len(fields))
	for _, f := range fields {
		v := Value{Label: plain(f.Label, MaxLabelRunes), Kind: f.Kind, Currency: f.Currency}
		at, _ := lookup(doc, f.Path)
		switch f.Kind {
		case Number, Money:
			// NOTE: the digits are passed on as written; a float would round them.
			var digits string
			switch n := at.(type) {
			case json.Number:
				digits = n.String()
			case string:
				digits = n
			}
			if len(digits) <= MaxValueRunes && decimalRe.MatchString(digits) {
				v.Value = digits
			}
		case Date:
			if s, _ := at.(string); len(s) <= MaxValueRunes && isDate(s) {
				v.Value = s
			}
		default:
			if s, ok := scalar(at); ok {
				v.Value = plain(s, MaxValueRunes)
			}
		}
		if f.CurrencyPath != "" {
			code, _ := lookup(doc, f.CurrencyPath)
			if v.Currency, _ = code.(string); !currencyRe.MatchString(v.Currency) {
				v.Currency, v.Value = "", ""
			}
		}
		out = append(out, v)
	}
	return out
}

func isDate(s string) bool {
	for _, layout := range []string{time.DateOnly, time.RFC3339Nano} {
		if _, err := time.Parse(layout, s); err == nil {
			return true
		}
	}
	return false
}

// SECURITY: the link is judged on its parsed parts, and what is sent is the parsed link written out again.
func linkAt(doc any, a Action) (Link, bool) {
	at, _ := lookup(doc, a.Path)
	raw, ok := at.(string)
	if !ok || len(raw) > MaxURLBytes || strings.ContainsFunc(raw, func(r rune) bool { return r <= ' ' || r == '\\' || r > '~' }) {
		return Link{}, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" {
		return Link{}, false
	}
	host := strings.ToLower(u.Hostname())
	if u.Port() != "" && u.Port() != "443" || !slices.Contains(a.Hosts, host) {
		return Link{}, false
	}
	u.Host = host
	return Link{Kind: "open_url", Label: plain(a.Label, MaxLabelRunes), URL: u.String(), Host: host}, true
}

// SECURITY: values stay plain text; control and direction characters that could disguise them are dropped.
func plain(s string, limit int) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r)) {
			return -1
		}
		return r
	}, s))
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit-1]) + "…"
}

// Content is the ACTIVITY_SNAPSHOT content of the card: an A2UI v1.0 surface, with a plain text fallback beside it.
func (c Card) Content(toolCallID, surfaceID string) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{
		"toolCallId": toolCallID,
		"fallback":   c.fallback(),
		"a2ui_operations": []any{map[string]any{
			"version": "1.0",
			"createSurface": map[string]any{
				"surfaceId": surfaceID, "catalogId": CatalogID, "components": []Card{c},
			},
		}},
	})
	return raw
}

//nolint:gochecknoglobals // a fixed replacer.
var oneLine = strings.NewReplacer("\n", " ", "\u2028", " ", "\u2029", " ")

func (c Card) fallback() string {
	var lines []string
	add := func(s string) {
		if s != "" {
			// SECURITY: a value cannot start a line of its own, so it cannot pass for another field or a link.
			lines = append(lines, oneLine.Replace(s))
		}
	}
	value := func(v Value) string {
		if v.Currency != "" {
			return v.Label + ": " + v.Currency + " " + v.Value
		}
		return v.Label + ": " + v.Value
	}
	add(c.Title)
	for _, v := range c.Fields {
		add(value(v))
	}
	for _, r := range c.Rows {
		parts := make([]string, 0, len(r.Fields)+1)
		if r.Name != "" {
			parts = append(parts, r.Name)
		}
		for _, v := range r.Fields {
			if v.Value != "" {
				parts = append(parts, value(v))
			}
		}
		add(strings.Join(parts, ", "))
	}
	if c.More > 0 {
		add("+" + strconv.Itoa(c.More))
	}
	add(c.Empty)
	for _, l := range c.Actions {
		add(l.Label + ": " + l.URL)
	}
	return strings.Join(lines, "\n")
}
