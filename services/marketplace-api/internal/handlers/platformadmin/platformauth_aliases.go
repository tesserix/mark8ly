// The auth middleware lives in the standalone github.com/mark8ly/platformauth
// module (#720) so platform-api's surface shares it. audit.go stays here —
// it imports internal/audit, which platformauth must not depend on.
//
// The names below are thin aliases onto that module rather than a rewrite
// of every call site. A type alias (`type X = platformauth.X`) is the same
// type as platformauth.X, so no conversion is needed either way.
package platformadmin

import "github.com/mark8ly/platformauth"

// Auth middleware, context keys, and the capability enforcement matrix.
// audit.buildEntry and every handler in this package read CtxOperatorID /
// CtxCapability unqualified — see this package's doc comment on audit.go.
type (
	AuthConfig = platformauth.AuthConfig
	IAMAuth    = platformauth.IAMAuth
)

var RequirePlatformAuth = platformauth.RequirePlatformAuth

const (
	CtxOperatorID = platformauth.CtxOperatorID
	CtxCapability = platformauth.CtxCapability

	MountPrefix = platformauth.MountPrefix

	CapabilityValueChecked = platformauth.CapabilityValueChecked
)

var CapabilityKey = platformauth.CapabilityKey

// RequiredWriteCapabilities and RequiredReadCapabilities are maps —
// assigning them here binds this name to the SAME underlying map
// platformauth holds, not a copy, so there remains exactly one production
// matrix regardless of which package name a route declaration is read
// through.
var (
	RequiredWriteCapabilities = platformauth.RequiredWriteCapabilities
	RequiredReadCapabilities  = platformauth.RequiredReadCapabilities
)
