package agent

import (
	agentv1 "altalune.id/oagent/gen/go/agent/v1"
	"altalune.id/oagent/internal/kernel/toolcard"
)

func cardToProto(c *toolcard.Template) *agentv1.ToolCard {
	if c == nil {
		return nil
	}
	out := &agentv1.ToolCard{
		Layout: string(c.Layout), Title: c.Title, TitlePath: c.TitlePath, Rows: c.Rows, RowName: c.RowName, Empty: c.Empty,
	}
	for _, f := range c.Fields {
		out.Fields = append(out.Fields, &agentv1.ToolCardField{
			Label: f.Label, Path: f.Path, Kind: string(f.Kind), Currency: f.Currency, CurrencyPath: f.CurrencyPath,
		})
	}
	for _, a := range c.Actions {
		out.Actions = append(out.Actions, &agentv1.ToolCardAction{Label: a.Label, Path: a.Path, Hosts: a.Hosts})
	}
	return out
}

func cardFromProto(c *agentv1.ToolCard) *toolcard.Template {
	if c == nil {
		return nil
	}
	out := &toolcard.Template{
		Layout: toolcard.Layout(c.GetLayout()), Title: c.GetTitle(), TitlePath: c.GetTitlePath(),
		Rows: c.GetRows(), RowName: c.GetRowName(), Empty: c.GetEmpty(),
	}
	for _, f := range c.GetFields() {
		out.Fields = append(out.Fields, toolcard.Field{
			Label: f.GetLabel(), Path: f.GetPath(), Kind: toolcard.Kind(f.GetKind()),
			Currency: f.GetCurrency(), CurrencyPath: f.GetCurrencyPath(),
		})
	}
	for _, a := range c.GetActions() {
		out.Actions = append(out.Actions, toolcard.Action{Label: a.GetLabel(), Path: a.GetPath(), Hosts: a.GetHosts()})
	}
	return out
}
