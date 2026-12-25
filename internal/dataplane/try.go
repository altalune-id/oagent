package dataplane

import (
	"net/http"

	"altalune.id/oagent/apperror"
)

var errNoSession = apperror.New(apperror.CodeUnauthenticated, "Sign in to try the agent")

// TryRoutes are the console Try it routes keyed "METHOD /path"; the caller mounts them behind the session and cross-origin checks.
func (h *Handler) TryRoutes() map[string]http.Handler {
	return map[string]http.Handler{
		"POST /agents/{agent}/try/runs":                     h.postRuns(memberDoor{h}),
		"POST /agents/{agent}/try/runs/{run}/cancel":        h.cancelRun(memberDoor{h}),
		"GET /agents/{agent}/try/threads/{thread}/messages": h.getMessages(memberDoor{h}),
	}
}
