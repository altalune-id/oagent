package run

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/toolcard"
)

// ToolLabel is what a website visitor reads for one tool while it runs and after it.
type ToolLabel struct{ Running, Done string }

// ToolLabels returns the labeled tools of an agent version, keyed by the name its tool calls carry.
func (s *Service) ToolLabels(ctx context.Context, versionID uuid.UUID) (map[string]ToolLabel, error) {
	tools, err := s.toolsWith(ctx, versionID, func(t ToolGrant) bool { return t.LabelRunning != "" || t.LabelDone != "" })
	if err != nil {
		return nil, fmt.Errorf("run: tool labels: %w", err)
	}
	out := make(map[string]ToolLabel, len(tools))
	for name, t := range tools {
		out[name] = ToolLabel{Running: t.LabelRunning, Done: t.LabelDone}
	}
	return out, nil
}

// ToolCards returns an agent version's card templates by tool call name; visitorsOnly leaves out tools a restricted visitor may not use.
func (s *Service) ToolCards(ctx context.Context, versionID uuid.UUID, visitorsOnly bool) (map[string]toolcard.Template, error) {
	tools, err := s.toolsWith(ctx, versionID, func(t ToolGrant) bool { return t.Card != nil && (t.Visitors || !visitorsOnly) })
	if err != nil {
		return nil, fmt.Errorf("run: tool cards: %w", err)
	}
	out := make(map[string]toolcard.Template, len(tools))
	for name, t := range tools {
		out[name] = *t.Card
	}
	return out, nil
}

func (s *Service) toolsWith(ctx context.Context, versionID uuid.UUID, want func(ToolGrant) bool) (map[string]ToolGrant, error) {
	v, err := s.agents.Version(ctx, versionID)
	if err != nil {
		return nil, err
	}
	out := map[string]ToolGrant{}
	for _, g := range v.MCPServers {
		if !slices.ContainsFunc(g.Tools, want) {
			continue
		}
		name, err := s.servers.Name(ctx, g.ServerID)
		if errors.Is(err, ErrResourceGone) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, t := range g.Tools {
			if want(t) {
				out[name+toolNameSeparator+t.Name] = t
			}
		}
	}
	return out, nil
}
