> Historical GIP/GKE implementation notes. The current release uses AWS/Cognito and a store-bound CLI grant. See [AWS release notes](aws-release.md) and the [current CLI guide](../../cli/README.md).

# Browser CLI login release requirements

Local implementation and acceptance checks are complete. Live browser login is unavailable until the admin app, admin API and gateway routing are released together. Local browser checks use synthetic identity fixtures; production identity-provider and authorization acceptance remain pending.

## Owning changes

| Owner | Required change |
|---|---|
| This repository, admin app | Release `/cli/login`, its server actions and middleware policy, protocol header `X-Mark8ly-CLI-Protocol: 1`, callback CSP and origin referrer policy. |
| This repository, marketplace API admin engine | Release protected `GET /api/v1/cli/context` registration. Preserve bearer verification and staff authorization. |
| `../tesserix-k8s/charts/apps/mark8ly-admin/values.yaml` | Pin the tested new admin image. |
| `../tesserix-k8s/charts/apps/mark8ly-marketplace-api-admin/values.yaml` | Pin the tested new API image. |
| `../tesserix-k8s/charts/apps/mark8ly-storefront/templates/virtualservice-wildcard.yaml` | Add the exact context route below before the `api.mark8ly.com` storefront catch-all. Existing `/api/v1/mobile/admin/` routing already targets admin. |

Required gateway rule inside the existing enabled `apiHost` block:

```yaml
    - match:
        - authority:
            exact: "api.mark8ly.com"
          uri:
            exact: /api/v1/cli/context
      route:
        - destination:
            host: {{ .Values.apiHost.adminServiceName }}.{{ .Values.namespace }}.svc.cluster.local
            port:
              number: {{ .Values.apiHost.servicePort }}
      timeout: 30s
```

This is a proposed infrastructure change, not an applied change. No new secrets or schema changes are required. Namespace in the owning chart is `mark8ly`. Before any live action, verify the active cloud account/project, cluster/context, region, namespace and exact releases against the authorized target.

## Release gates

1. Resolve the existing full API build blocker: the unrelated untracked `storefront/cart_holds.go` imports missing `internal/inventory`. Focused affected-package checks pass, but the full API artifact is not validated. Preserve those checkout changes.
2. Build and validate both immutable images, and render/lint the gateway chart with the proposed rule. Image tags are intentionally not invented here.
3. Obtain named production rollout approval. AGENTS.md requires explicit approval for a production rollout; no commit or push is authorized by the current task.
4. Apply the approved image pins and gateway rule through the owning GitOps repository. Observe release readiness and route behavior.
5. Verify unauthenticated `GET https://admin.mark8ly.com/cli/login` returns 200 with protocol header `1`, and `GET https://api.mark8ly.com/api/v1/cli/context` returns 401 without redirects. Neither probe should carry credentials.
6. The user runs `./cli/bin/mark8ly login https://wear-your-art-admin.mark8ly.com`, signs in and approves **Connect CLI**. Verify `status`, `stores` and a product read against the authorized store. Check denied access remains denied. Never record tokens in evidence.

Until these gates pass, the CLI intentionally returns a structured deployment error before opening a broken login page. Passing availability probes alone does not prove authentication or tenant access.
