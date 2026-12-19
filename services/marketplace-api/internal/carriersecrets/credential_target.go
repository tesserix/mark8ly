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
