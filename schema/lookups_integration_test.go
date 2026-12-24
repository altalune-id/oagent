//go:build integration

package schema_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/testutil/pgtest"
)

type lookup struct {
	call    string
	columns []string
}

func lookups() map[string]lookup {
	orgColumns := []string{"id", "public_id", "slug", "name", "created_by", "created_at", "updated_at", "is_system"}
	return map[string]lookup{
		"list_org_ids()":                                {"list_org_ids()", []string{"id", "created_at"}},
		"resolve_system_org()":                          {"resolve_system_org()", orgColumns},
		"resolve_org_by_slug(text)":                     {"resolve_org_by_slug('x')", orgColumns},
		"resolve_org_by_public_id(text)":                {"resolve_org_by_public_id('x')", orgColumns},
		"resolve_invite_by_token_hash(text)":            {"resolve_invite_by_token_hash('x')", []string{"id", "public_id", "org_id", "email", "role", "draft", "invited_by", "expires_at", "accepted_at", "accepted_by", "revoked_at", "created_at", "updated_at", "role_id"}},
		"resolve_widget_by_public_id(text)":             {"resolve_widget_by_public_id('x')", []string{"id", "org_id", "project_id", "agent_id", "enabled", "token_epoch"}},
		"resolve_project_by_public_id(text)":            {"resolve_project_by_public_id('x')", []string{"id", "org_id"}},
		"resolve_agent_by_public_id(text)":              {"resolve_agent_by_public_id('x')", []string{"id", "org_id", "project_id"}},
		"resolve_mcp_server_by_public_id(text)":         {"resolve_mcp_server_by_public_id('x')", []string{"id", "org_id", "project_id"}},
		"resolve_model_provider_by_public_id(text)":     {"resolve_model_provider_by_public_id('x')", []string{"id", "org_id", "project_id"}},
		"resolve_thread_by_public_id(text)":             {"resolve_thread_by_public_id('x')", []string{"id", "org_id", "project_id", "agent_id"}},
		"resolve_run_by_public_id(text)":                {"resolve_run_by_public_id('x')", []string{"id", "org_id", "project_id", "agent_id"}},
		"resolve_channel_connection_by_public_id(text)": {"resolve_channel_connection_by_public_id('x')", []string{"id", "org_id", "project_id", "agent_id", "provider", "device_id", "status", "secured"}},
		"resolve_end_user_by_public_id(text)":           {"resolve_end_user_by_public_id('x')", []string{"id", "org_id", "project_id"}},
		"resolve_approval_by_public_id(text)":           {"resolve_approval_by_public_id('x')", []string{"id", "org_id", "project_id", "agent_id"}},
		"resolve_knowledge_source_by_public_id(text)":   {"resolve_knowledge_source_by_public_id('x')", []string{"id", "org_id", "project_id"}},
		"resolve_knowledge_document_by_public_id(text)": {"resolve_knowledge_document_by_public_id('x')", []string{"id", "org_id", "project_id", "source_id"}},
		"resolve_memory_store_by_public_id(text)":       {"resolve_memory_store_by_public_id('x')", []string{"id", "org_id", "project_id"}},
		"resolve_http_secret_by_public_id(text)":        {"resolve_http_secret_by_public_id('x')", []string{"id", "org_id", "project_id"}},
		"resolve_invite_by_public_id(text)":             {"resolve_invite_by_public_id('x')", []string{"id", "public_id", "org_id", "email", "role", "draft", "invited_by", "expires_at", "accepted_at", "accepted_by", "revoked_at", "created_at", "updated_at", "role_id"}},
		"resolve_role_by_public_id(text)":               {"resolve_role_by_public_id('x')", []string{"id", "org_id"}},
		"list_memberships_of_user(uuid)":                {"list_memberships_of_user('00000000-0000-0000-0000-000000000000')", []string{"org_id", "role"}},
		"count_orgs_created_by(uuid)":                   {"count_orgs_created_by('00000000-0000-0000-0000-000000000000')", []string{"count_orgs_created_by"}},
		"admin_list_orgs()":                             {"admin_list_orgs()", []string{"public_id", "slug", "name", "plan", "is_system", "created_at", "member_count", "project_count", "last_active_at"}},
		"admin_list_users()":                            {"admin_list_users()", []string{"public_id", "email", "name", "created_at", "last_sign_in_at", "suspended_at", "org_count", "staff"}},
		"list_pending_invites_for_email(text)":          {"list_pending_invites_for_email('x')", []string{"public_id", "org_public_id", "org_name", "role", "role_name", "inviter_name", "expires_at", "created_at"}},
		"resolve_oauth_pending_by_state(bytea)":         {"resolve_oauth_pending_by_state('\\x00'::bytea)", []string{"id", "org_id", "return_path"}},
		"resolve_api_key_by_secret_hash(bytea)":         {"resolve_api_key_by_secret_hash('\\x00'::bytea)", []string{"id", "org_id", "project_id", "kind", "all_projects", "project_ids", "name", "secret_hint", "scopes", "resource_ids", "created_by", "created_at", "expires_at", "revoked_at", "last_used_at"}},
	}
}

// NOTE: secret_hint is the four-character hint the console shows, not part of the secret.
func isSecretColumn(name string) bool {
	if name == "secret_hint" {
		return false
	}
	return strings.HasSuffix(name, "_hash") || strings.HasSuffix(name, "_enc") || strings.HasPrefix(name, "sealed_") || strings.HasPrefix(name, "secret")
}

// SECURITY: a definer runs as the owner and skips row level security, so it must return public columns only, run with a pinned search_path and be closed to PUBLIC.
func TestLookups_ArePublicColumnDefinersClosedToPublic(t *testing.T) {
	sqlDB, schemaName := pgtest.Migrated(t)
	ctx := t.Context()
	for sig, l := range lookups() {
		t.Run(sig, func(t *testing.T) {
			rows, err := sqlDB.QueryContext(ctx, "SELECT * FROM "+schemaName+"."+l.call+" LIMIT 0")
			require.NoError(t, err)
			cols, err := rows.Columns()
			require.NoError(t, err)
			require.NoError(t, rows.Close())
			assert.Equal(t, l.columns, cols)
			for _, c := range cols {
				assert.False(t, isSecretColumn(c), "%s returns the secret column %s", sig, c)
			}

			fn := schemaName + "." + sig
			var definer, publicExec bool
			var config string
			require.NoError(t, sqlDB.QueryRowContext(ctx,
				`SELECT p.prosecdef, array_to_string(coalesce(p.proconfig, '{}'), '|'), has_function_privilege('public', $1::regprocedure, 'EXECUTE')
				 FROM pg_proc p WHERE p.oid = $1::regprocedure`, fn).Scan(&definer, &config, &publicExec))
			assert.True(t, definer, "SECURITY DEFINER")
			assert.False(t, publicExec, "PUBLIC must not execute %s", sig)
			assert.Equal(t, "search_path="+schemaName+", pg_catalog, pg_temp", config)
		})
	}
}

func TestLookups_ResolveTheMatchingRowOnly(t *testing.T) {
	sqlDB, schemaName := pgtest.Migrated(t)
	ctx := t.Context()
	s := schemaName + "."
	now := time.Now().UTC()
	user, sys, other := uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := sqlDB.ExecContext(ctx, q, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO `+s+`users (id, public_id, email, created_at, updated_at) VALUES ($1, 'u1', 'u@example.com', $2, $2)`, user, now)
	exec(`INSERT INTO `+s+`orgs (id, public_id, slug, name, created_at, updated_at, is_system) VALUES ($1, 'osys', 'sys', 'Sys', $3, $3, true), ($2, 'oother', 'other', 'Other', $3, $3, false)`, sys, other, now)
	exec(`INSERT INTO `+s+`memberships (id, public_id, org_id, user_id, role, created_at) VALUES ($1, 'm1', $2, $3, 'owner', $4)`, uuid.New(), other, user, now)
	project := uuid.New()
	exec(`INSERT INTO `+s+`projects (id, public_id, org_id, slug, name, created_at, updated_at) VALUES ($1, 'p1', $2, 'web', 'Web', $3, $3)`, project, other, now)
	agent := uuid.New()
	exec(`INSERT INTO `+s+`agents (id, public_id, org_id, project_id, slug, name, created_at, updated_at) VALUES ($1, 'a1', $2, $3, 'bot', 'Bot', $4, $4)`, agent, other, project, now)
	provider := uuid.New()
	exec(`INSERT INTO `+s+`model_providers (id, public_id, org_id, project_id, name, kind, base_url, api_key_sealed, models, created_at, updated_at) VALUES ($1, 'r1', $2, $3, 'p', 'openai_compatible', 'https://e.com', '\x01', '[]', $4, $4)`, provider, other, project, now)
	server := uuid.New()
	exec(`INSERT INTO `+s+`mcp_servers (id, public_id, org_id, project_id, name, url, auth_kind, timeout_ms, trusted, created_at, updated_at) VALUES ($1, 's1', $2, $3, 'yasaku', 'https://e.com/mcp', 'none', 5000, false, $4, $4)`, server, other, project, now)
	version, thread, run, approval := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec(`INSERT INTO `+s+`agent_versions (id, public_id, org_id, project_id, agent_id, version, config, created_at, kind) VALUES ($1, 'v1', $2, $3, $4, 1, '{}', $5, 'published')`, version, other, project, agent, now)
	exec(`INSERT INTO `+s+`threads (id, public_id, org_id, project_id, agent_id, kind, external_key, created_at, updated_at) VALUES ($1, 't1', $2, $3, $4, 'api', 'k', $5, $5)`, thread, other, project, agent, now)
	exec(`INSERT INTO `+s+`runs (id, public_id, org_id, project_id, thread_id, agent_version_id, status, started_at, created_at, updated_at) VALUES ($1, 'n1', $2, $3, $4, $5, 'awaiting_approval', $6, $6, $6)`, run, other, project, thread, version, now)
	exec(`INSERT INTO `+s+`approvals (id, public_id, org_id, project_id, agent_id, run_id, thread_id, calls, preview, channel, raised_snapshot_hash, status, expires_at, created_at)
		VALUES ($1, 'ap1', $2, $3, $4, $5, $6, '[{"tool":"t"}]', 'p', 'api', '\x01', 'pending', $7, $7)`, approval, other, project, agent, run, thread, now)
	source, document := uuid.New(), uuid.New()
	exec(`INSERT INTO `+s+`knowledge_sources (id, public_id, org_id, project_id, kind, backend, name, status, created_at, updated_at) VALUES ($1, 'ks1', $2, $3, 'upload', 'pgvector', 'Docs', 'idle', $4, $4)`, source, other, project, now)
	exec(`INSERT INTO `+s+`knowledge_documents (id, public_id, org_id, project_id, source_id, title, status, created_at, updated_at) VALUES ($1, 'kd1', $2, $3, $4, 'Doc', 'pending', $5, $5)`, document, other, project, source, now)
	store := uuid.New()
	exec(`INSERT INTO `+s+`memory_stores (id, public_id, org_id, project_id, name, backend, created_at, updated_at) VALUES ($1, 'ms1', $2, $3, 'People', 'native', $4, $4)`, store, other, project, now)
	secret := uuid.New()
	exec(`INSERT INTO `+s+`http_secrets (id, public_id, org_id, project_id, host, header, value_sealed, created_at, updated_at) VALUES ($1, 'hs1', $2, $3, 'api.example.com', 'x-api-key', '\x01'::bytea, $4, $4)`, secret, other, project, now)
	role := uuid.New()
	exec(`INSERT INTO `+s+`roles (id, public_id, org_id, name, permissions, created_at, updated_at) VALUES ($1, 'ro1', $2, 'Viewer', '{agent:read}', $3, $3)`, role, other, now)
	invite := uuid.New()
	exec(`INSERT INTO `+s+`invites (id, public_id, org_id, email, role, token_hash, expires_at, created_at, updated_at, email_only) VALUES ($1, 'i1', $2, 'a@example.com', 'member', 'tok', $3, $3, $3, false)`, invite, other, now.Add(time.Hour))
	exec(`INSERT INTO `+s+`api_keys (id, org_id, kind, all_projects, name, secret_hash, secret_hint, created_at) VALUES ($1, $2, 'org', true, 'k', '\x01'::bytea, 'abcd', $3)`, uuid.New(), other, now)

	widget := uuid.New()
	exec(`INSERT INTO `+s+`widgets (id, public_id, org_id, project_id, agent_id, name, enabled, allow_anonymous, allow_signed, direct_link, allowed_origins, config, created_at, updated_at)
		VALUES ($1, 'wg1', $2, $3, $4, 'W', true, false, true, false, '{}', '{}', $5, $5)`, widget, other, project, agent, now)
	ids := func(q string, args ...any) []uuid.UUID {
		t.Helper()
		rows, err := sqlDB.QueryContext(ctx, q, args...)
		require.NoError(t, err)
		defer func() { _ = rows.Close() }()
		var out []uuid.UUID
		for rows.Next() {
			var id uuid.UUID
			cols, err := rows.Columns()
			require.NoError(t, err)
			dest := make([]any, len(cols))
			for i := range dest {
				dest[i] = new(any)
			}
			dest[0] = &id
			require.NoError(t, rows.Scan(dest...))
			out = append(out, id)
		}
		require.NoError(t, rows.Err())
		return out
	}
	assert.ElementsMatch(t, []uuid.UUID{sys, other}, ids(`SELECT * FROM `+s+`list_org_ids()`))
	assert.Equal(t, []uuid.UUID{sys}, ids(`SELECT * FROM `+s+`resolve_system_org()`))
	assert.Equal(t, []uuid.UUID{other}, ids(`SELECT * FROM `+s+`resolve_org_by_slug($1)`, "other"))
	assert.Equal(t, []uuid.UUID{other}, ids(`SELECT * FROM `+s+`resolve_org_by_public_id($1)`, "oother"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_org_by_slug($1)`, "nope"))

	var inviteOrg, keyOrg uuid.UUID
	require.NoError(t, sqlDB.QueryRowContext(ctx, `SELECT org_id FROM `+s+`resolve_invite_by_token_hash($1)`, "tok").Scan(&inviteOrg))
	require.NoError(t, sqlDB.QueryRowContext(ctx, `SELECT org_id FROM `+s+`resolve_api_key_by_secret_hash($1)`, []byte{1}).Scan(&keyOrg))
	assert.Equal(t, other, inviteOrg)
	assert.Equal(t, other, keyOrg)
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_invite_by_token_hash($1)`, "nope"))
	assert.Equal(t, []uuid.UUID{invite}, ids(`SELECT * FROM `+s+`resolve_invite_by_public_id($1)`, "i1"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_invite_by_public_id($1)`, "nope"))
	assert.Equal(t, []uuid.UUID{role}, ids(`SELECT * FROM `+s+`resolve_role_by_public_id($1)`, "ro1"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_role_by_public_id($1)`, "nope"))
	assert.Equal(t, []uuid.UUID{project}, ids(`SELECT * FROM `+s+`resolve_project_by_public_id($1)`, "p1"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_project_by_public_id($1)`, "nope"))
	assert.Equal(t, []uuid.UUID{agent}, ids(`SELECT * FROM `+s+`resolve_agent_by_public_id($1)`, "a1"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_agent_by_public_id($1)`, "nope"))
	assert.Equal(t, []uuid.UUID{widget}, ids(`SELECT * FROM `+s+`resolve_widget_by_public_id($1)`, "wg1"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_widget_by_public_id($1)`, "nope"))
	assert.Equal(t, []uuid.UUID{provider}, ids(`SELECT * FROM `+s+`resolve_model_provider_by_public_id($1)`, "r1"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_model_provider_by_public_id($1)`, "nope"))
	assert.Equal(t, []uuid.UUID{server}, ids(`SELECT * FROM `+s+`resolve_mcp_server_by_public_id($1)`, "s1"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_mcp_server_by_public_id($1)`, "nope"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_api_key_by_secret_hash($1)`, []byte{2}))
	assert.Equal(t, []uuid.UUID{approval}, ids(`SELECT * FROM `+s+`resolve_approval_by_public_id($1)`, "ap1"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_approval_by_public_id($1)`, "nope"))
	assert.Equal(t, []uuid.UUID{source}, ids(`SELECT * FROM `+s+`resolve_knowledge_source_by_public_id($1)`, "ks1"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_knowledge_source_by_public_id($1)`, "nope"))
	assert.Equal(t, []uuid.UUID{document}, ids(`SELECT * FROM `+s+`resolve_knowledge_document_by_public_id($1)`, "kd1"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_knowledge_document_by_public_id($1)`, "nope"))
	assert.Equal(t, []uuid.UUID{store}, ids(`SELECT * FROM `+s+`resolve_memory_store_by_public_id($1)`, "ms1"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_memory_store_by_public_id($1)`, "nope"))
	assert.Equal(t, []uuid.UUID{secret}, ids(`SELECT * FROM `+s+`resolve_http_secret_by_public_id($1)`, "hs1"))
	assert.Empty(t, ids(`SELECT * FROM `+s+`resolve_http_secret_by_public_id($1)`, "nope"))
}

func TestLookups_TheServiceRoleMayExecuteThem(t *testing.T) {
	svc, _, schemaName := pgtest.MigratedRLS(t)
	for sig := range lookups() {
		var ok bool
		require.NoError(t, svc.W.QueryRowContext(t.Context(),
			`SELECT has_function_privilege(current_user, $1::regprocedure, 'EXECUTE')`, schemaName+"."+sig).Scan(&ok))
		assert.True(t, ok, sig)
	}
}

// SECURITY: every definer in the schema is one this test checks; a new one must be added to lookups.
func TestLookups_AreTheOnlyDefiners(t *testing.T) {
	sqlDB, schemaName := pgtest.Migrated(t)
	rows, err := sqlDB.QueryContext(t.Context(),
		`SELECT p.oid::regprocedure::text FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
		 WHERE n.nspname = $1 AND p.prosecdef`, schemaName)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var got []string
	for rows.Next() {
		var sig string
		require.NoError(t, rows.Scan(&sig))
		got = append(got, strings.TrimPrefix(sig, schemaName+"."))
	}
	require.NoError(t, rows.Err())
	want := make([]string, 0, len(lookups()))
	for sig := range lookups() {
		want = append(want, sig)
	}
	assert.ElementsMatch(t, want, got)
}

func TestLookups_WorkForTheServiceRoleWithNoScope(t *testing.T) {
	svc, admin, schemaName := pgtest.MigratedRLS(t)
	now := time.Now().UTC()
	org := uuid.New()
	_, err := admin.ExecContext(t.Context(), `INSERT INTO `+schemaName+`.orgs (id, public_id, slug, name, created_at, updated_at) VALUES ($1, 'o1', 'acme', 'Acme', $2, $2)`, org, now)
	require.NoError(t, err)
	var got uuid.UUID
	require.NoError(t, svc.W.QueryRowContext(t.Context(), `SELECT id FROM `+schemaName+`.resolve_org_by_slug('acme')`).Scan(&got))
	assert.Equal(t, org, got)
	var n int
	require.NoError(t, svc.W.QueryRowContext(t.Context(), `SELECT count(*) FROM `+schemaName+`.orgs`).Scan(&n))
	assert.Zero(t, n, "the table itself stays hidden without a scope")
}

func TestLookups_CountOrgsCreatedBy(t *testing.T) {
	svc, admin, schemaName := pgtest.MigratedRLS(t)
	ctx := t.Context()
	s := schemaName + "."
	now := time.Now().UTC()
	creator, other := uuid.New(), uuid.New()
	_, err := admin.ExecContext(ctx, `INSERT INTO `+s+`users (id, public_id, email, created_at, updated_at) VALUES ($1, 'u1', 'a@example.com', $3, $3), ($2, 'u2', 'b@example.com', $3, $3)`, creator, other, now)
	require.NoError(t, err)
	_, err = admin.ExecContext(ctx, `INSERT INTO `+s+`orgs (id, public_id, slug, name, created_by, created_at, updated_at, is_system) VALUES
		($1, 'o1', 'sys', 'Sys', $4, $6, $6, true),
		($2, 'o2', 'one', 'One', $4, $6, $6, false),
		($3, 'o3', 'two', 'Two', $4, $6, $6, false),
		(gen_random_uuid(), 'o4', 'three', 'Three', $5, $6, $6, false)`, uuid.New(), uuid.New(), uuid.New(), creator, other, now)
	require.NoError(t, err)

	count := func(user uuid.UUID) int64 {
		t.Helper()
		var n int64
		require.NoError(t, svc.W.QueryRowContext(ctx, `SELECT `+s+`count_orgs_created_by($1)`, user).Scan(&n))
		return n
	}
	assert.Equal(t, int64(2), count(creator), "the system org is not counted")
	assert.Equal(t, int64(1), count(other))
	assert.Zero(t, count(uuid.New()))
}

func TestLookups_ListMembershipsOfUser(t *testing.T) {
	svc, admin, schemaName := pgtest.MigratedRLS(t)
	ctx := t.Context()
	s := schemaName + "."
	now := time.Now().UTC()
	person, other, orgA, orgB := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	_, err := admin.ExecContext(ctx, `INSERT INTO `+s+`users (id, public_id, email, created_at, updated_at) VALUES ($1, 'u1', 'a@example.com', $3, $3), ($2, 'u2', 'b@example.com', $3, $3)`, person, other, now)
	require.NoError(t, err)
	_, err = admin.ExecContext(ctx, `INSERT INTO `+s+`orgs (id, public_id, slug, name, created_at, updated_at) VALUES ($1, 'o1', 'a', 'A', $3, $3), ($2, 'o2', 'b', 'B', $3, $3)`, orgA, orgB, now)
	require.NoError(t, err)
	_, err = admin.ExecContext(ctx, `INSERT INTO `+s+`memberships (id, public_id, org_id, user_id, role, created_at) VALUES
		(gen_random_uuid(), 'm1', $1, $3, 'owner', $5), (gen_random_uuid(), 'm2', $2, $3, 'member', $5), (gen_random_uuid(), 'm3', $1, $4, 'admin', $5)`, orgA, orgB, person, other, now)
	require.NoError(t, err)

	rows, err := svc.W.QueryContext(ctx, `SELECT org_id, role FROM `+s+`list_memberships_of_user($1)`, person)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	got := map[uuid.UUID]string{}
	for rows.Next() {
		var org uuid.UUID
		var role string
		require.NoError(t, rows.Scan(&org, &role))
		got[org] = role
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, map[uuid.UUID]string{orgA: "owner", orgB: "member"}, got, "every org of the person, with no scope")
}

func TestLookups_AdminListOrgs(t *testing.T) {
	svc, admin, schemaName := pgtest.MigratedRLS(t)
	ctx := t.Context()
	s := schemaName + "."
	now := time.Now().UTC().Truncate(time.Microsecond)
	early, late := now.Add(-2*time.Hour), now.Add(-time.Hour)
	u1, u2, sys, acme := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := admin.ExecContext(ctx, q, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO `+s+`users (id, public_id, email, created_at, updated_at, last_sign_in_at) VALUES ($1, 'u1', 'a@example.com', $3, $3, $4), ($2, 'u2', 'b@example.com', $3, $3, $5)`, u1, u2, now, early, late)
	exec(`INSERT INTO `+s+`orgs (id, public_id, slug, name, created_at, updated_at, is_system) VALUES ($1, 'osys', 'sys', 'Sys', $3, $3, true), ($2, 'oacme', 'acme', 'Acme', $3, $3, false)`, sys, acme, now)
	exec(`INSERT INTO `+s+`memberships (id, public_id, org_id, user_id, role, created_at) VALUES
		(gen_random_uuid(), 'm1', $1, $3, 'owner', $5), (gen_random_uuid(), 'm2', $2, $3, 'owner', $5), (gen_random_uuid(), 'm3', $2, $4, 'member', $5)`, sys, acme, u1, u2, now)
	exec(`INSERT INTO `+s+`projects (id, public_id, org_id, slug, name, created_at, updated_at) VALUES (gen_random_uuid(), 'p1', $1, 'a', 'A', $2, $2), (gen_random_uuid(), 'p2', $1, 'b', 'B', $2, $2)`, acme, now)

	rows, err := svc.W.QueryContext(ctx, `SELECT public_id, slug, name, plan, is_system, member_count, project_count, last_active_at FROM `+s+`admin_list_orgs()`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	type row struct {
		slug, name, plan  string
		system            bool
		members, projects int64
		lastActive        *time.Time
	}
	got := map[string]row{}
	for rows.Next() {
		var id string
		var r row
		require.NoError(t, rows.Scan(&id, &r.slug, &r.name, &r.plan, &r.system, &r.members, &r.projects, &r.lastActive))
		got[id] = r
	}
	require.NoError(t, rows.Err())
	require.Len(t, got, 2, "every org, with no scope")
	assert.Equal(t, "acme", got["oacme"].slug)
	assert.Equal(t, "first", got["oacme"].plan)
	assert.False(t, got["oacme"].system)
	assert.Equal(t, int64(2), got["oacme"].members)
	assert.Equal(t, int64(2), got["oacme"].projects)
	require.NotNil(t, got["oacme"].lastActive)
	assert.True(t, late.Equal(*got["oacme"].lastActive), "the latest sign-in of its members")
	assert.True(t, got["osys"].system)
	assert.Equal(t, int64(1), got["osys"].members)
	assert.Zero(t, got["osys"].projects)
}

func TestLookups_AdminListUsers(t *testing.T) {
	svc, admin, schemaName := pgtest.MigratedRLS(t)
	ctx := t.Context()
	s := schemaName + "."
	now := time.Now().UTC().Truncate(time.Microsecond)
	owner, adm, plain, sys, acme := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := admin.ExecContext(ctx, q, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO `+s+`users (id, public_id, email, name, created_at, updated_at, last_sign_in_at, suspended_at) VALUES
		($1, 'u1', 'a@example.com', 'Ada', $4, $4, $4, NULL), ($2, 'u2', 'b@example.com', 'Bob', $4, $4, NULL, NULL), ($3, 'u3', 'c@example.com', '', $4, $4, NULL, $4)`, owner, adm, plain, now)
	exec(`INSERT INTO `+s+`orgs (id, public_id, slug, name, created_at, updated_at, is_system) VALUES ($1, 'osys', 'sys', 'Sys', $3, $3, true), ($2, 'oacme', 'acme', 'Acme', $3, $3, false)`, sys, acme, now)
	exec(`INSERT INTO `+s+`memberships (id, public_id, org_id, user_id, role, created_at) VALUES
		(gen_random_uuid(), 'm1', $1, $3, 'owner', $6), (gen_random_uuid(), 'm2', $2, $3, 'owner', $6),
		(gen_random_uuid(), 'm3', $1, $4, 'admin', $6), (gen_random_uuid(), 'm4', $1, $5, 'member', $6), (gen_random_uuid(), 'm5', $2, $5, 'member', $6)`, sys, acme, owner, adm, plain, now)

	rows, err := svc.W.QueryContext(ctx, `SELECT public_id, email, name, last_sign_in_at, suspended_at, org_count, staff FROM `+s+`admin_list_users()`)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	type row struct {
		email, name       string
		signIn, suspended *time.Time
		orgs              int64
		staff             bool
	}
	got := map[string]row{}
	for rows.Next() {
		var id string
		var r row
		require.NoError(t, rows.Scan(&id, &r.email, &r.name, &r.signIn, &r.suspended, &r.orgs, &r.staff))
		got[id] = r
	}
	require.NoError(t, rows.Err())
	require.Len(t, got, 3, "every user, with no scope")
	assert.True(t, got["u1"].staff, "owner of the system org")
	assert.True(t, got["u2"].staff, "admin of the system org")
	assert.False(t, got["u3"].staff, "a plain member of the system org is not staff")
	assert.Equal(t, int64(2), got["u1"].orgs)
	assert.Equal(t, int64(2), got["u3"].orgs)
	assert.Equal(t, "Ada", got["u1"].name)
	assert.NotNil(t, got["u1"].signIn)
	assert.Nil(t, got["u2"].signIn)
	assert.NotNil(t, got["u3"].suspended)
	assert.Nil(t, got["u1"].suspended)
}

func TestLookups_ListPendingInvitesForEmail(t *testing.T) {
	svc, admin, schemaName := pgtest.MigratedRLS(t)
	ctx := t.Context()
	s := schemaName + "."
	now := time.Now().UTC().Truncate(time.Microsecond)
	org1, org2, org3, org4, named, nameless, role := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := admin.ExecContext(ctx, q, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO `+s+`users (id, public_id, email, name, created_at, updated_at) VALUES ($1, 'u1', 'ivan.named@example.com', '  Ivan  Petrov ', $3, $3), ($2, 'u2', 'ivan@example.com', '', $3, $3)`, named, nameless, now)
	exec(`INSERT INTO `+s+`orgs (id, public_id, slug, name, created_at, updated_at) VALUES ($1, 'o1', 'one', 'One', $5, $5), ($2, 'o2', 'two', 'Two', $5, $5), ($3, 'o3', 'three', 'Three', $5, $5), ($4, 'o4', 'four', 'Four', $5, $5)`, org1, org2, org3, org4, now)
	exec(`INSERT INTO `+s+`roles (id, public_id, org_id, name, permissions, created_at, updated_at) VALUES ($1, 'ro1', $2, 'Support', '{agent:read}', $3, $3)`, role, org2, now)
	insert := func(org uuid.UUID, id, email, kind string, by uuid.UUID, roleID any, created time.Time, draft bool, expires time.Time, accepted, revoked any) {
		t.Helper()
		exec(`INSERT INTO `+s+`invites (id, public_id, org_id, email, role, role_id, token_hash, draft, invited_by, expires_at, accepted_at, revoked_at, created_at, updated_at, email_only)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $1, $6, $7, $8, $9, $10, $11, $11, false)`, id, org, email, kind, roleID, draft, by, expires, accepted, revoked, created)
	}
	future, past := now.Add(24*time.Hour), now.Add(-time.Hour)
	insert(org1, "live-member", "ana@example.com", "member", named, nil, now.Add(-5*time.Minute), false, future, nil, nil)
	insert(org2, "live-custom", "ana@example.com", "custom", nameless, role, now.Add(-4*time.Minute), false, future, nil, nil)
	insert(org3, "draft", "ana@example.com", "member", named, nil, now.Add(-3*time.Minute), true, future, nil, nil)
	insert(org1, "revoked", "ana@example.com", "member", named, nil, now.Add(-3*time.Minute), false, future, nil, now)
	insert(org1, "accepted", "ana@example.com", "member", named, nil, now.Add(-3*time.Minute), false, future, now, nil)
	insert(org4, "expired", "ana@example.com", "member", named, nil, now.Add(-3*time.Minute), false, past, nil, nil)
	insert(org1, "bobs", "bob@example.com", "member", named, nil, now.Add(-3*time.Minute), false, future, nil, nil)

	rows, err := svc.W.QueryContext(ctx, `SELECT public_id, org_public_id, org_name, role, role_name, inviter_name FROM `+s+`list_pending_invites_for_email($1)`, "  ANA@example.com ")
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	type row struct{ id, org, orgName, role, roleName, inviter string }
	var got []row
	for rows.Next() {
		var r row
		require.NoError(t, rows.Scan(&r.id, &r.org, &r.orgName, &r.role, &r.roleName, &r.inviter))
		got = append(got, r)
	}
	require.NoError(t, rows.Err())
	assert.Equal(t, []row{
		{"live-member", "o1", "One", "member", "", "Ivan  Petrov"},
		{"live-custom", "o2", "Two", "custom", "Support", "ivan@example.com"},
	}, got)
}
