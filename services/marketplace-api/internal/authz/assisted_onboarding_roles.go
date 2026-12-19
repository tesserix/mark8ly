package authz

// AssistedOnboardingRole gates every /admin/stores/:storeId/assisted-onboarding
// route: handing catalogue data to Mark8ly staff is an admin decision.
var AssistedOnboardingRole = RoleAdmin
