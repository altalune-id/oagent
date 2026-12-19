package admin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/admin"
	"altalune.id/oagent/internal/kernel/limits"
)

type memStore struct {
	plan      map[[2]string]int64
	overrides map[limits.Subject]map[limits.Key]int64
}

func newMemStore() *memStore {
	return &memStore{plan: map[[2]string]int64{}, overrides: map[limits.Subject]map[limits.Key]int64{}}
}

func (m *memStore) Resolve(_ context.Context, key limits.Key, sub limits.Subject) (int64, bool, error) {
	if v, ok := m.overrides[sub][key]; ok {
		return v, true, nil
	}
	v, ok := m.plan[[2]string{limits.DefaultPlan, string(key)}]
	return v, ok, nil
}

func (m *memStore) Lock(context.Context, []limits.Subject) error { return nil }

func (m *memStore) SetPlan(_ context.Context, plan string, key limits.Key, v int64, _ uuid.UUID) error {
	m.plan[[2]string{plan, string(key)}] = v
	return nil
}

func (m *memStore) ClearPlan(_ context.Context, plan string, key limits.Key) error {
	delete(m.plan, [2]string{plan, string(key)})
	return nil
}

func (m *memStore) SetOverride(_ context.Context, sub limits.Subject, key limits.Key, v int64, _ uuid.UUID) error {
	if m.overrides[sub] == nil {
		m.overrides[sub] = map[limits.Key]int64{}
	}
	m.overrides[sub][key] = v
	return nil
}

func (m *memStore) ClearOverride(_ context.Context, sub limits.Subject, key limits.Key) error {
	delete(m.overrides[sub], key)
	return nil
}

func (m *memStore) ListPlan(_ context.Context, plan string) ([]limits.PlanEntry, error) {
	var out []limits.PlanEntry
	for k, v := range m.plan {
		if k[0] == plan {
			out = append(out, limits.PlanEntry{Plan: plan, Key: limits.Key(k[1]), Value: v})
		}
	}
	return out, nil
}

func (m *memStore) ListOverrides(context.Context) ([]limits.Override, error) {
	var out []limits.Override
	for sub, keys := range m.overrides {
		for k, v := range keys {
			out = append(out, limits.Override{Subject: sub, Key: k, Value: v})
		}
	}
	return out, nil
}

type refs struct {
	orgs, users, projects map[string]uuid.UUID
}

func lookup(m map[string]uuid.UUID, publicID string) (uuid.UUID, bool, error) {
	id, ok := m[publicID]
	return id, ok, nil
}

func reverse(m map[string]uuid.UUID, id uuid.UUID) (string, error) {
	for p, v := range m {
		if v == id {
			return p, nil
		}
	}
	return "", errors.New("unknown id")
}

func (r refs) OrgID(_ context.Context, p string) (uuid.UUID, bool, error)  { return lookup(r.orgs, p) }
func (r refs) UserID(_ context.Context, p string) (uuid.UUID, bool, error) { return lookup(r.users, p) }
func (r refs) ProjectID(_ context.Context, p string) (uuid.UUID, uuid.UUID, bool, error) {
	id, ok, err := lookup(r.projects, p)
	return id, uuid.Nil, ok, err
}
func (r refs) SubjectName(ctx context.Context, sub limits.Subject) (string, error) {
	for _, m := range []map[string]uuid.UUID{r.orgs, r.users, r.projects} {
		if p, err := reverse(m, sub.ID); err == nil {
			return "name of " + p, nil
		}
	}
	return "", errors.New("unknown id")
}

func (r refs) OrgPublicID(_ context.Context, id uuid.UUID) (string, error) {
	return reverse(r.orgs, id)
}
func (r refs) UserPublicID(_ context.Context, id uuid.UUID) (string, error) {
	return reverse(r.users, id)
}
func (r refs) ProjectPublicID(_ context.Context, id uuid.UUID) (string, error) {
	return reverse(r.projects, id)
}

const (
	orgPublic  = "V1StGXR8Z5jdHi6BmyT2a"
	userPublic = "U1StGXR8Z5jdHi6BmyT2a"
)

func newAdmin() *admin.Service {
	lim := limits.NewService(newMemStore(), limits.Config{Cloud: true})
	r := refs{
		orgs: map[string]uuid.UUID{orgPublic: uuid.New()}, users: map[string]uuid.UUID{userPublic: uuid.New()},
		projects: map[string]uuid.UUID{},
	}
	return admin.NewService(lim, r)
}

func run(t *testing.T, svc *admin.Service, args ...string) (string, error) {
	t.Helper()
	root := &cobra.Command{Use: "oagent", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().String("output", "text", "")
	root.AddGroup(&cobra.Group{ID: "tenancy", Title: "Tenancy:"})
	root.AddCommand(admin.NewCmd(admin.NewLimitsCmd(svc.ListLimits, svc.SetLimit, svc.UnsetLimit)))
	buf := new(bytes.Buffer)
	root.SetOut(buf)
	root.SetErr(buf)
	if !slices.Contains(args, "--output") {
		args = append([]string{"--output", "text"}, args...)
	}
	root.SetArgs(append([]string{"admin", "limits"}, args...))
	err := root.ExecuteContext(t.Context())
	return buf.String(), err
}

func limitCode(t *testing.T, err error) (apperror.Code, string) {
	t.Helper()
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok, "%v", err)
	return ae.Code(), ae.Meta()["reason"]
}

func TestAdminLimits_SetListUnset(t *testing.T) {
	svc := newAdmin()

	out, err := run(t, svc, "set", "org.projects", "7", "--org-id", orgPublic)
	require.NoError(t, err)
	assert.Contains(t, out, "org.projects for org "+orgPublic+" is now 7")

	out, err = run(t, svc, "set", "user.orgs_joined", "unlimited", "--user-id", userPublic)
	require.NoError(t, err)
	assert.Contains(t, out, "is now unlimited")

	out, err = run(t, svc, "set", "project.agents", "9", "--plan", "first")
	require.NoError(t, err)
	assert.Contains(t, out, "project.agents for plan first is now 9")

	out, err = run(t, svc, "list", "--output", "text")
	require.NoError(t, err)
	assert.Contains(t, out, "KEY")
	assert.Contains(t, out, "EFFECTIVE")
	assert.Contains(t, out, "SUBJECT_KIND")
	assert.Contains(t, out, orgPublic)
	assert.Contains(t, out, "unlimited")

	out, err = run(t, svc, "list", "--output", "json")
	require.NoError(t, err)
	var doc struct {
		Plan   string `json:"plan"`
		Limits []struct {
			Key       string `json:"key"`
			Subject   string `json:"subject"`
			Default   int64  `json:"default"`
			Plan      *int64 `json:"plan"`
			Effective int64  `json:"effective"`
		} `json:"limits"`
		Overrides []struct {
			SubjectKind string `json:"subjectKind"`
			SubjectID   string `json:"subjectId"`
			Key         string `json:"key"`
			Value       int64  `json:"value"`
		} `json:"overrides"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &doc), out)
	assert.Equal(t, "first", doc.Plan)
	assert.Len(t, doc.Limits, len(limits.Catalogue()))
	i := slices.IndexFunc(doc.Limits, func(l struct {
		Key       string `json:"key"`
		Subject   string `json:"subject"`
		Default   int64  `json:"default"`
		Plan      *int64 `json:"plan"`
		Effective int64  `json:"effective"`
	}) bool {
		return l.Key == "project.agents"
	})
	require.GreaterOrEqual(t, i, 0)
	require.NotNil(t, doc.Limits[i].Plan)
	assert.Equal(t, int64(9), *doc.Limits[i].Plan)
	assert.Equal(t, int64(9), doc.Limits[i].Effective)
	assert.Equal(t, int64(5), doc.Limits[i].Default)
	assert.Len(t, doc.Overrides, 2)
	for _, o := range doc.Overrides {
		if o.Key == "user.orgs_joined" {
			assert.Equal(t, limits.Unlimited, o.Value, "unlimited is -1")
			assert.Equal(t, userPublic, o.SubjectID)
		}
	}

	out, err = run(t, svc, "unset", "org.projects", "--org-id", orgPublic)
	require.NoError(t, err)
	assert.Contains(t, out, "org.projects for org "+orgPublic+" is now 4")
	out, err = run(t, svc, "unset", "project.agents", "--plan", "first", "--output", "json")
	require.NoError(t, err)
	assert.JSONEq(t, `{"key":"project.agents","target":"plan","targetId":"first","effective":5}`, out)

	_, err = run(t, svc, "set", "org.nope", "1", "--org-id", orgPublic)
	code, reason := limitCode(t, err)
	assert.Equal(t, apperror.CodeLimitInvalidTarget, code)
	assert.Equal(t, "unknown_key", reason)

	_, err = run(t, svc, "set", "org.projects", "1", "--plan", "pro")
	code, reason = limitCode(t, err)
	assert.Equal(t, apperror.CodeLimitInvalidTarget, code)
	assert.Equal(t, "unknown_plan", reason)

	_, err = run(t, svc, "set", "org.projects", "1", "--user-id", userPublic)
	code, reason = limitCode(t, err)
	assert.Equal(t, apperror.CodeLimitInvalidTarget, code)
	assert.Equal(t, "subject", reason)

	_, err = run(t, svc, "set", "--org-id", orgPublic, "--", "org.projects", "-3")
	code, _ = limitCode(t, err)
	assert.Equal(t, apperror.CodeValidation, code)

	_, err = run(t, svc, "set", "org.projects", "1", "--org-id", "NopeNopeNopeNopeNope1")
	code, _ = limitCode(t, err)
	assert.Equal(t, apperror.CodeNotFound, code)

	_, err = run(t, svc, "set", "org.projects", "1")
	require.Error(t, err, "one target flag is required")
	_, err = run(t, svc, "set", "org.projects", "1", "--plan", "first", "--org-id", orgPublic)
	require.Error(t, err, "target flags are exclusive")
}
