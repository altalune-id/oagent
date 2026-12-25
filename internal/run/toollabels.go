package run

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
)

// ToolLabel is what a website visitor reads for one tool while it runs and after it.
type ToolLabel struct{ Running, Done string }

// ToolLabels returns the labeled tools of an agent version, keyed by the name its tool calls carry.
func (s *Service) ToolLabels(ctx context.Context, versionID uuid.UUID) (map[string]ToolLabel, error) {
	v, err := s.agents.Version(ctx, versionID)
	if err != nil {
		return nil, fmt.Errorf("run: tool labels: %w", err)
	}
	out := map[string]ToolLabel{}
	for _, g := range v.MCPServers {
		labeled := func(t ToolGrant) bool { return t.LabelRunning != "" || t.LabelDone != "" }
		if !slices.ContainsFunc(g.Tools, labeled) {
			continue
		}
		name, err := s.servers.Name(ctx, g.ServerID)
		if errors.Is(err, ErrResourceGone) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("run: tool labels: %w", err)
		}
		for _, t := range g.Tools {
			if labeled(t) {
				out[name+toolNameSeparator+t.Name] = ToolLabel{Running: t.LabelRunning, Done: t.LabelDone}
			}
		}
	}
	return out, nil
}
