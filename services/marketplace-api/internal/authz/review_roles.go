package authz

// ReviewsViewRole gates GET /admin/reviews. Viewer can view.
var ReviewsViewRole = RoleViewer

// ReviewsEditRole gates approve/reject/featured/reply. Admin required.
var ReviewsEditRole = RoleAdmin
