package widget

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestCodec_VisitorIdentity(t *testing.T) {
	c := testCodec(testSecret)
	w := uuid.New()
	base := c.visitorIdentity(w, VisitorSigned, "customer-7", "")

	assert.Regexp(t, `^[A-Za-z0-9_-]{43}$`, base)
	assert.Equal(t, base, c.visitorIdentity(w, VisitorSigned, "customer-7", ""))
	for name, other := range map[string]string{
		"another widget":       c.visitorIdentity(uuid.New(), VisitorSigned, "customer-7", ""),
		"another kind":         c.visitorIdentity(w, VisitorAnonymous, "customer-7", ""),
		"another value":        c.visitorIdentity(w, VisitorSigned, "customer-8", ""),
		"an actor":             c.visitorIdentity(w, VisitorSigned, "customer-7", "a"),
		"another state secret": testCodec(testSecret+"x").visitorIdentity(w, VisitorSigned, "customer-7", ""),
	} {
		assert.NotEqual(t, base, other, name)
	}
	assert.NotEqual(t, c.visitorIdentity(w, VisitorSigned, "ab", "c"), c.visitorIdentity(w, VisitorSigned, "a", "bc"),
		"the parts cannot run into each other")
}
