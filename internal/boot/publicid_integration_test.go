//go:build integration

package boot

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	orgv1connect "altalune.id/oagent/gen/go/org/v1/orgv1connect"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/permission"
)

var uuidShaped = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

func fillProbe(msg *dynamicpb.Message) {
	fields := msg.Descriptor().Fields()
	for i := range fields.Len() {
		fd := fields.Get(i)
		if msg.Has(fd) {
			continue
		}
		switch {
		case fd.IsList() && fd.Name() == "event_types":
			list := msg.Mutable(fd).List()
			list.Append(protoreflect.ValueOfString("agent.created"))
		case fd.IsList() && fd.Name() == "permissions":
			list := msg.Mutable(fd).List()
			list.Append(protoreflect.ValueOfString("agent:read"))
		case fd.IsList() && fd.Name() == "scopes":
			list := msg.Mutable(fd).List()
			list.Append(protoreflect.ValueOfString("agent:read"))
		case fd.Kind() == protoreflect.StringKind && !fd.IsList():
			if v, ok := probeStrings[fd.Name()]; ok {
				msg.Set(fd, protoreflect.ValueOfString(v))
			}
			if fd.Name() == "name" && msg.Descriptor().FullName() == "mcpserver.v1.CreateMcpServerRequest" {
				msg.Set(fd, protoreflect.ValueOfString("probe-"+strconv.FormatInt(time.Now().UnixNano(), 36)))
			}
			if fd.Name() == "kind" && msg.Descriptor().FullName() == "thread.v1.ListThreadsRequest" {
				msg.Set(fd, protoreflect.ValueOfString("try"))
			}
			if fd.Name() == "slug" {
				msg.Set(fd, protoreflect.ValueOfString("probe-"+strconv.FormatInt(time.Now().UnixNano(), 10)))
			}
		case fd.Kind() == protoreflect.BoolKind && (fd.Name() == "all_projects" || fd.Name() == "active"):
			msg.Set(fd, protoreflect.ValueOfBool(true))
		case fd.Kind() == protoreflect.MessageKind && fd.Name() == "expires_at":
			msg.Set(fd, protoreflect.ValueOfMessage(timestamppb.New(time.Now().Add(time.Hour)).ProtoReflect()))
		case fd.Kind() == protoreflect.MessageKind && fd.Name() == "config":
			msg.Set(fd, protoreflect.ValueOfMessage(msg.NewField(fd).Message()))
		case fd.Kind() == protoreflect.EnumKind && !fd.IsList():
			msg.Set(fd, protoreflect.ValueOfEnum(fd.Enum().Values().Get(1).Number()))
		case fd.Kind() == protoreflect.Int32Kind && fd.Name() == "timeout_ms":
			msg.Set(fd, protoreflect.ValueOfInt32(5000))
		case fd.Kind() == protoreflect.Int64Kind && fd.Name() == "size_bytes":
			msg.Set(fd, protoreflect.ValueOfInt64(100))
		case fd.Kind() == protoreflect.Int64Kind && fd.Name() == "price_per_call_micros":
			msg.Set(fd, protoreflect.ValueOfInt64(0))
		case fd.IsList() && fd.Name() == "models":
			list := msg.Mutable(fd).List()
			model := list.NewElement()
			model.Message().Set(model.Message().Descriptor().Fields().ByName("id"), protoreflect.ValueOfString("m"))
			list.Append(model)
		}
	}
}

const probeUUID = "7b2a4c1e-0000-4000-8000-0000000000aa"

var probeStrings = map[protoreflect.Name]string{
	"name": "Probe", "description": "probe", "url": "https://example.com/probe", "base_url": "https://example.com/v1",
	"api_key": "sk-probe", "openwa_org": probeUUID, "openwa_project": probeUUID, "org": probeUUID, "project": probeUUID, "device_id": "dev_V1StGXR8Z5jdHi6B",
	"signing_secret": "whsec_probe", "device_key": "owk_probe",
	"email": "probe@example.com", "role": "member", "kind": "org",
	"seed_url": "https://example.com/docs", "filename": "probe.pdf", "content_type": "application/pdf", "model": "m", "query": "probe",
	"host": "api.example.com", "header": "x-probe", "value": "probe", "catalog_id": "yasaku",
}

func (f *apiFixture) callForResponse(
	t *testing.T, procedure string, method protoreflect.MethodDescriptor, msg *dynamicpb.Message, header, value string,
) (*dynamicpb.Message, error) {
	t.Helper()
	client := connect.NewClient[dynamicpb.Message, dynamicpb.Message](http.DefaultClient, f.url+procedure,
		connect.WithSchema(method),
		connect.WithResponseInitializer(func(_ connect.Spec, out any) error {
			if m, ok := out.(*dynamicpb.Message); ok {
				*m = *dynamicpb.NewMessage(method.Output())
			}
			return nil
		}))
	req := connect.NewRequest(msg)
	req.Header().Set(header, value)
	resp, err := client.CallUnary(t.Context(), req)
	if err != nil {
		return nil, err
	}
	return resp.Msg, nil
}

func errorText(t *testing.T, err error) string {
	t.Helper()
	var b strings.Builder
	b.WriteString(err.Error())
	if cerr, ok := errors.AsType[*connect.Error](err); ok {
		for _, d := range cerr.Details() {
			if v, derr := d.Value(); derr == nil {
				b.WriteString(protojson.Format(v))
			}
		}
	}
	return b.String()
}

// No RPC answers with a UUID, as a caller who can see org B's data.
func TestPublicIDs_NoRPCAnswersWithAUUID(t *testing.T) {
	f := newAPIFixture(t)
	s := seedReach(t, f)
	cookie, owner, _ := f.personCookieIn(t, s.orgB, "b-owner@example.com", member.RoleOwner)
	_, err := f.svcs.Orgs.Update(session.PrincipalInto(t.Context(), owner), s.orgB, "Org B renamed", "org-b")
	require.NoError(t, err, "an audit row with a person as actor, so ListOrgActivity answers with one")
	table := permission.Table()
	var answered []string
	for _, proc := range reachOrder() {
		method, msg, _ := s.request(t, proc)
		fillProbe(msg)
		resp, err := f.callForResponse(t, proc, method, msg, "Cookie", cookie)
		var body string
		if err != nil {
			body = errorText(t, err)
		} else {
			raw, merr := protojson.Marshal(resp)
			require.NoError(t, merr)
			body = string(raw)
			answered = append(answered, proc)
		}
		assert.Empty(t, uuidShaped.FindAllString(body, -1), "%s answered with a UUID: %s", proc, body)
		if proc == orgv1connect.OrgServiceListOrgActivityProcedure {
			assert.Contains(t, body, `"actorKind":"user"`, "the activity holds the rename")
		}
	}
	for _, proc := range reachOrder() {
		if !slices.ContainsFunc(table[proc], func(p string) bool { return !strings.HasSuffix(p, ":read") }) {
			assert.Contains(t, answered, proc, "a read must succeed, or its response is never checked")
		}
	}
	assert.Greater(t, len(answered), len(table)/2, "most RPCs must succeed for the check to mean anything: %v", answered)
}
