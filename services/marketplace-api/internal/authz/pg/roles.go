// Package pg answers the OpenFGA model (infra/openfga/model.fga) from two
// Postgres tables, for AUTHZ_BACKEND=postgres. tenant_members and
// store_members hold the direct role tuples; every derived relation is
// expanded below into the set of direct roles that satisfy it, so each
// check is one query. A store's parent tenant is stores.tenant_id.
//
// Roles implements the platform authz.Client; Admin() adapts it to the
// marketplace-api authz.Client. One type cannot do both: GetRole and
// WriteRole use each package's own Role type.
//
// The tables live in the public schema and are always qualified, because
// the platform half connects with search_path=platform. `stores` is left
// unqualified on purpose: it resolves to platform.stores there (the source
// of truth, written before WriteStoreParent is called) and to public.stores
// for marketplace-api.
package pg

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/lib/pq"

	adminauthz "github.com/mark8ly/marketplace-api/internal/authz"
	"github.com/mark8ly/marketplace-api/internal/platform/authz"
)

// tenantRelations maps each tenant relation to the direct tenant roles that
// satisfy it: owner ⊂ admin ⊂ staff ⊂ viewer; member = viewer ∪ cashier;
// can_sell_in_store = cashier ∪ staff.
var tenantRelations = map[string][]string{
	"owner":              {"owner"},
	"admin":              {"owner", "admin"},
	"staff":              {"owner", "admin", "staff"},
	"viewer":             {"owner", "admin", "staff", "viewer"},
	"cashier":            {"cashier"},
	"member":             {"owner", "admin", "staff", "viewer", "cashier"},
	"can_sell_in_store":  {"owner", "admin", "staff", "cashier"},
	"can_view_settings":  {"owner", "admin", "staff", "viewer"},
	"can_edit_settings":  {"owner", "admin"},
	"can_invite_members": {"owner", "admin"},
	"can_manage_stores":  {"owner", "admin"},
}

// storeRelations maps each store relation to the direct store roles and the
// parent-tenant roles that satisfy it.
var storeRelations = map[string]struct{ store, tenant []string }{
	"owner":                   {store: []string{"owner"}},
	"manager":                 {store: []string{"manager"}},
	"staff":                   {store: []string{"staff"}},
	"viewer":                  {store: []string{"viewer"}},
	"tenant_admin":            {tenant: tenantRelations["admin"]},
	"tenant_owner":            {tenant: tenantRelations["owner"]},
	"member":                  {store: []string{"owner", "manager", "staff", "viewer"}, tenant: tenantRelations["member"]},
	"can_view_store":          {store: []string{"owner", "manager", "staff", "viewer"}, tenant: tenantRelations["member"]},
	"can_edit_store_settings": {store: []string{"owner", "manager"}, tenant: tenantRelations["admin"]},
	"can_manage_catalog":      {store: []string{"owner", "manager", "staff"}, tenant: tenantRelations["admin"]},
}

// rolePriority orders GetRole: owner first, cashier last.
var rolePriority = []authz.Role{authz.RoleOwner, authz.RoleAdmin, authz.RoleStaff, authz.RoleViewer, authz.RoleCashier}

// Roles is the Postgres-backed authorization client.
type Roles struct {
	db *sql.DB
}

// New returns a Roles reading and writing the tenant_members and
// store_members tables through db.
func New(db *sql.DB) *Roles {
	return &Roles{db: db}
}

var _ authz.Client = (*Roles)(nil)

// Check is CheckObject against a tenant.
func (r *Roles) Check(ctx context.Context, userID, relation, tenantID string) (bool, error) {
	return r.CheckObject(ctx, userID, relation, "tenant", tenantID)
}

// CheckMembership checks the derived tenant `member` relation.
func (r *Roles) CheckMembership(ctx context.Context, userID, tenantID string) (bool, error) {
	return r.Check(ctx, userID, "member", tenantID)
}

// CheckObject answers one model relation on a tenant or store. An unknown
// type or relation is an error, as OpenFGA rejects it; an id that is not a
// uuid matches nothing, as an unknown object does in OpenFGA.
func (r *Roles) CheckObject(ctx context.Context, userID, relation, objectType, objectID string) (bool, error) {
	var query string
	var args []any
	switch objectType {
	case "tenant":
		roles, ok := tenantRelations[relation]
		if !ok {
			return false, fmt.Errorf("authz: unknown tenant relation %q", relation)
		}
		query = `SELECT EXISTS (SELECT 1 FROM public.tenant_members
			WHERE tenant_id = $1 AND user_id = $2 AND role = ANY($3))`
		args = []any{nil, userID, pq.Array(roles)}
	case "store":
		rel, ok := storeRelations[relation]
		if !ok {
			return false, fmt.Errorf("authz: unknown store relation %q", relation)
		}
		query = `SELECT EXISTS (SELECT 1 FROM public.store_members
				WHERE store_id = $1 AND user_id = $2 AND role = ANY($3))
			OR EXISTS (SELECT 1 FROM public.tenant_members m JOIN stores s ON s.tenant_id = m.tenant_id
				WHERE s.id = $1 AND m.user_id = $2 AND m.role = ANY($4))`
		args = []any{nil, userID, pq.Array(rel.store), pq.Array(rel.tenant)}
	default:
		return false, fmt.Errorf("authz: unknown object type %q", objectType)
	}
	id, err := uuid.Parse(objectID)
	if err != nil {
		return false, nil
	}
	args[0] = id
	var allowed bool
	if err := r.db.QueryRowContext(ctx, query, args...).Scan(&allowed); err != nil {
		return false, fmt.Errorf("authz: check %s %s: %w", objectType, relation, err)
	}
	return allowed, nil
}

// GetRole returns the highest direct role the user holds on the tenant, or
// "" when they hold none.
func (r *Roles) GetRole(ctx context.Context, userID, tenantID string) (authz.Role, error) {
	id, err := uuid.Parse(tenantID)
	if err != nil {
		return "", nil
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT role FROM public.tenant_members WHERE tenant_id = $1 AND user_id = $2`, id, userID)
	if err != nil {
		return "", fmt.Errorf("authz: get role: %w", err)
	}
	defer rows.Close()
	held := map[authz.Role]bool{}
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return "", fmt.Errorf("authz: get role: %w", err)
		}
		held[authz.Role(role)] = true
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("authz: get role: %w", err)
	}
	for _, role := range rolePriority {
		if held[role] {
			return role, nil
		}
	}
	return "", nil
}

// WriteOwnership grants owner on the tenant.
func (r *Roles) WriteOwnership(ctx context.Context, userID, tenantID string) error {
	return r.WriteRole(ctx, userID, authz.RoleOwner, tenantID)
}

// WriteRole grants a tenant role. Idempotent.
func (r *Roles) WriteRole(ctx context.Context, userID string, role authz.Role, tenantID string) error {
	if !slices.Contains(rolePriority, role) {
		return fmt.Errorf("authz: unknown role %q", role)
	}
	return r.WriteRoleObject(ctx, userID, string(role), "tenant", tenantID)
}

// WriteRoleObject grants a direct role on a tenant or store. Idempotent; the
// tables' CHECK constraints reject a role the model does not assign directly.
func (r *Roles) WriteRoleObject(ctx context.Context, userID, relation, objectType, objectID string) error {
	var query string
	switch objectType {
	case "tenant":
		query = `INSERT INTO public.tenant_members (tenant_id, user_id, role) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`
	case "store":
		query = `INSERT INTO public.store_members (store_id, user_id, role) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`
	default:
		return fmt.Errorf("authz: unknown object type %q", objectType)
	}
	id, err := uuid.Parse(objectID)
	if err != nil {
		return fmt.Errorf("authz: write %s:%s: %w", objectType, objectID, err)
	}
	if _, err := r.db.ExecContext(ctx, query, id, userID, relation); err != nil {
		return fmt.Errorf("authz: write role object %s:%s %s: %w", objectType, objectID, relation, err)
	}
	return nil
}

// WriteStoreParent is a no-op: a store's parent is stores.tenant_id.
func (r *Roles) WriteStoreParent(context.Context, string, string) error { return nil }

// DeleteStoreParent is a no-op: a store's parent is stores.tenant_id.
func (r *Roles) DeleteStoreParent(context.Context, string, string) error { return nil }

// DeleteRoleObject revokes one direct role on a tenant or store. Idempotent.
func (r *Roles) DeleteRoleObject(ctx context.Context, userID, relation, objectType, objectID string) error {
	var query string
	switch objectType {
	case "tenant":
		query = `DELETE FROM public.tenant_members WHERE tenant_id = $1 AND user_id = $2 AND role = $3`
	case "store":
		query = `DELETE FROM public.store_members WHERE store_id = $1 AND user_id = $2 AND role = $3`
	default:
		return fmt.Errorf("authz: unknown object type %q", objectType)
	}
	id, err := uuid.Parse(objectID)
	if err != nil {
		return nil // no such object, so nothing to delete
	}
	if _, err := r.db.ExecContext(ctx, query, id, userID, relation); err != nil {
		return fmt.Errorf("authz: delete %s %s: %w", objectType, relation, err)
	}
	return nil
}

// DeleteTuple revokes one direct tenant role. Idempotent.
func (r *Roles) DeleteTuple(ctx context.Context, userID, relation, tenantID string) error {
	id, err := uuid.Parse(tenantID)
	if err != nil {
		return nil // no such tenant, so nothing to delete
	}
	if _, err := r.db.ExecContext(ctx,
		`DELETE FROM public.tenant_members WHERE tenant_id = $1 AND user_id = $2 AND role = $3`,
		id, userID, relation); err != nil {
		return fmt.Errorf("authz: delete %s tuple: %w", relation, err)
	}
	return nil
}

// ListMemberTenants returns every tenant the user holds any role on (the
// model's member relation includes all five).
func (r *Roles) ListMemberTenants(ctx context.Context, userID string) ([]string, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT DISTINCT tenant_id::text FROM public.tenant_members WHERE user_id = $1 ORDER BY 1`, userID)
	if err != nil {
		return nil, fmt.Errorf("authz: list member tenants: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("authz: list member tenants: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("authz: list member tenants: %w", err)
	}
	return out, nil
}

// ListTenantMembers returns every direct role row on the tenant.
func (r *Roles) ListTenantMembers(ctx context.Context, tenantID string) ([]authz.Member, error) {
	id, err := uuid.Parse(tenantID)
	if err != nil {
		return nil, nil
	}
	rows, err := r.db.QueryContext(ctx,
		`SELECT user_id, role FROM public.tenant_members WHERE tenant_id = $1 ORDER BY user_id, role`, id)
	if err != nil {
		return nil, fmt.Errorf("authz: list tenant members: %w", err)
	}
	defer rows.Close()
	var out []authz.Member
	for rows.Next() {
		var m authz.Member
		if err := rows.Scan(&m.UserID, &m.Relation); err != nil {
			return nil, fmt.Errorf("authz: list tenant members: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("authz: list tenant members: %w", err)
	}
	return out, nil
}

// Admin returns the marketplace-api authz.Client view of r.
func (r *Roles) Admin() adminauthz.Client { return admin{r} }

type admin struct{ *Roles }

func (a admin) GetRole(ctx context.Context, userID, tenantID string) (adminauthz.Role, error) {
	role, err := a.Roles.GetRole(ctx, userID, tenantID)
	return adminauthz.Role(role), err
}

func (a admin) WriteRole(ctx context.Context, userID string, role adminauthz.Role, tenantID string) error {
	return a.Roles.WriteRole(ctx, userID, authz.Role(role), tenantID)
}
