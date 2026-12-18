package fakes

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/org/role"
)

// RoleStore is an in-memory role.Store; Holders counts the members and live invites holding each role.
type RoleStore struct {
	mu      sync.Mutex
	Err     error
	rows    []role.Role
	Holders map[uuid.UUID]int64
	Deleted []uuid.UUID
}

var _ role.Store = (*RoleStore)(nil)

// Save implements role.Store.
func (f *RoleStore) Save(_ context.Context, r *role.Role) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return f.Err
	}
	if f.nameTaken(r) {
		return &role.AlreadyExistsError{Name: r.Name}
	}
	f.rows = append(f.rows, cloneRole(r))
	return nil
}

// Update implements role.Store.
func (f *RoleStore) Update(_ context.Context, r *role.Role) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return f.Err
	}
	if f.nameTaken(r) {
		return &role.AlreadyExistsError{Name: r.Name}
	}
	i := slices.IndexFunc(f.rows, func(x role.Role) bool { return x.OrgID == r.OrgID && x.ID == r.ID })
	if i < 0 {
		return &role.NotFoundError{}
	}
	f.rows[i] = cloneRole(r)
	return nil
}

// Delete implements role.Store.
func (f *RoleStore) Delete(_ context.Context, orgID, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return f.Err
	}
	i := slices.IndexFunc(f.rows, func(x role.Role) bool { return x.OrgID == orgID && x.ID == id })
	if i < 0 {
		return &role.NotFoundError{}
	}
	f.rows = slices.Delete(f.rows, i, i+1)
	f.Deleted = append(f.Deleted, id)
	return nil
}

// Find implements role.Store.
func (f *RoleStore) Find(_ context.Context, orgID, id uuid.UUID) (*role.Role, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return nil, f.Err
	}
	for _, r := range f.rows {
		if r.OrgID == orgID && r.ID == id {
			c := cloneRole(&r)
			return &c, nil
		}
	}
	return nil, &role.NotFoundError{}
}

// List implements role.Store.
func (f *RoleStore) List(_ context.Context, orgID uuid.UUID) ([]role.Listed, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return nil, f.Err
	}
	var out []role.Listed
	for _, r := range f.rows {
		if r.OrgID == orgID {
			out = append(out, role.Listed{Role: cloneRole(&r), MemberCount: f.Holders[r.ID]})
		}
	}
	slices.SortFunc(out, func(a, b role.Listed) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out, nil
}

// Lock implements role.Store; like Postgres it needs a unit of work.
func (f *RoleStore) Lock(ctx context.Context, orgID, id uuid.UUID, _ bool) (*role.Role, error) {
	if !InTx(ctx) {
		return nil, errors.New("fakes: a row lock needs a unit of work")
	}
	return f.Find(ctx, orgID, id)
}

// Count implements role.Store.
func (f *RoleStore) Count(_ context.Context, orgID uuid.UUID) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var n int64
	for _, r := range f.rows {
		if r.OrgID == orgID {
			n++
		}
	}
	return n, f.Err
}

// CountHolders implements role.Store.
func (f *RoleStore) CountHolders(_ context.Context, _, id uuid.UUID) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Holders[id], f.Err
}

// Resolve implements role.Store.
func (f *RoleStore) Resolve(_ context.Context, publicID string) (id, orgID uuid.UUID, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Err != nil {
		return uuid.Nil, uuid.Nil, f.Err
	}
	for _, r := range f.rows {
		if r.PublicID == publicID {
			return r.ID, r.OrgID, nil
		}
	}
	return uuid.Nil, uuid.Nil, &role.NotFoundError{}
}

func (f *RoleStore) nameTaken(r *role.Role) bool {
	return slices.ContainsFunc(f.rows, func(x role.Role) bool {
		return x.OrgID == r.OrgID && x.ID != r.ID && strings.EqualFold(x.Name, r.Name)
	})
}

func cloneRole(r *role.Role) role.Role {
	c := *r
	c.Permissions = slices.Clone(r.Permissions)
	return c
}
