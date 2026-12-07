package authz

// CustomersViewRole gates GET /admin/customers. Viewer can view.
var CustomersViewRole = RoleViewer

// CustomersEditRole gates PATCH tags/notes and POST block/unblock. Admin required.
var CustomersEditRole = RoleAdmin
