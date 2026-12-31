package authz

// Settings S1-S5 role constants.

// Account — owner-only for delete, admin for profile changes.
var AccountViewRole = RoleViewer // a viewer reads their own profile
var AccountEditRole = RoleAdmin
var AccountDeleteRole = RoleOwner

// Domains — admin can view, owner manages.
var DomainsViewRole = RoleAdmin
var DomainsEditRole = RoleOwner

// Subscription — admin can view; only the primary owner manages billing.
// Co-owners hold RoleOwner too, so this needs the tenant's owner_user_id (#1565).
var SubscriptionViewRole = RoleAdmin
var SubscriptionEditRole = RolePrimaryOwner

// API keys — every owner, co-owners included.
var APIKeysEditRole = RoleOwner

// Audit logs — staff can view (read-only feature).
var AuditLogsViewRole = RoleStaff

// Notifications — staff can view/manage their own.
var NotificationsViewRole = RoleViewer // the bell works for a viewer
var NotificationsEditRole = RoleStaff

// AppCredentialsEditRole gates uploading the white-label app's Apple and
// Google signing credentials. Owner, like custom domains: these keys
// publish an app under the merchant's name.
var AppCredentialsEditRole = RoleOwner
