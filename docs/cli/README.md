> Historical GIP/GKE implementation notes. The current release uses AWS/Cognito and a store-bound CLI grant. See [AWS release notes](aws-release.md) and the [current CLI guide](../../cli/README.md).

# Admin API and CLI work

- [Admin review, complete UI task matrix, findings and auth contracts](admin-review.md)
- [Generated API declarations, UI routes, server actions and API clients](api-inventory.md)
- [Machine-readable API declaration inventory](api-inventory.json)
- [CLI architecture, permissions, browser consent and delivery plan](design.md)
- [Implemented CLI commands and local usage](../../cli/README.md)
- [Local build, compiled-binary smoke test and walkthrough](local-testing.md)
- [Validation evidence and limitations](validation.md)

Regenerate the inventory from the repository root with `make admin-api-inventory`.
