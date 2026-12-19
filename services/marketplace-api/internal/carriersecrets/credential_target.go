package carriersecrets

// CredentialTarget comes from deployment configuration, never request data.
type CredentialTarget string

const (
	Development CredentialTarget = "development"
	Production  CredentialTarget = "production"
)

func (t CredentialTarget) Account() string {
	switch t {
	case Development:
		return "737498657979"
	case Production:
		return "838547582458"
	}
	return ""
}
func (t CredentialTarget) Mode() string {
	switch t {
	case Development:
		return "test"
	case Production:
		return "live"
	}
	return ""
}
func (t CredentialTarget) prefix() string { return "/mark8ly/" + string(t) + "/tenants/" }
func (t CredentialTarget) Role(service, access string) string {
	return "arn:aws:iam::" + t.Account() + ":role/mark8ly-" + string(t) + "-" + service + "-" + access
}
func (t CredentialTarget) permits(role, name, action string) bool {
	access := "reader"
	if action == "ssm:PutParameter" {
		access = "writer"
	}
	switch {
	case t == Development && tenantParameter.MatchString(name):
		return true
	case t.easyshipPath(name):
		return role == t.Role("easyship", access)
	case t.stationPath(name):
		return role == t.Role("shipstation", access)
	case t.stripePath(name):
		return role == t.Role("stripe-"+t.Mode(), access)
	}
	return false
}

// EasyshipLivePilot limits the development exception to New Demo Store.
// Both the admin API and the credential provisioner enforce this scope.
func EasyshipLivePilot(tenant, store string) bool {
	return tenant == "a8734fc0-79af-4cfd-8649-1a326dee1ca3" && store == "7b34fdba-71aa-4585-879c-1a6fa45022e6"
}

func (t CredentialTarget) AllowsEasyship(tenant, store, mode string) bool {
	return t.Account() != "" && (mode == t.Mode() || (t == Development && mode == "live" && EasyshipLivePilot(tenant, store)))
}
