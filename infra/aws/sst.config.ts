/// <reference path="./.sst/platform/config.d.ts" />

// mark8ly on AWS (ap-south-1). The VPC comes from aws-foundation (SSM /platform/network/*);
// everything mark8ly-specific is here. One stage per account:
//   npx sst deploy --stage development   (tesserix-development)
//   npx sst deploy --stage production    (tesserix-prod)
//
// Shape (design A, see AGENTS.md): the HTTP APIs run on Lambda with RUN_WORKERS=false behind
// the Lambda Web Adapter; one always-on Fargate task runs the same binaries with their
// background loops and crons. Migrations are one-off Fargate tasks. Sign-in is Cognito
// (sellers and shoppers pools), mail is SES, roles live in Postgres (AUTHZ_BACKEND=postgres).

const ACCOUNTS: Record<string, string> = {
  development: "737498657979",
  production: "838547582458",
};

// Tesserix platform-api (tesserix-home infra/aws, platform account): platform support tickets, the
// announcements banner and the plan and promo catalogs, over its IAM-only function URL. Production
// only. Its resource policy admits exactly the roles in TESSERIX_CALLERS, by these pinned names, so
// renaming one here breaks the call until tesserix-home's list matches. The URL is the function
// URL tesserix-home's stack prints (not secret); empty keeps the features off.
const TESSERIX_PLATFORM_API = {
  functionArn: "arn:aws:lambda:ap-south-1:916521377677:function:tesserix-platform-api",
  url: "https://c3vtxdxpm5hy74jepo73i6b5qy0cjggj.lambda-url.ap-south-1.on.aws",
  // Must match the mode of /mark8ly/production/stripe/billing-secret-key: a test key resolving live
  // lookup keys (or the reverse) fails closed, but only once a merchant tries to pay. It is live.
  catalogMode: "live" as "test" | "live",
};
// Production alarms about the alert path itself (the Slack forwarder failing) email this
// address. A shared operations mailbox, not a person's address: this repository is public.
const ALERTS_FALLBACK_EMAIL = "alerts@mark8ly.com";
// Stripe Connect per stage: sellers connect their own Stripe account by OAuth.
// Turn on only after /mark8ly/<stage>/stripe/connect-{secret-key,client-id,
// webhook-secret} exist in that account's SSM, or the API cannot start.
const STRIPE_CONNECT: Record<string, boolean> = { development: true, production: true };
// Connect with Square per stage: sellers connect their own Square account by OAuth.
// Turn on only after /mark8ly/<stage>/square/{app-id,app-secret,webhook-signature-key}
// exist in that account's SSM, or the API cannot start. A sandbox app on development.
const SQUARE_CONNECT: Record<string, boolean> = { development: true, production: false };
// Sentry error reporting per stage. Turn on only after the owner creates, in that account's
// Secrets Manager, /mark8ly/<stage>/sentry/marketplace-api-dsn and /mark8ly/<stage>/sentry/web-dsn
// (docs/runbooks/sentry.md): a missing secret fails the deploy. Off, nothing reports.
const SENTRY: Record<string, boolean> = { development: true, production: true };
// Live chat with the Tesserix team in the admin. Off: no chat menu, no Chat in the Help
// button, /support/chat goes to Tickets. Turn on per stage and deploy.
const LIVE_CHAT: Record<string, boolean> = { development: false, production: false };
const TESSERIX_CALLERS = {
  adminServer: "mark8ly-production-admin-server",
  marketplaceAdmin: "mark8ly-production-marketplace-admin",
  backendTask: "mark8ly-production-backend-task",
};

export default $config({
  app(input) {
    const stage = input?.stage ?? "";
    if (!ACCOUNTS[stage]) throw new Error(`unknown stage "${stage}": use ${Object.keys(ACCOUNTS).join(" or ")}`);
    const prod = stage === "production";

    return {
      name: "mark8ly",
      home: "aws",
      removal: prod ? "retain" : "remove",
      protect: prod,
      providers: {
        random: "4.21.6",
        aws: {
          version: "7.58.0", // SST defaults to 7.20.0, which rejects nodejs26.x.
          region: "ap-south-1",
          // Refuses to run against the wrong account, whatever credentials are loaded.
          allowedAccountIds: [ACCOUNTS[stage]],
          // CI (OIDC) and `eval "$(aws configure export-credentials --profile ... --format env)"`
          // put credentials in the environment; otherwise use the CLI profile. SST cannot follow
          // the `aws login` source_profile chain itself.
          ...(process.env.AWS_ACCESS_KEY_ID ? {} : { profile: prod ? "tesserix-prod" : "tesserix-development" }),
        },
        // Production's mark8ly.com is a Cloudflare zone: only the certificate validation record is
        // written there (CLOUDFLARE_API_TOKEN, DNS edit on the zone).
        ...(prod ? { cloudflare: "6.15.0" } : {}),
      },
    };
  },

  async run() {
    const { verifySharedDevelopment } = await import("./scripts/shared-development.mjs");
    const { retainRuntimeImage, developmentImageTag } = await import("./scripts/runtime-image.mjs");
    // Phase 2 rollout on a stage that still runs OpenFGA (development). One deploy per step:
    //   1  Cognito, SES, the sign-in settings and the AuthzImport task. The storefront gives up
    //      *.<base> (CloudFront refuses an alias that another distribution holds), so it is
    //      offline at its hostnames until step 2. Then run MarketplaceMigrate and AuthzImport.
    //   2  The Web router takes *.<base> and serves the storefront and the admin app.
    //   3  OpenFGA goes: its container, OpenfgaMigrate and AuthzImport.
    // See README, "Phase 2 rollout".
    const rollout: number = 3;
    const keepOpenfga = rollout < 3;

    const stage = $app.stage;
    const prod = stage === "production";
    const { buildEnvironment } = await import("./scripts/build-environment.mjs");
    $util.runtime.registerStackTransformation(({ type, props, opts }) => {
      if (type !== "command:local:Command") return undefined;
      return { props: { ...props, environment: $util.output(props.environment).apply(buildEnvironment) }, opts };
    });
    // Every Lambda this config creates (sst.aws.Function, Nextjs servers, triggers, subscribers)
    // is checked against AWS's 4 KB environment limit before AWS refuses the update mid-deploy.
    const { validateLambdaEnvironment, lambdaSsm } = await import("./scripts/lambda-environment.mjs");
    $transform(aws.lambda.Function, (args) => {
      if (args.environment) {
        args.environment = $output(args.environment).apply(environment => {
          if (environment?.variables) validateLambdaEnvironment(environment.variables);
          return environment;
        });
      }
    });
    const { buildVersion } = await import("../../scripts/cli-release/version.mjs");
    const { readFileSync } = await import("node:fs");
    // Non-secret identity pins shared with the restricted development verifier.
    const TESSERIX_FEDERATION = JSON.parse(readFileSync(`${$cli.paths.root}/../../packages/platformauth/console-identity.json`, "utf8"));
    const releaseRevision = (await import("node:child_process")).execFileSync("git", ["describe", "--always", "--dirty", "--abbrev=40"], { encoding: "utf8" }).trim();
    const cliProtocol = JSON.parse(readFileSync(`${$cli.paths.root}/../../cli/internal/command/protocol.json`, "utf8"));
    const cliChannel = prod ? "production" : "development";
    const cliVersion = buildVersion(cliProtocol.version, releaseRevision, cliChannel, process.env.MARK8LY_CLI_PRODUCTION_VERSION || undefined);
    const region = "ap-south-1";
    const account = ACCOUNTS[stage];
    const ssmPrefix = `/mark8ly/${stage}`;
    // Every key the Android admin app may be installed with, per stage: the upload key AND Google Play's
    // app-signing key. Empty keeps Android passkeys off (API accepts no Android origin, assetlinks serves []).
    const androidAdminCerts: string[] = JSON.parse(readFileSync(`${$cli.paths.root}/android-admin-certs.json`, "utf8"))[stage];
    const {shippingDeployment} = await import("./scripts/shipping-connections.mjs");
    const managedShipping = shippingDeployment(stage, JSON.parse(readFileSync(`${$cli.paths.root}/shipping-connections.json`, "utf8")), {region, account});
    const { shippitSandboxDeployment } = await import("./scripts/shippit-sandbox.mjs");
    const shippitSandbox = shippitSandboxDeployment(stage, JSON.parse(readFileSync(`${$cli.paths.root}/shippit-sandbox.json`, "utf8")), {region, account});
    const { stationAccess, provisionerEnvironment } = await import("./scripts/shipstation.mjs");
    const station = stationAccess(stage, {region, account});
    const stationRead = station ? [{ actions: ["sts:AssumeRole"], resources: [station.readerRole, station.easyship.readerRole, station.stripe.readerRole] }] : [];
    const { shippitManualDeployment } = await import("./scripts/shippit-manual.mjs");
 const shippitManual = shippitManualDeployment(stage, JSON.parse(readFileSync(`${$cli.paths.root}/shippit-manual.json`, "utf8")), {region, account});

    const { callDashboard, mediaPolicy, scanPermissions, scanPrincipal, logProtection, wafPolicy, quotaPermissions, originViewerInjection, sellerIdentityPermissions } = await import("./scripts/security-policy.mjs");
    // Use the resource output so SST-generated Lambda and Fargate group names
    // (including names retained across updates) follow the actual log group.
    $util.runtime.registerStackTransformation(({ type, resource, name, opts }) => {
      if (type === "aws:cloudwatch/logGroup:LogGroup") {
        const group = resource as aws.cloudwatch.LogGroup;
        new aws.cloudwatch.LogDataProtectionPolicy(name + "Privacy", {
          logGroupName: $output(true).apply(() => group.name),
          policyDocument: JSON.stringify(logProtection()),
        }, { provider: opts.provider });
      }
      return undefined;
    });
    const edgeProvider = new aws.Provider("SecurityEdge", { region: "us-east-1", allowedAccountIds: [account] });
    const edgeWaf = new aws.wafv2.WebAcl("Mark8lyEdgeWaf", wafPolicy(stage, "CLOUDFRONT"), { provider: edgeProvider });
    const authWaf = new aws.wafv2.WebAcl("Mark8lyAuthWaf", wafPolicy(stage, "REGIONAL"));
    const wafArn = (scope: "cloudfront" | "cognito") => scope === "cloudfront" ? edgeWaf.arn : authWaf.arn;
    $transform(sst.aws.Cdn, args => { args.webAclArn = edgeWaf.arn; });
    const quotaTable = new aws.dynamodb.Table("ApiQuotas", {
      billingMode: "PAY_PER_REQUEST", hashKey: "id", attributes: [{ name: "id", type: "S" }],
      ttl: { attributeName: "expires", enabled: true }, serverSideEncryption: { enabled: true },
    });
    const quotaAccess = quotaPermissions(quotaTable.arn);
    const enforceOriginGuard = process.env.MARK8LY_ORIGIN_GUARD_MODE !== "prepare";
    new aws.ssm.Parameter("OriginGuardStatus", {
      name: `${ssmPrefix}/security/origin-guard-enforced`, type: "String", value: String(enforceOriginGuard),
    });
    const originKey = new random.RandomPassword("OriginGuardKey", { length: 64, special: false });
    const originSecret = new aws.ssm.Parameter("OriginGuardSecret", {
      name: `${ssmPrefix}/origin-guard`, type: "SecureString", value: originKey.result,
    });
    const originInjection = String(originViewerInjection());
    const proofName = `${$app.name}-${stage}-OriginProofEdgeFn`;
    const proofRole = new aws.iam.Role("OriginProofRole", {
      name: `${$app.name}-${stage}-origin-proof`,
      assumeRolePolicy: JSON.stringify({ Version: "2012-10-17", Statement: [{ Effect: "Allow", Action: "sts:AssumeRole", Principal: { Service: ["lambda.amazonaws.com", "edgelambda.amazonaws.com"] } }] }),
    });
    const proofPolicy = new aws.iam.RolePolicy("OriginProofPolicy", {
      role: proofRole.id,
      policy: originSecret.arn.apply(arn => JSON.stringify({ Version: "2012-10-17", Statement: [
        { Effect: "Allow", Action: ["ssm:GetParameter"], Resource: [arn] },
        { Effect: "Allow", Action: ["kms:Decrypt"], Resource: "*", Condition: { StringEquals: { "kms:ViaService": `ssm.${region}.amazonaws.com`, "kms:CallerAccount": account } } },
        { Effect: "Allow", Action: ["logs:CreateLogGroup", "logs:CreateLogStream", "logs:PutLogEvents"], Resource: [`arn:aws:logs:*:${account}:log-group:/aws/lambda/*${proofName}*`] },
      ] })),
    });
    const { build } = await import("esbuild");
    const proofBundle = `${$cli.paths.root}/.sst/origin-proof/index.mjs`;
    await build({
      entryPoints: [`${$cli.paths.root}/functions/origin-proof.mjs`], outfile: proofBundle,
      bundle: true, platform: "node", target: "node24", format: "esm", minify: true,
      define: { "process.env.ORIGIN_GUARD_PARAMETER": JSON.stringify(`${ssmPrefix}/origin-guard`) },
    });
    // Direct ZIP upload keeps this EdgeFn inside the existing regional SCP boundary;
    // no US East SST bootstrap parameter or asset bucket is required.
    const originProof = new aws.lambda.Function("OriginProof", {
      name: proofName, role: proofRole.arn, runtime: "nodejs24.x", architectures: ["x86_64"],
      handler: "index.handler", memorySize: 512, timeout: 10, publish: true,
      code: new $util.asset.AssetArchive({ "index.mjs": new $util.asset.FileAsset(proofBundle) }),
    }, { provider: edgeProvider, dependsOn: [proofPolicy] });
    const proofAssociation = { eventType: "origin-request", lambdaArn: originProof.qualifiedArn, includeBody: false };
    // Static outage page: origin-response EdgeFn, no dependencies and no SSM access (logs only).
    const outageName = `${$app.name}-${stage}-OutagePageEdgeFn`;
    const outageRole = new aws.iam.Role("OutagePageRole", {
      name: `${$app.name}-${stage}-outage-page`,
      assumeRolePolicy: JSON.stringify({ Version: "2012-10-17", Statement: [{ Effect: "Allow", Action: "sts:AssumeRole", Principal: { Service: ["lambda.amazonaws.com", "edgelambda.amazonaws.com"] } }] }),
    });
    const outagePolicy = new aws.iam.RolePolicy("OutagePagePolicy", {
      role: outageRole.id,
      policy: JSON.stringify({ Version: "2012-10-17", Statement: [
        { Effect: "Allow", Action: ["logs:CreateLogGroup", "logs:CreateLogStream", "logs:PutLogEvents"], Resource: [`arn:aws:logs:*:${account}:log-group:/aws/lambda/*${outageName}*`] },
      ] }),
    });
    const outagePage = new aws.lambda.Function("OutagePage", {
      name: outageName, role: outageRole.arn, runtime: "nodejs24.x", architectures: ["x86_64"],
      handler: "index.handler", memorySize: 128, timeout: 5, publish: true,
      code: new $util.asset.AssetArchive({ "index.mjs": new $util.asset.FileAsset(`${$cli.paths.root}/functions/outage-page.mjs`) }),
    }, { provider: edgeProvider, dependsOn: [outagePolicy] });
    const outageAssociation = { eventType: "origin-response", lambdaArn: outagePage.qualifiedArn, includeBody: false };
    $transform(aws.cloudfront.Distribution, (args, _opts, name) => {
      if (name.startsWith("Web") || name.startsWith("Onboarding")) {
        args.defaultCacheBehavior = $output(args.defaultCacheBehavior).apply(behavior => ({ ...behavior, lambdaFunctionAssociations: [proofAssociation, outageAssociation] }));
      }
    });
    $transform(sst.aws.Router, args => { args.edge = { ...args.edge, viewerRequest: { injection: originInjection } }; });
    const paramArn = (name: string) => `arn:aws:ssm:${region}:${account}:parameter${ssmPrefix}/${name}`;
    // The Parameters and Secrets extension serves SSM_ENV to the Lambdas.
    const ssmLayer = aws.ssm.getParameterOutput({
      name: "/aws/service/aws-parameters-and-secrets-lambda-extension/arm64/latest",
    }).value;

    // ─── Network (owned by aws-foundation) ──────────────────────────────
    const net = (n: string) => aws.ssm.getParameterOutput({ name: `${prod ? "/platform/network" : "/platform/development-next/network"}/${n}` }).value;
    const vpcId = net("vpc-id");
    const privateSubnets = net("private-subnet-ids").apply((v) => v.split(","));

    const productionAppSg = prod ? new aws.ec2.SecurityGroup("App", {
      vpcId,
      description: "mark8ly Lambdas and Fargate tasks",
      // The backend task's internal API (8087) and, while it runs, OpenFGA (8080), reached by the Lambdas.
      ingress: (keepOpenfga ? [8080, 8087] : [8087]).map((port) => ({ protocol: "tcp", fromPort: port, toPort: port, self: true })),
      egress: [{ protocol: "-1", fromPort: 0, toPort: 0, cidrBlocks: ["0.0.0.0/0"] }],
    }) : undefined;
    const sharedPostgres = (field: string) =>
      aws.ssm.getParameterOutput({ name: `${prod ? "/platform/postgres" : "/platform/development-next/postgres"}/${field}`, withDecryption: false }).value;
    if (!prod) aws.ec2.SecurityGroup.get("Db", sharedPostgres("security-group-id"));

    const namespace = prod ? new aws.servicediscovery.PrivateDnsNamespace("Internal", {
      name: "mark8ly.internal",
      vpc: vpcId,
    }) : new aws.servicediscovery.PrivateDnsNamespace("SharedInternal", {
      name: "mark8ly.shared.internal",
      vpc: vpcId,
    });
    const appSg = prod ? productionAppSg! : aws.ec2.SecurityGroup.get("SharedApp", sharedPostgres("clients/mark8ly/security-group-id"));
    const appSecurityGroups = prod ? [appSg.id, sharedPostgres("clients/mark8ly/security-group-id")] : [appSg.id];
    const sharedInstance = prod ? undefined : aws.rds.getInstanceOutput({
      dbInstanceIdentifier: sharedPostgres("instance-id"),
    });
    const sharedHost = sharedInstance && $util.all([sharedInstance, vpcId,
      aws.rds.getSubnetGroupOutput({name: sharedInstance.dbSubnetGroup}).vpcId,
      aws.ec2.getSecurityGroupOutput({id: appSg.id}).vpcId,
    ]).apply(([instance, network, databaseNetwork, clientNetwork]) => {
      if (network !== databaseNetwork || network !== clientNetwork) throw new Error("Shared dev network mismatch");
      return verifySharedDevelopment({...instance, vpcId: network});
    });
    const sharedAdmin = prod ? undefined : $util.secret(aws.secretsmanager.getSecretVersionOutput({
      secretId: sharedPostgres("admin-secret-arn"),
    }).secretString).apply(value => JSON.parse(value) as {username: string; password: string});

    // ─── Database ───────────────────────────────────────────────────────
    // Both stages reference a foundation-owned instance; this stack never creates one.
    // Production's (aws-foundation shared/prod) keeps its master password in the RDS-managed
    // secret, so it is read from there; Postgres.get needs an sst:lookup:password tag it lacks.
    const db = prod
? (() => {
          const admin = aws.secretsmanager
            .getSecretVersionOutput({ secretId: sharedPostgres("admin-secret-arn") })
            .secretString.apply((s) => JSON.parse(s) as { username: string; password: string });
          return {
            username: admin.username,
            password: $util.secret(admin.password),
            host: sharedPostgres("endpoint"),
            port: sharedPostgres("port"),
          };
        })()
      : {
          host: sharedHost!,
          port: sharedInstance!.port,
          username: sharedAdmin!.username,
          password: sharedAdmin!.password,
        };
    const migratorUrl = (database: string) =>
      $interpolate`postgres://${db.username}:${db.password.apply(encodeURIComponent)}@${db.host}:${db.port}/${database}?sslmode=require`;
    const migratorParam = new aws.ssm.Parameter("MarketplaceMigratorUrl", {
      name: `${ssmPrefix}/db/marketplace-migrator-url`,
      type: "SecureString",
      value: migratorUrl("mark8ly_marketplace_api"),
    });

    // ─── Secrets ────────────────────────────────────────────────────────
    // SSM SecureStrings, values set by hand (console or stdin, never --value). Each consumer is
    // granted exactly the names it lists. The platform half of the binary signs and checks its
    // internal calls with the same two parameters the marketplace half uses for the other side.
    // Google sign-in (sellers in admin, shoppers on storefronts), handled by marketplace-api.
    // Its two parameters must exist before a stage turns this on: a missing one stops the API.
    const sharedResendArn = prod ? undefined : (await aws.ssm.getParameter({
      name: "/platform/development/messaging/resend-api-key-arn", withDecryption: false,
    })).value;
    if (sharedResendArn && !sharedResendArn.startsWith(`arn:aws:secretsmanager:${region}:${account}:secret:/shared/development/resend/api-key-`)) {
      throw new Error("Shared Resend credential must belong to development in this account and region");
    }
    // Merchant app OAuth clients (iOS, Android) in Google project
    // mark8ly-prod. The web client (GOOGLE_CLIENT_ID) is accepted too.
    // Empty keeps app Google sign-in off ("not available yet").
    const mobileGoogleClientIds: string[] = ["290737078562-h93d4g6fm3pbhu7soohc1igu7cq0qvtv.apps.googleusercontent.com"]; // iOS; Android sign-in uses the web client as audience
    const googleSignin = true; // prod client: Google project mark8ly-prod, redirect admin.mark8ly.com/auth/google/callback
    // Non-secret shipping metadata uses a free Standard parameter to stay below
    // Lambda's 4 KB environment limit. Credential values remain separate SecureStrings.
    const managedShippingConfig = managedShipping.configuration
      ? new aws.ssm.Parameter("ManagedShippingConnections", {
          name: `${ssmPrefix}/${managedShipping.configuration.path}`,
          type: "String",
          tier: "Standard",
          value: managedShipping.configuration.value,
        })
      : undefined;
    const shippingConfigDependencies = managedShippingConfig ? [managedShippingConfig] : [];
    // Android signing-key fingerprints (~95 bytes each) are read from SSM on MarketplaceAdmin:
    // inline, they push its environment past AWS's 4 KB. Not secret; SSM refuses an empty value.
    const androidCertsParam = androidAdminCerts.length
      ? new aws.ssm.Parameter("WebauthnAndroidCerts", { name: `${ssmPrefix}/webauthn/android-certs`, type: "String", value: androidAdminCerts.join(",") })
      : undefined;
    const adminRuntimeDependencies = [...shippingConfigDependencies, ...(androidCertsParam ? [androidCertsParam] : [])];
    // Secret names only; the API reads its DSN at runtime. The web DSN is inlined into the
    // browser bundle at build (it is public there by design), so it is read at deploy.
    const sentryApiDsn = SENTRY[stage]
      ? (await aws.secretsmanager.getSecret({ name: `/mark8ly/${stage}/sentry/marketplace-api-dsn` })).arn
      : undefined;
    const sentryWebEnv: Record<string, $util.Input<string>> = SENTRY[stage]
      ? {
          NEXT_PUBLIC_SENTRY_DSN: $util.secret(aws.secretsmanager.getSecretVersionOutput({ secretId: `/mark8ly/${stage}/sentry/web-dsn` }).secretString),
          NEXT_PUBLIC_SENTRY_ENVIRONMENT: stage,
        }
      : {};
    const marketplaceSecrets: Record<string, string> = {
      ...(managedShipping.configuration
        ? { MANAGED_SHIPPING_CONNECTIONS: managedShipping.configuration.path }
        : {}),
      DATABASE_URL: "marketplace-api/database-url",
      MARKETPLACE_INTERNAL_AUTH_SECRET: "internal-auth-secret",
      MARKETPLACE_PLATFORM_API_SECRET: "platform-internal-auth-secret",
      INTERNAL_AUTH_SECRET: "platform-internal-auth-secret",
      AUDIT_INGEST_SECRET: "audit-ingest-secret",
      MARKETPLACE_STOREFRONT_KEY: "storefront-key",
      CUSTOMER_SESSION_SECRET: "marketplace-api/customer-session-secret",
      ENCRYPTION_KEY: "marketplace-api/encryption-key",
      // Seller session cookies, TOTP secrets and admin handoff codes (16/24/32 raw characters).
      SESSION_ENCRYPT_KEY: "auth/session-encrypt-key",
      EMAIL_OTP_PEPPER: "auth/email-otp-pepper",
      // mark8ly's own subscription billing (test-mode key on development).
      STRIPE_BILLING_SECRET_KEY: "stripe/billing-secret-key",
      STRIPE_BILLING_WEBHOOK_SECRET: "stripe/billing-webhook-secret",
      ...(STRIPE_CONNECT[stage]
        ? {
            STRIPE_CONNECT_SECRET_KEY: "stripe/connect-secret-key",
            STRIPE_CONNECT_CLIENT_ID: "stripe/connect-client-id",
            STRIPE_CONNECT_WEBHOOK_SECRET: "stripe/connect-webhook-secret",
          }
        : {}),
      ...(SQUARE_CONNECT[stage]
        ? {
            SQUARE_APP_ID: "square/app-id",
            SQUARE_APP_SECRET: "square/app-secret",
            SQUARE_WEBHOOK_SIGNATURE_KEY: "square/webhook-signature-key",
          }
        : {}),
      // Copied unchanged from OpenBao (homechef/homechef-api/fe3dr-resend-api-key, shared).
      RESEND_API_KEY: sharedResendArn ?? "resend/api-key",
      // Signing secret of the Resend webhook pointed at admin.<base>/webhooks/resend.
      RESEND_WEBHOOK_SECRET: "resend/webhook-secret",
      // Operator notices (new signup, account deleted) go to the support channel; alarms use
      // slack/alerts-webhook (their own channel). Production only: development has no webhook,
      // and a missing parameter stops the API.
      ...(prod ? { SLACK_WEBHOOK_URL: "slack/notices-webhook" } : {}),
      ...(googleSignin ? { GOOGLE_CLIENT_ID: "google/client-id", GOOGLE_CLIENT_SECRET: "google/client-secret" } : {}),
      ...(sentryApiDsn ? { SENTRY_DSN: sentryApiDsn } : {}),
    };
    // Paths relative to SSM_PREFIX: the prefix repeated on every entry pushed MarketplaceAdmin past 4 KB.
    const asLambdaSsm = (s: Record<string, string>) => lambdaSsm(ssmPrefix, s);
    const asTaskSsm = (s: Record<string, string>) =>
      Object.fromEntries(Object.entries(s).map(([k, v]) => [k, v.startsWith("arn:") ? v : paramArn(v)]));
    const ssmRead = (s: Record<string, string>) => [
      { actions: ["ssm:GetParameter"], resources: [...new Set(Object.values(s))].filter(v => !v.startsWith("arn:")).map(paramArn) },
      ...([...new Set(Object.values(s))].some(v => v.startsWith("arn:aws:secretsmanager:"))
        ? [{ actions: ["secretsmanager:GetSecretValue"], resources: [...new Set(Object.values(s))].filter(v => v.startsWith("arn:aws:secretsmanager:")) }] : []),
      // SecureStrings use the account's aws/ssm key; decrypt only through SSM.
      {
        actions: ["kms:Decrypt"],
        resources: ["*"],
        conditions: [{ test: "StringEquals", variable: "kms:ViaService", values: [`ssm.${region}.amazonaws.com`] }],
      },
    ];

    // Plain (non-secret) settings shared by the API Lambdas and the backend task.
    // ENV=prod on every stage: it turns on the secret checks and keeps the e2e helper
    // routes unmounted, which matters because development carries a copy of prod data.
    // Each stage serves its own base domain; its Route 53 zone is created in aws-foundation.
    const BASE_DOMAINS: Record<string, string> = { development: "dev.mark8ly.com", production: "mark8ly.com" };
    const base = BASE_DOMAINS[stage];
    // override: ACM gives `<base>` and `*.<base>` the same validation CNAME, so the onboarding
    // and storefront certificates both write that one record.
    const dns = prod ? undefined : sst.aws.dns({ zone: aws.route53.getZoneOutput({ name: base }).zoneId, override: true });
    // Production: mark8ly.com stays on Cloudflare, proxied to GKE until cutover, and the stack never
    // writes those live records. It gets one CloudFront certificate (apex + wildcard, validated
    // through Cloudflare); the cutover points the records at the CloudFront targets in the outputs
    // by hand, so rolling back is one DNS edit.
    const siteCert = prod
      ? (() => {
          const usEast1 = new aws.Provider("UsEast1", {
            region: "us-east-1",
            ...(process.env.AWS_ACCESS_KEY_ID ? {} : { profile: "tesserix-prod" }),
          });
          const cert = new aws.acm.Certificate(
            "SiteCert",
            { domainName: base, subjectAlternativeNames: [`*.${base}`], validationMethod: "DNS" },
            { provider: usEast1 },
          );
          // The apex and its wildcard share one validation record.
          const v = cert.domainValidationOptions.apply((o) => o[0]);
          const record = new cloudflare.DnsRecord("SiteCertValidation", {
            zoneId: cloudflare.getZonesOutput({ name: base }).results.apply((z) => z[0].id),
            name: v.resourceRecordName.apply((n) => n.replace(/\.$/, "")),
            type: v.resourceRecordType,
            content: v.resourceRecordValue.apply((c) => c.replace(/\.$/, "")),
            ttl: 60,
            proxied: false,
          });
          return new aws.acm.CertificateValidation(
            "SiteCertValid",
            { certificateArn: cert.arn, validationRecordFqdns: [v.resourceRecordName] },
            { provider: usEast1, dependsOn: [record] },
          ).certificateArn;
        })()
      : undefined;
    // `redirects` (not `aliases`) for hosts that must send visitors to `name`: an alias serves the
    // same pages on a second host, which search engines see as duplicate content.
    const domain = (name: string, aliases?: string[], redirects?: string[]) => {
      const extra = { ...(aliases ? { aliases } : {}), ...(redirects ? { redirects } : {}) };
      return prod ? { name, ...extra, dns: false as const, cert: siteCert } : { name, ...extra, dns };
    };

    // ─── Media: S3 behind cdn.<base> ────────────────────────────────────
    // Public product media is read through CloudFront only; buyer artwork (private) is only
    // ever reached through presigned URLs. Browsers upload straight to S3 with presigned PUTs.
    const uploadCors = {
      allowOrigins: [`https://${base}`, `https://*.${base}`],
      allowMethods: ["PUT", "GET"] as ("PUT" | "GET")[],
      allowHeaders: ["*"],
    };
    function protectedMedia(name: string, publicMedia: boolean) {
      const scanner = new aws.iam.Role(name + "Scanner", {
        assumeRolePolicy: JSON.stringify({ Version: "2012-10-17", Statement: [{
          Effect: "Allow", Principal: { Service: scanPrincipal }, Action: "sts:AssumeRole",
          Condition: { StringEquals: { "aws:SourceAccount": account },
            ArnLike: { "aws:SourceArn": `arn:aws:guardduty:${region}:${account}:malware-protection-plan/*` } },
        }] }),
      });
      const bucket = new sst.aws.Bucket(name, {
        access: publicMedia ? "cloudfront" : undefined, cors: uploadCors, versioning: true,
        policy: mediaPolicy(scanner.arn, stage),
      });
      const permissions = new aws.iam.RolePolicy(name + "ScanAccess", {
        role: scanner.id, policy: bucket.arn.apply(arn => JSON.stringify(scanPermissions(region, account, arn))),
      });
      new aws.guardduty.MalwareProtectionPlan(name + "Scan", {
        role: scanner.arn, protectedResource: { s3Bucket: { bucketName: bucket.name } },
        actions: [{ taggings: [{ status: "ENABLED" }] }],
      }, { dependsOn: [permissions] });
      new aws.s3.BucketMetric(name + "Requests", { bucket: bucket.name, name: "AllRequests" });
      return bucket;
    }
    const media = protectedMedia("Media", true);
    const mediaPrivate = protectedMedia("MediaPrivate", false);
    // Recheck the current verdict at S3 even after an overwrite or revocation.
    const cachingDisabled = "4135ea2d-6df8-44a3-9df3-4b5a84be39ad";
    const cdn = new sst.aws.Router("Cdn", {
      domain: domain(`cdn.${base}`),
      transform: { cdn: args => {
        args.defaultCacheBehavior = $output(args.defaultCacheBehavior).apply(behavior =>
          ({ ...behavior, cachePolicyId: cachingDisabled }));
      } },
    });
    cdn.routeBucket("/", media);
    // Object access only: what the S3 media store calls (head/get/put/copy/delete). SST's
    // bucket link would grant s3:* including bucket policy and deletion.
    const mediaObjects = {
      actions: ["s3:GetObject", "s3:PutObject", "s3:DeleteObject"],
      resources: [$interpolate`${media.arn}/*`, $interpolate`${mediaPrivate.arn}/*`],
    };
    const mediaEnv = {
      MARKETPLACE_MEDIA_STORE: "s3",
      // Avoid copying every product upload just to set immutable cache headers.
      MARKETPLACE_MEDIA_CACHE_CONTROL: "",
      MARKETPLACE_S3_BUCKET: media.name,
      MARKETPLACE_PRIVATE_S3_BUCKET: mediaPrivate.name,
      MARKETPLACE_MEDIA_PUBLIC_BASE_URL: `https://cdn.${base}`,
    };

    // ─── Mail: SES first, Resend as the per-message fallback ─────────────
    // All mail (API, platform and Cognito codes) goes through SES from the stage's domain; a
    // send SES refuses is retried on Resend. Development carries a copy of prod data, so there
    // EMAIL_RECIPIENT_ALLOWLIST (the same dev-recipients list) is the only way out.
    let emailAllowlist = "";
    // ─── SES, sandboxed ─────────────────────────────────────────────────
    // The stage's domain is the sending identity (DKIM in its zone). Until the account leaves the
    // SES sandbox, mail only reaches verified addresses: development's come from the gitignored
    // dev-recipients.json (see dev-recipients.example.json); each one gets a confirmation email.
    const mailEvents = new sst.aws.SnsTopic("MailEvents");
    // The Backend workers drain this into email_sends (internal/emailevents). Raw delivery stays
    // off: the consumer reads the SNS envelope. Messages it cannot apply land in the DLQ.
    const mailEventsDlq = new sst.aws.Queue("MailEventsDlq");
    const mailEventsQueue = new sst.aws.Queue("MailEventsQueue", { dlq: mailEventsDlq.arn });
    mailEvents.subscribeQueue("MailEventsQueue", mailEventsQueue);
    // AI-assisted setup (internal/aisetup): the APIs queue each stage, AiSetupWorker runs it.
    // Opt-in per stage (DEV_AI_SETUP / PROD_AI_SETUP): set it only once /mark8ly/<stage>/ai-gateway/client
    // exists, because a missing client secret fails the deploy.
    // One receive: a redelivered create would import the products twice. Failures go to the DLQ (alarmed).
    const aiSetup = (prod ? process.env.PROD_AI_SETUP : process.env.DEV_AI_SETUP) === "true"
      ? (() => {
          const dlq = new sst.aws.Queue("AiSetupDlq");
          const queue = new sst.aws.Queue("AiSetupQueue", { visibilityTimeout: "15 minutes", dlq: { queue: dlq.arn, retry: 1 } });
          // MarketplaceAdmin's environment is near 4 KB: the URL goes through SSM_ENV.
          const url = new aws.ssm.Parameter("AiSetupQueueUrl", { name: `${ssmPrefix}/ai-setup/queue-url`, type: "String", value: queue.url });
          return { dlq, queue, url };
        })()
      : undefined;
    const aiGatewayClient = aiSetup
      ? (await aws.secretsmanager.getSecret({ name: `/mark8ly/${stage}/ai-gateway/client` })).arn
      : undefined;
    if (aiSetup) adminRuntimeDependencies.push(aiSetup.url);
    const aiSetupSend = aiSetup ? [{ actions: ["sqs:SendMessage"], resources: [aiSetup.queue.arn] }] : [];
    const mail = new sst.aws.Email("Mail", {
      sender: base,
      // Production: the primary sender (production access). mark8ly.com is on Cloudflare, so its
      // DKIM records were added there by hand (the zone already has its own DMARC record).
      dns: prod ? false : dns,
      events: [{ name: "bounce-complaint", types: ["bounce", "complaint"], topic: mailEvents.arn }],
    });
    // Campaigns send from their own domain and configuration set, so a merchant's bad campaign
    // cannot hurt the reputation of every store's order, invoice and sign-in mail. A subdomain,
    // because the getmark8ly.com root also carries Google Workspace mail. getmark8ly.com is on
    // Cloudflare in another account: its DKIM records are added there by hand.
    const campaignDomain = prod ? "news.getmark8ly.com" : "news-dev.getmark8ly.com";
    const campaignMail = new sst.aws.Email("CampaignMail", {
      sender: campaignDomain,
      dns: false,
      events: [{ name: "bounce-complaint", types: ["bounce", "complaint"], topic: mailEvents.arn }],
    });
    if (!prod) {
      const fs = await import("node:fs");
      // CI has no gitignored file and passes the list in DEV_RECIPIENTS; a CI run with neither
      // must fail, because an empty list deletes every verified recipient.
      const file = `${$cli.paths.root}/dev-recipients.json`;
      const raw = process.env.DEV_RECIPIENTS || (fs.existsSync(file) ? fs.readFileSync(file, "utf8") : "");
      if (!raw && process.env.CI) throw new Error("DEV_RECIPIENTS is not set; refusing to delete the SES recipients");
      const recipients: unknown = raw ? JSON.parse(raw) : [];
      if (!Array.isArray(recipients) || !recipients.every((r) => typeof r === "string" && r.includes("@")))
        throw new Error("dev-recipients.json must be a JSON array of email addresses");
      recipients.forEach((email, i) => new aws.sesv2.EmailIdentity(`MailRecipient${i}`, { emailIdentity: email }));
      emailAllowlist = recipients.join(",");
      // Without the list, development would mail real customers.
      if (!emailAllowlist) throw new Error("development needs dev-recipients.json or DEV_RECIPIENTS: it is the mail allowlist");
    }
    // MarketplaceAdmin reads the allowlist from SSM: inline (~200 bytes) it pushed that Lambda's
    // environment past AWS's 4 KB once BILLING_WRITES_ENABLED was added. Not secret.
    const emailAllowlistParam = emailAllowlist
      ? new aws.ssm.Parameter("EmailRecipientAllowlist", { name: `${ssmPrefix}/email/recipient-allowlist`, type: "String", value: emailAllowlist })
      : undefined;
    if (emailAllowlistParam) adminRuntimeDependencies.push(emailAllowlistParam);
    // SES only sends from a verified identity, and each stage's account verifies its own domain.
    // Resend has mark8ly.com only, so a development fallback through Resend is refused.
    const sender = `noreply@${base}`;
    // Cognito encrypts each code with this key for the CustomEmailSender trigger.
    const cognitoMailKey = new aws.kms.Key("CognitoMailKey", {
      description: `mark8ly ${stage} Cognito custom email sender`,
      enableKeyRotation: true,
      deletionWindowInDays: 7,
      // The default policy trusts only the account; Cognito itself must be allowed to encrypt.
      policy: JSON.stringify({
        Version: "2012-10-17",
        Statement: [
          { Effect: "Allow", Principal: { AWS: `arn:aws:iam::${account}:root` }, Action: "kms:*", Resource: "*" },
          {
            Effect: "Allow",
            Principal: { Service: "cognito-idp.amazonaws.com" },
            Action: "kms:Encrypt",
            Resource: "*",
            Condition: {
              StringEquals: { "aws:SourceAccount": account },
              ArnLike: { "aws:SourceArn": `arn:aws:cognito-idp:${region}:${account}:userpool/*` },
            },
          },
        ],
      }),
    });
    // Sandbox SendEmail also checks the recipient identities, hence identity/* (all ours).
    const sendMail = {
      actions: ["ses:SendEmail"],
      resources: [
        `arn:aws:ses:${region}:${account}:identity/*`,
        $interpolate`arn:aws:ses:${region}:${account}:configuration-set/${mail.configSet}`,
        $interpolate`arn:aws:ses:${region}:${account}:configuration-set/${campaignMail.configSet}`,
      ],
    };

    // ─── Sign-in: Cognito ───────────────────────────────────────────────
    // Username is the email; the API checks passwords server-side with USER_PASSWORD_AUTH through
    // an app client without a secret. Policy = Zitadel's (12, upper, lower, number, symbol).
    // Cognito's own codes (sign-up, reset) go out through SES, Resend as fallback: the
    // CustomEmailSender trigger decrypts each code and sends the branded HTML (packages/aws-runtime).
    const userPool = (name: string, kind: "sellers" | "shoppers") => {
      const pool = new sst.aws.CognitoUserPool(name, {
        usernames: ["email"],
        triggers: {
          kmsKey: cognitoMailKey.arn,
          customEmailSender: {
            handler: "functions/cognito-email-sender.handler",
            architecture: "arm64",
            layers: [ssmLayer],
            environment: {
              COGNITO_POOL: kind,
              KMS_KEY_ARN: cognitoMailKey.arn,
              EMAIL_FROM: sender,
              EMAIL_RECIPIENT_ALLOWLIST: emailAllowlist,
              ...asLambdaSsm({ RESEND_API_KEY: sharedResendArn ?? "resend/api-key" }),
            },
            permissions: [
              sendMail,
              { actions: ["kms:Decrypt"], resources: [cognitoMailKey.arn] },
              ...(sharedResendArn ? [{ actions: ["secretsmanager:GetSecretValue"], resources: [sharedResendArn] }] : [{ actions: ["ssm:GetParameter"], resources: [paramArn("resend/api-key")] }]),
              {
                actions: ["kms:Decrypt"],
                resources: ["*"],
                conditions: [{ test: "StringEquals", variable: "kms:ViaService", values: [`ssm.${region}.amazonaws.com`] }],
              },
            ],
          },
        },
        verify: {
          emailSubject: "Your Mark8ly verification code",
          emailMessage: "Your Mark8ly verification code is {####}",
        },
        transform: {
          userPool: {
            // Sellers guard a store and its money; shoppers abandon checkout over strict rules.
            passwordPolicy:
              kind === "sellers"
                ? {
                    minimumLength: 12,
                    requireLowercase: true,
                    requireUppercase: true,
                    requireNumbers: true,
                    requireSymbols: true,
                    temporaryPasswordValidityDays: 7,
                  }
                : {
                    minimumLength: 8,
                    requireLowercase: false,
                    requireUppercase: false,
                    requireNumbers: false,
                    requireSymbols: false,
                    temporaryPasswordValidityDays: 7,
                  },
            emailConfiguration: {
              emailSendingAccount: "DEVELOPER",
              sourceArn: mail.nodes.identity.arn,
              fromEmailAddress: `Mark8ly <${sender}>`,
              configurationSet: mail.configSet,
            },
            accountRecoverySetting: { recoveryMechanisms: [{ name: "verified_email", priority: 1 }] },
            deletionProtection: prod ? "ACTIVE" : "INACTIVE",
          },
        },
      });
      const client = pool.addClient(`${name}Api`, {
        transform: {
          client: {
            generateSecret: false,
            explicitAuthFlows: ["ALLOW_USER_PASSWORD_AUTH", "ALLOW_REFRESH_TOKEN_AUTH"],
            preventUserExistenceErrors: "ENABLED",
            // Server-side calls only: no hosted UI, no OAuth.
            allowedOauthFlowsUserPoolClient: false,
            allowedOauthFlows: [],
            allowedOauthScopes: [],
            callbackUrls: [],
          },
        },
      });
      return { pool, client };
    };
    const sellers = userPool("Sellers", "sellers");
    const shoppers = userPool("Shoppers", "shoppers");
    {
      for (const [name, p] of [["Sellers", sellers], ["Shoppers", shoppers]] as const) {
        new aws.wafv2.WebAclAssociation(`${name}Waf`, { resourceArn: p.pool.nodes.userPool.arn, webAclArn: wafArn("cognito") });
      }
    }
    // SignUp, InitiateAuth and the other client calls are unauthenticated Cognito APIs; only
    // the Admin* calls need IAM. Restrict these to the account operations implemented by the API.
    // Adds and removes a distribution tenant per merchant domain; CloudFront requests the
    // tenant's ACM certificate in the caller's name.
    const domainPermissions = [
      { actions: ["ssm:GetParameter"], resources: [paramArn("custom-domains")] },
      // White-label app credentials and break-glass logins (APP_SECRETS_SSM_PREFIX): read,
      // written and deleted as SecureStrings under the account's aws/ssm key.
      {
        actions: ["ssm:GetParameter", "ssm:PutParameter", "ssm:DeleteParameter"],
        resources: [paramArn("app-secrets/*")],
      },
      {
        actions: ["kms:Encrypt", "kms:Decrypt", "kms:GenerateDataKey"],
        resources: ["*"],
        conditions: [{ test: "StringEquals", variable: "kms:ViaService", values: [`ssm.${region}.amazonaws.com`] }],
      },
      {
        actions: [
          "cloudfront:CreateDistributionTenant", "cloudfront:GetDistributionTenant", "cloudfront:GetDistributionTenantByDomain",
          "cloudfront:UpdateDistributionTenant",
          "cloudfront:DeleteDistributionTenant", "cloudfront:GetManagedCertificateDetails",
          "cloudfront:GetDistribution", "cloudfront:GetConnectionGroup",
        ],
        resources: [`arn:aws:cloudfront::${account}:*`],
      },
      { actions: ["acm:RequestCertificate", "acm:DescribeCertificate", "acm:ListCertificates"], resources: ["*"] },
    ];
    const authPermissions = [
      sellerIdentityPermissions(sellers.pool.arn),
      {
        // Google sign-in creates and confirms shopper accounts (internal/auth/customer/accounts.go).
        actions: [
          "cognito-idp:AdminGetUser", "cognito-idp:AdminDeleteUser",
          ...(googleSignin ? ["cognito-idp:AdminCreateUser", "cognito-idp:AdminSetUserPassword"] : []),
        ],
        resources: [shoppers.pool.arn],
      },
      sendMail,
    ];
    const sessionCookie = { SESSION_COOKIE_NAME: prod ? "m8_session" : "m8dev_session", SESSION_COOKIE_DOMAIN: `.${base}` };

    // Product analytics (PostHog Cloud EU), one "mark8ly" project (same as GKE) for production
    // and development. POSTHOG_ENVIRONMENT tags every event with the stage, and the project's
    // internal/test filter hides environment=development from insights. The key is the public
    // write-only browser key every visitor receives, so it is plain config, not a secret.
    // The apps read it at runtime (/api/analytics-config) and run PostHog cookieless.
    // Other stages (personal or PR stages) send nothing.
    const analytics: Record<string, string> =
      prod || stage === "development"
        ? {
            POSTHOG_KEY: "phc_ws8aX9u9UR6ZkY5wuwtrsjtbGcLvzpt4bk2yLSTbsG6g",
            POSTHOG_HOST: "https://eu.i.posthog.com",
            POSTHOG_ENVIRONMENT: stage,
          }
        : {};

    // Loom & Craft receives CSS editing only. Removing this grant restores normal plan checks.
    const cssGrant: Record<string, string> = prod ? {
      MARK8LY_CUSTOM_CSS_GRANT: "21d7ca57-1c9d-4ef7-ba2d-b38c601a7acb:449166c5-273b-490b-ae46-005c575b8ddf",
    } : {};
    const marketplaceEnv = {
      ...(sentryApiDsn ? { SENTRY_ENVIRONMENT: stage } : {}),
      ...(managedShippingConfig ? { SHIPPING_REV: managedShippingConfig.version.apply(String) } : {}),
      ...managedShipping.environment,
 ...shippitManual.environment,
      ...station?.environment,
      RATE_LIMIT_TABLE: quotaTable.name,
      RATE_LIMIT_REQUIRE_SHARED: "true",
      ENV: "prod",
      ...(prod ? {} : { DATABASE_ENDPOINT_REVISION: db.host, DB_MAX_OPEN_CONNS: "2" }),
      ENCRYPTION_MODE: "aes",
      MANUAL_DELIVERY: String(!station),
 SHIPPING_SECRET_STORE: "inline", // seller credentials: AES-encrypted in the database (AGENTS.md)
      // Stripe webhooks are registered against this host; unset, dev would claim prod's endpoint.
      // The storefront serves /api/v1/webhooks/* on it (api.<base> rides the *.<base> Router).
      MARKETPLACE_PUBLIC_API_BASE_URL: `https://api.${base}`,
      // Custom domains: the multi-tenant distribution's ids, written below. A parameter, not
      // env, because the distribution depends on the storefront, which depends on these APIs.
      CUSTOM_DOMAINS_PARAM: `${ssmPrefix}/custom-domains`,
      CUSTOM_DOMAIN_CNAME_TARGET: `edge.${base}`,
      // White-label app credentials and break-glass logins: SSM, not OpenBao. The project id
      // only namespaces the credential names; nothing reads it as a GCP project.
      APP_SECRETS_SSM_PREFIX: `${ssmPrefix}/app-secrets`,
      APPCREDS_PROJECT_ID: "mark8ly",
      // The former platform-api, served under /platform. Its mail (sign-in codes, invites,
      // resets) goes through SES like the rest; in the sandbox only to verified recipients.
      PLATFORM_ENABLED: "true",
      // Return and paid-cancel refunds call the payment gateway; off, every refund answers 503.
      REFUND_GATEWAY_ENABLED: "true",
      SLACK_NOTICES_ENABLED: prod ? "true" : "false",
      // SES first (EMAIL_PROVIDER for /platform, EMAIL_PRIMARY_PROVIDER for the marketplace
      // mailers); RESEND_API_KEY makes Resend the per-message fallback.
      EMAIL_PROVIDER: "ses",
      EMAIL_PRIMARY_PROVIDER: "ses",
      EMAIL_FROM: sender,
      EMAIL_RECIPIENT_ALLOWLIST: emailAllowlist,
      ADMIN_BASE_URL_TEMPLATE: `https://{slug}-admin.${base}`,
      STOREFRONT_BASE_URL_TEMPLATE: `https://{slug}.${base}`,
      ONBOARDING_BASE_URL: `https://${base}`,
      ADMIN_RESET_BASE_URL: `https://admin.${base}`,
      NOTIFICATION_SECURITY_URL: `https://admin.${base}/settings/security`,
      IDENTITY_PROVIDER: "cognito",
      AUTHZ_BACKEND: "postgres",
      AUTH_ROUTES_ENABLED: "true",
      COGNITO_SELLER_POOL_ID: sellers.pool.id,
      COGNITO_SELLER_CLIENT_ID: sellers.client.id,
      COGNITO_SHOPPER_POOL_ID: shoppers.pool.id,
      COGNITO_SHOPPER_CLIENT_ID: shoppers.client.id,
      ...(googleSignin ? { GOOGLE_REDIRECT_URL: `https://admin.${base}/auth/google/callback` } : {}),
      // Merchant app native sign-in: public OAuth client ids, not secrets.
      ...(mobileGoogleClientIds.length ? { MOBILE_GOOGLE_CLIENT_IDS: mobileGoogleClientIds.join(",") } : {}),
      MOBILE_APPLE_BUNDLE_IDS: "com.mark8ly.admin",
      WEBAUTHN_RP_ID: base,
      // The App Review account skips the new-device emailed code: the
      // reviewer can't read our mailbox. Exact address, nothing else.
      DEMO_LOGIN_EMAILS: "demo+appreview@mark8ly.com",
      ...sessionCookie,
      ...mediaEnv,
    };

    // ─── Backend task: the background workers (+ OpenFGA until rollout 3) ─
    const cluster = new sst.aws.Cluster("Cluster", {
      vpc: {
        id: vpcId,
        securityGroups: appSecurityGroups,
        containerSubnets: privateSubnets,
        loadBalancerSubnets: privateSubnets,
        cloudmapNamespaceId: namespace.id,
        cloudmapNamespaceName: namespace.name,
      },
    });

    const releaseImageTag = prod ? undefined : developmentImageTag(
      (await import("node:child_process")).execFileSync("git", ["rev-parse", "HEAD"], {cwd: $cli.paths.root, encoding: "utf8"}).trim(),
    );
    const marketplaceImage = { context: "../..", dockerfile: "services/marketplace-api/Dockerfile", target: "runtime", ...(prod ? {} : {tags: [releaseImageTag!]}) };
    const openfgaImage = "openfga/openfga:v1.8.2"; // same version as GKE, so a data copy needs no migration

    // Lambdas reach OpenFGA on the backend task; it reaches its own sidecar on localhost.
    const fgaEnv = (url: $util.Input<string>) => (keepOpenfga ? { MARKETPLACE_FGA_API_URL: url, FGA_API_URL: url } : {});

    // ─── Callers of Tesserix platform-api (production only) ─────────────
    // Pinned role names (TESSERIX_CALLERS) and invoke on its function, both before the URL is
    // known: tesserix-home's resource policy names these roles, and refuses ones that don't exist.
    const tesserixInvoke = prod
      ? [{ actions: ["lambda:InvokeFunctionUrl", "lambda:InvokeFunction"], resources: [TESSERIX_PLATFORM_API.functionArn] }]
      : [];
    // Dev admin chats with the support team too (product-chat only): its role is pinned in every stage.
    const platformInvoke = [{ actions: ["lambda:InvokeFunctionUrl", "lambda:InvokeFunction"], resources: [TESSERIX_PLATFORM_API.functionArn] }];
    const pinnedRole = (name: string) => (prod ? { role: (args: aws.iam.RoleArgs) => void (args.name = name) } : {});
    const tesserixUrl = prod ? TESSERIX_PLATFORM_API.url : "";
    // marketplace-api reads both catalogs when CONSOLE_CATALOG_URL is set; unset, prices come from
    // the compiled catalog (its supported fallback).
    // Subscribe and cancel (#1318). Production only: cancellation reaches Stripe and the period
    // dates are saved at subscribe time; off, both answer 503 billing_writes_disabled.
    // On in development too: dev bills the Stripe test account, so merchants can test
    // adding a card (keep-store) and plan changes end to end without real charges.
    const billingWritesEnv: Record<string, string> = { BILLING_WRITES_ENABLED: "true" };
    const catalogEnv: Record<string, string> = tesserixUrl
      ? {
          CONSOLE_CATALOG_URL: `${tesserixUrl}/v1/plan-catalog`,
          CONSOLE_PROMO_CATALOG_URL: `${tesserixUrl}/v1/promo-catalog`,
          CONSOLE_CATALOG_MODE: TESSERIX_PLATFORM_API.catalogMode,
        }
      : {};
    // Promo ingest runs only with RUN_WORKERS (the ECS task); the 4 KB-limited Lambda never reads it.
    const { CONSOLE_PROMO_CATALOG_URL: _workersOnly, ...lambdaCatalogEnv } = catalogEnv;
    // Maintenance mode (#1576): only the backend task polls platform-api (its role holds
    // read-maintenance) and stores the state for every other process. Unset in development: off.
    const maintenanceEnv: Record<string, string> = tesserixUrl ? { MAINTENANCE_URL: `${tesserixUrl}/v1/maintenance` } : {};

    // Opt in only after provisioning the development support webhook. Only
    // the worker needs access. A missing configured secret must fail deployment.
    const assistanceSecret = !prod && process.env.DEV_ASSISTED_NOTICES === "true"
      ? await aws.secretsmanager.getSecret({ name: "/mark8ly/development/slack/assisted-onboarding" })
      : undefined;
    const backend = new sst.aws.Service("Backend", {
      cluster,
      // The workers container runs in admin mode: domain SSL checks and the white-label cron.
      permissions: [
        ...managedShipping.permissions, ...shippitManual.readerPermissions, ...stationRead, quotaAccess, mediaObjects, ...authPermissions, ...domainPermissions, ...tesserixInvoke,
        { actions: ["sqs:ReceiveMessage", "sqs:DeleteMessage", "sqs:GetQueueAttributes"], resources: [mailEventsQueue.arn] },
        ...aiSetupSend,
      ],
      architecture: "arm64",
      cpu: "0.25 vCPU",
      memory: "0.5 GB",
      // Scheduled sweeps share this worker. HTTP traffic scales independently on Lambda.
      scaling: { min: 1, max: 1 },
      wait: true,
      // Rollout 1's tasks fail until MarketplaceMigrate runs (exact schema version); a rollback
      // would leave ECS on the old revision, which then fails too. Keep the new one.
      transform: {
        ...(prod ? {} : { image: retainRuntimeImage }),
        ...(rollout === 1 && !prod ? { service: { deploymentCircuitBreaker: { enable: true, rollback: false } } } : {}),
        ...(prod ? { taskRole: (args: aws.iam.RoleArgs) => void (args.name = TESSERIX_CALLERS.backendTask) } : {}),
      },
      // ECS SSM injection goes through the execution role; SST grants it from the ssm maps.
      containers: [
        ...(keepOpenfga
          ? [
              {
                name: "openfga",
                image: openfgaImage,
                command: ["run"],
                environment: { OPENFGA_DATASTORE_ENGINE: "postgres", OPENFGA_PLAYGROUND_ENABLED: "false", OPENFGA_LOG_FORMAT: "json", ...(prod ? {} : { DATABASE_ENDPOINT_REVISION: db.host }) },
                ssm: { OPENFGA_DATASTORE_URI: paramArn("openfga/datastore-uri") },
              },
            ]
          : []),
        {
          name: "marketplace-workers",
          image: marketplaceImage,
          environment: {
            ...marketplaceEnv,
            // The task serves the admin API too; ECS has no 4 KB limit, so this stays inline.
            WEBAUTHN_ANDROID_CERT_SHA256: androidAdminCerts.join(","),
            ...cssGrant,
            ...billingWritesEnv,
            MODE: "admin",
            RUN_WORKERS: "true",
            ASSISTED_ONBOARDING_STAGE: stage,
            // Sentry release. The Lambdas build on the deploy host and carry the git revision in
            // the binary; this image is built without .git, so it is passed here.
            MARK8LY_RELEASE_SHA: releaseRevision,
            MAIL_EVENTS_QUEUE_URL: mailEventsQueue.url,
            ...(aiSetup ? { AI_SETUP_QUEUE_URL: aiSetup.queue.url } : {}),
            // Campaign mail only (internal/campaign); the 4 KB-limited Lambdas never send campaigns.
            CAMPAIGN_EMAIL_FROM: `news@${campaignDomain}`,
            CAMPAIGN_SES_CONFIGURATION_SET: campaignMail.configSet,
            // GKE ran tracking sync (2 min), refund sweep (5 min) and stock-hold sweep (hourly)
            // as CronJobs; this one task runs them instead. Keep the task count at one.
            IN_PROCESS_SWEEPS: "true",
            HTTP_PORT: "8087",
            METRICS_PORT: "9091",
            ...fgaEnv("http://localhost:8080"),
            MARKETPLACE_PLATFORM_API_URL: "http://localhost:8087/platform",
            ...catalogEnv,
            ...maintenanceEnv,
            MARKETPLACE_API_URL: "http://localhost:8087",
            AUTH_BFF_URL: "http://localhost:8087",
          },
          ssm: asTaskSsm({
            ...marketplaceSecrets,
            ...(assistanceSecret ? { ASSISTED_ONBOARDING_SLACK_WEBHOOK_URL: assistanceSecret.arn } : {}),
          }),
        },
      ],
    }, { dependsOn: shippingConfigDependencies });
    // Service-to-service calls stay inside the VPC: the backend task serves the full admin API
    // (and /platform) too, so Lambdas call it there rather than through the public URLs.
    const internal = (port: number) => $interpolate`http://${backend.service}:${port}`;

    // The one-off tasks build this commit's image themselves (dev tags it dev-<sha>), so the
    // deploy workflow can update and run the migrations before the Backend rolls out. Reusing
    // the Backend's image made a targeted deploy read the previous image from state.
    const maintenanceImage = marketplaceImage;

    // ─── One-off tasks (run by hand: npx sst shell, or aws ecs run-task) ─
    new sst.aws.Task("MarketplaceMigrate", {
      cluster,
      architecture: "arm64",
      image: maintenanceImage,
      command: ["/usr/local/bin/migrate", "up"],
      // Production already runs 207. Fail closed before applying pending migrations.
      ...(prod ? { environment: { MIGRATION_MIN_VERSION: "207" } } : {}),
      ssm: { DATABASE_URL: migratorParam.arn },
    });
    new sst.aws.Task("PlatformMigrate", {
      cluster,
      architecture: "arm64",
      image: maintenanceImage,
      command: ["/usr/local/bin/platform-migrate", "up"],
      ssm: { DATABASE_URL: migratorParam.arn },
    });
    // Reference data (countries, currencies, timezones); idempotent. Without it onboarding's
    // country and currency pickers are empty on a fresh database.
    new sst.aws.Task("PlatformSeed", {
      cluster,
      architecture: "arm64",
      image: maintenanceImage,
      command: ["/usr/local/bin/platform-seed"],
      ssm: { DATABASE_URL: migratorParam.arn },
    });
    if (keepOpenfga) {
      new sst.aws.Task("OpenfgaMigrate", {
        cluster,
        architecture: "arm64",
        image: openfgaImage,
        command: ["migrate"],
        environment: { OPENFGA_DATASTORE_ENGINE: "postgres" },
        ssm: { OPENFGA_DATASTORE_URI: paramArn("openfga/datastore-uri") },
      });
      // Copies OpenFGA's role tuples into tenant_members/store_members, as the app role
      // (idempotent). Run once after rollout 1 and before rollout 3 removes OpenFGA.
      new sst.aws.Task("AuthzImport", {
        cluster,
        architecture: "arm64",
        image: maintenanceImage,
        command: ["/usr/local/bin/authz-import"],
        ssm: {
          OPENFGA_DATABASE_URL: paramArn("openfga/datastore-uri"),
          DATABASE_URL: paramArn(marketplaceSecrets.DATABASE_URL),
        },
      });
    }
    // Records the size of product photos uploaded before AddMedia saved it. Reports only;
    // override the command with ["/usr/local/bin/backfill-media-bytes","-apply"] to write.
    new sst.aws.Task("BackfillMediaBytes", {
      cluster,
      architecture: "arm64",
      image: maintenanceImage,
      command: ["/usr/local/bin/backfill-media-bytes"],
      // ListBucket makes a missing object a 404; without it S3 answers 403, which s3scan
      // retries for ~8s as a pending scan, and 280 missing photos outlast the 30-minute run.
      permissions: [
        { actions: ["s3:GetObject"], resources: [$interpolate`${media.arn}/*`] },
        { actions: ["s3:ListBucket"], resources: [media.arn] },
      ],
      environment: { MARKETPLACE_S3_BUCKET: media.name },
      ssm: { DATABASE_URL: paramArn(marketplaceSecrets.DATABASE_URL) },
    });
    // Gives an existing user a Cognito sign-in mapped to their old id and emails them a reset
    // code: --email <login email> --user-id <mark8ly user id> (README, "Linking existing users").
    new sst.aws.Task("LinkUser", {
      cluster,
      architecture: "arm64",
      image: maintenanceImage,
      command: ["/usr/local/bin/link-user"],
      permissions: [sellerIdentityPermissions(sellers.pool.arn), { actions: ["cognito-idp:ForgotPassword"], resources: [sellers.pool.arn] }],
      environment: { COGNITO_SELLER_POOL_ID: sellers.pool.id, COGNITO_SELLER_CLIENT_ID: sellers.client.id },
      ssm: { DATABASE_URL: paramArn(marketplaceSecrets.DATABASE_URL) },
    });

    // ─── HTTP APIs on Lambda ────────────────────────────────────────────
    // The Go server runs unchanged as the Lambda bootstrap; the Lambda Web Adapter layer turns
    // invocations into HTTP on PORT. The Parameters and Secrets extension serves SSM_ENV.
    const lwaLayer = `arn:aws:lambda:${region}:753240598075:layer:LambdaAdapterLayerArm64:30`;

    // shortcut: we build the Go binary ourselves. SST 4.17's Go runtime runs `go build <rel>`
    // without a leading ./, so any main package below the module root resolves as a stdlib
    // path and fails. Drop this for `runtime: "go"` once SST prefixes the path.
    const { execFileSync } = await import("node:child_process");
    const path = await import("node:path");
    const goBundle = (name: string, moduleDir: string, pkg: string) => {
      const out = path.join($cli.paths.root, ".sst", "artifacts", "go", name);
      execFileSync("go", ["build", "-trimpath", "-ldflags", "-s -w", "-o", path.join(out, "bootstrap"), pkg], {
        cwd: path.join($cli.paths.root, moduleDir),
        env: { ...process.env, CGO_ENABLED: "0", GOOS: "linux", GOARCH: "arm64" },
        stdio: "inherit",
      });
      return out;
    };

    const api = (
      name: string,
      bundle: string,
      port: number,
      env: Record<string, $util.Input<string>>,
      secrets: Record<string, string>,
      tesserix?: { role: string },
      extra: { permissions?: typeof aiSetupSend; args?: Partial<sst.aws.FunctionArgs> } = {},
    ) =>
      new sst.aws.Function(name, {
        runtime: "provided.al2023",
        bundle,
        handler: "bootstrap",
        architecture: "arm64",
        memory: prod ? "512 MB" : "256 MB",
        timeout: "30 seconds",
        // Dev cap: pages fan out (onboarding fetches 3 lists at once); at 2 the third call got a 429.
        // Both API functions × 10 × DB_MAX_OPEN_CONNS 2 = 40 connections, inside the shared t4g.micro's ~85.
        ...(prod ? {} : { concurrency: { reserved: 10 } }),
        vpc: { privateSubnets, securityGroups: appSecurityGroups },
        layers: [lwaLayer, ssmLayer],
        // shortcut: IAM-only URLs. On GKE, Istio fronted these services; until the CloudFront
        // and auth front door exists, nothing here is reachable without AWS credentials.
        url: { authorization: "iam", cors: false },
        environment: {
          ...env,
          RUN_WORKERS: "false",
          HTTP_PORT: String(port),
          AWS_LWA_PORT: String(port),
          // Only the in-process Web Adapter may supply forwarded client addresses.
          TRUSTED_PROXY_CIDRS: "127.0.0.1/32,::1/128",
          TRUSTED_VIEWER_IP_HEADER: "true",
          AWS_LWA_READINESS_CHECK_PATH: "/health",
          ...lambdaSsm(ssmPrefix, secrets, shippitManual.enabled || name !== "MarketplaceStorefront"),
        },
        permissions: [...managedShipping.permissions, ...shippitManual.readerPermissions, ...stationRead, ...(name === "MarketplaceAdmin" ? shippitSandbox.permissions : []), quotaAccess, ...ssmRead(secrets), mediaObjects, ...authPermissions, ...domainPermissions, ...(tesserix ? tesserixInvoke : []), ...(extra.permissions ?? [])],
        ...(tesserix ? { transform: pinnedRole(tesserix.role) } : {}),
        ...extra.args,
      }, { dependsOn: adminRuntimeDependencies });

    // Dedicated control-plane function: API/site/worker roles never receive PutParameter.
 const shippitProvisioner = shippitManual.enabled ? new sst.aws.Function("ShippitProvisioner", {
  runtime:"provided.al2023", architecture:"arm64", handler:"bootstrap",
  bundle:goBundle("shipping-provisioner","../../services/marketplace-api","./cmd/shipping-provisioner"),
  memory:"256 MB",timeout:"30 seconds",concurrency:{reserved:2},
  vpc:{privateSubnets,securityGroups:appSecurityGroups},layers:[lwaLayer],url:{authorization:"iam",cors:false},
  environment:{STAGE:stage,DATABASE_PARAMETER:`${ssmPrefix}/marketplace-api/database-url`,WRITER_ROLE:shippitManual.writerRole,FULFILMENT_ENABLED:String(shippitManual.fulfilment),AWS_LWA_PORT:"8091",AWS_LWA_READINESS_CHECK_PATH:"/health"},
  permissions:[{actions:["ssm:GetParameter"],resources:[paramArn("marketplace-api/database-url")]},
   {actions:["sts:AssumeRole"],resources:[shippitManual.writerRole]}],
 }) : undefined;
 if(shippitProvisioner){
  new aws.iam.Role("ShippitCredentialWriter",{name:`mark8ly-${stage}-shippit-writer`,assumeRolePolicy:$jsonStringify({Version:"2012-10-17",Statement:[{Effect:"Allow",Action:"sts:AssumeRole",Principal:{AWS:shippitProvisioner.nodes.role.arn}}]}),inlinePolicies:[{name:"immutable-tenant-credentials",policy:JSON.stringify(shippitManual.writerPolicy)}]});
 }

    const stationWriter = station ? new sst.aws.Function("ShipStationProvisioner", {
      runtime: "provided.al2023", architecture: "arm64", handler: "bootstrap",
      bundle: goBundle("shipstation-provisioner", "../../services/marketplace-api", "./cmd/shipping-provisioner"),
      memory: "256 MB", timeout: "30 seconds", concurrency: { reserved: 2 },
      layers: [lwaLayer], url: { authorization: "iam", cors: false },
      environment: {
        STAGE: stage, PROVIDER: "shipstation", WRITER_ROLE: station.writerRole,
        AWS_LWA_PORT: "8091", AWS_LWA_READINESS_CHECK_PATH: "/health",
      },
      permissions: [{ actions: ["sts:AssumeRole"], resources: [station.writerRole, station.easyship.writerRole, station.stripe.writerRole] }],
    }) : undefined;

    const marketplaceBin = goBundle("marketplace-api", "../../services/marketplace-api", "./cmd/marketplace-api");
    const lambdaEnv = {
      ...marketplaceEnv,
      ...fgaEnv(internal(8080)),
      MARKETPLACE_PLATFORM_API_URL: $interpolate`${internal(8087)}/platform`,
      MARKETPLACE_API_URL: internal(8087),
      // Sessions and MFA (the former auth-bff) are on the admin API, which the backend serves.
      AUTH_BFF_URL: internal(8087),
    };
    // Federation env goes on this function only (never lambdaEnv/marketplaceEnv): the Go code refuses
    // to start with the role set outside Lambda, and the ECS backend serves the same routes over HTTP.
    const federationEnv: Record<string, string> = prod ? {
      PLATFORM_FEDERATION_ROLE_ARN: TESSERIX_FEDERATION.callerRoleArn,
      PLATFORM_COGNITO_ISSUER: TESSERIX_FEDERATION.issuer,
      PLATFORM_COGNITO_CLIENT_ID: TESSERIX_FEDERATION.clientId,
    } : { DEV_ASSISTANCE: "1" };
    // Both API functions read the allowlist from SSM: inline it pushes their environments past 4 KB.
    const { EMAIL_RECIPIENT_ALLOWLIST: inlineAllowlist, ...lambdaEnvNoAllowlist } = lambdaEnv;
    const apiLambdaEnv = emailAllowlistParam ? lambdaEnvNoAllowlist : { ...lambdaEnvNoAllowlist, EMAIL_RECIPIENT_ALLOWLIST: inlineAllowlist };
    const allowlistSecret: Record<string, string> = emailAllowlistParam ? { EMAIL_RECIPIENT_ALLOWLIST: "email/recipient-allowlist" } : {};
    // Do not rename this function: a new name replaces it and its URL, which leaves the sites unbuilt
    // at `sst diff` and breaks the targeted migration deploy. Tesserix references its generated ARN.
    const marketplaceAdmin = api(
      "MarketplaceAdmin",
      marketplaceBin,
      8087,
      {
        ...apiLambdaEnv,
        ...cssGrant,
        ...lambdaCatalogEnv, ...federationEnv, ...shippitSandbox.environment, ...provisionerEnvironment(process.env.MARK8LY_DEPLOY_PASS, stationWriter, shippitProvisioner), ...billingWritesEnv, MODE: "admin",
      },
      {
        ...marketplaceSecrets,
        ...(androidCertsParam ? { WEBAUTHN_ANDROID_CERT_SHA256: "webauthn/android-certs" } : {}),
        ...allowlistSecret,
        ...(aiSetup ? { AI_SETUP_QUEUE_URL: "ai-setup/queue-url" } : {}),
      },
      { role: TESSERIX_CALLERS.marketplaceAdmin },
      { permissions: aiSetupSend },
    );
    // Runs queued AI setup stages (POST /events through the Web Adapter). No URL: only the queue invokes it.
    // The only function holding the gateway client. 2 × DB_MAX_OPEN_CONNS 2 more connections.
    if (aiSetup && aiGatewayClient) {
      const worker = api(
        "AiSetupWorker",
        marketplaceBin,
        8087,
        { ...apiLambdaEnv, MODE: "admin", AI_SETUP_WORKER: "true" },
        { ...marketplaceSecrets, ...allowlistSecret, AI_SETUP_QUEUE_URL: "ai-setup/queue-url", AGENT_GATEWAY_CLIENT: aiGatewayClient },
        undefined,
        {
          // Subscribing by ARN grants nothing; the event source mapping needs these on the role first.
          permissions: [{ actions: ["sqs:ReceiveMessage", "sqs:DeleteMessage", "sqs:GetQueueAttributes", "sqs:ChangeMessageVisibility"], resources: [aiSetup.queue.arn] }],
          args: { url: false, timeout: "15 minutes", memory: "512 MB", concurrency: { reserved: 2 } },
        },
      );
      aiSetup.queue.subscribe(worker.arn, { batch: { size: 1 } });
    }
    {
      // Resource-policy half of the cross-account call, same conditions as tesserix-home's
      // crossAccountUrlGrants: InvokeFunction only via the URL, so the role cannot hand the Invoke
      // API a made-up function-URL event.
      new aws.lambda.Permission("TesserixPlatformApiUrl", {
        function: marketplaceAdmin.name,
        action: "lambda:InvokeFunctionUrl",
        principal: TESSERIX_FEDERATION.callerRoleArn,
        functionUrlAuthType: "AWS_IAM",
      });
      new aws.lambda.Permission("TesserixPlatformApiInvoke", {
        function: marketplaceAdmin.name,
        action: "lambda:InvokeFunction",
        principal: TESSERIX_FEDERATION.callerRoleArn,
        invokedViaFunctionUrl: true,
      });
    }
    // Checkout runs here, so this function sends the server-side order_placed event.
    const marketplaceStorefront = api(
      "MarketplaceStorefront",
      marketplaceBin,
      8087,
      { ...apiLambdaEnv, ...analytics, MODE: "storefront" },
      { ...marketplaceSecrets, ...allowlistSecret },
    );

    // ─── Next.js apps ───────────────────────────────────────────────────
    // Their servers call the IAM-only API function URLs directly, signing with their own role
    // (packages/aws-runtime); /internal never sits on a public edge.
    if(shippitProvisioner){
  new aws.iam.RolePolicy("ShippitProvisionerInvoke",{role:marketplaceAdmin.nodes.role.name,policy:$jsonStringify({Version:"2012-10-17",Statement:[
   {Effect:"Allow",Action:"lambda:InvokeFunctionUrl",Resource:shippitProvisioner.arn,Condition:{StringEquals:{"lambda:FunctionUrlAuthType":"AWS_IAM"}}},
   {Effect:"Allow",Action:"lambda:InvokeFunction",Resource:shippitProvisioner.arn,Condition:{Bool:{"lambda:InvokedViaFunctionUrl":"true"}}},
  ]})});
  new aws.iam.Role("ShippitCredentialReader",{name:`mark8ly-${stage}-shippit-reader`,assumeRolePolicy:$jsonStringify({Version:"2012-10-17",Statement:[{Effect:"Allow",Action:"sts:AssumeRole",Principal:{AWS:[marketplaceAdmin.nodes.role.arn,marketplaceStorefront.nodes.role.arn,backend.nodes.taskRole.arn]}}]}),inlinePolicies:[{name:"tenant-shippit-read",policy:JSON.stringify(shippitManual.readerPolicy)}]});
 }

    if (station && stationWriter) {
      new aws.iam.RolePolicy("ShipStationWriterInvoke", {
        role: marketplaceAdmin.nodes.role.name,
        policy: $jsonStringify({ Version: "2012-10-17", Statement: [
          { Effect: "Allow", Action: "lambda:InvokeFunctionUrl", Resource: stationWriter.arn, Condition: { StringEquals: { "lambda:FunctionUrlAuthType": "AWS_IAM" } } },
          { Effect: "Allow", Action: "lambda:InvokeFunction", Resource: stationWriter.arn, Condition: { Bool: { "lambda:InvokedViaFunctionUrl": "true" } } },
        ] }),
      });
      for (const [id, name, principals, policy] of [
        ["StripeSandboxCredentialWriter", `stripe-${station.stripe.mode}-writer`, [stationWriter.nodes.role.arn], station.stripe.writer],
        ["StripeSandboxCredentialReader", `stripe-${station.stripe.mode}-reader`, [marketplaceAdmin.nodes.role.arn, marketplaceStorefront.nodes.role.arn, backend.nodes.taskRole.arn], station.stripe.reader],
        ["EasyshipCredentialWriter", "easyship-writer", [stationWriter.nodes.role.arn], station.easyship.writer],
        ["EasyshipCredentialReader", "easyship-reader", [marketplaceAdmin.nodes.role.arn, marketplaceStorefront.nodes.role.arn, backend.nodes.taskRole.arn], station.easyship.reader],
        ["ShipStationCredentialWriter", "shipstation-writer", [stationWriter.nodes.role.arn], station.writer],
        ["ShipStationCredentialReader", "shipstation-reader", [marketplaceAdmin.nodes.role.arn, marketplaceStorefront.nodes.role.arn, backend.nodes.taskRole.arn], station.reader],
      ] as const) {
        new aws.iam.Role(id, {
          name: `mark8ly-${stage}-${name}`,
          assumeRolePolicy: $jsonStringify({ Version: "2012-10-17", Statement: [
            { Effect: "Allow", Action: "sts:AssumeRole", Principal: { AWS: principals } },
          ] }),
          inlinePolicies: [{ name: name.startsWith("stripe-") ? "tenant-stripe-test" : "tenant-shipstation", policy: JSON.stringify(policy) }],
        });
      }
    }

    const fnHost = (u: $util.Output<string>) => u.apply((v) => new URL(v).hostname);
    const noSlash = (u: $util.Output<string>) => u.apply((v) => v.replace(/\/$/, ""));
    const adminUrl = noSlash(marketplaceAdmin.url);
    const storefrontUrl = noSlash(marketplaceStorefront.url);
    const apiHosts = $interpolate`${fnHost(marketplaceAdmin.url)},${fnHost(marketplaceStorefront.url)}`;
    // IAM-auth function URLs need both actions since AWS's late-2025 change; URL alone is refused.
    // InvokeFunction is limited to calls through the URL: otherwise a site role could Invoke the
    // function directly with a forged request context naming platform-api's role.
    const invokeApis = [
      { actions: ["lambda:InvokeFunctionUrl"], resources: [marketplaceAdmin.arn, marketplaceStorefront.arn] },
      {
        actions: ["lambda:InvokeFunction"],
        resources: [marketplaceAdmin.arn, marketplaceStorefront.arn],
        conditions: [{ test: "Bool", variable: "lambda:InvokedViaFunctionUrl", values: ["true"] }],
      },
    ];
    // `where` is the site's own domain, its route on a Router, or nothing (CloudFront URL only).
    type Where = { domain?: { name: string; aliases?: string[]; redirects?: string[] }; router?: { instance: sst.aws.Router; domain: string } };
    const site = (
      name: string,
      app: string,
      where: Where,
      env: Record<string, $util.Input<string>>,
      secrets: Record<string, string>,
      tesserix?: { role: string },
    ) =>
      new sst.aws.Nextjs(name, {
        path: `../../apps/${app}`,
        openNextVersion: "4.3.1", // 3.x image optimizer breaks on Next >=16.2.6 (sst#6867)
        // SST's type table has no .mp4/.vtt, so they went out as application/octet-stream (#1585).
        // Cache header repeats SST's default for unversioned files, which these entries replace.
        assets: {
          fileOptions: [
            { files: "**/*.mp4", contentType: "video/mp4" },
            { files: "**/*.vtt", contentType: "text/vtt; charset=UTF-8" },
          ].map((o) => ({ ...o, cacheControl: "public,max-age=0,s-maxage=86400,stale-while-revalidate=86400" })),
        },
        ...(where.domain ? { domain: domain(where.domain.name, where.domain.aliases, where.domain.redirects) } : where),
        // SST ignores server.install for Next.js (the bundle is prebuilt), so the storefront's
        // watermark route had no sharp. Install the linux-arm64 build into a temp dir and merge it
        // in without overwriting (rsync: BSD cp -n exits 1 on a skip): npm --prefix on the bundle itself prunes every other package.
        ...(app === "storefront"
          ? {
              buildCommand:
                "npx --yes @opennextjs/aws@4.3.1 build && T=$(mktemp -d) && " +
                "npm install --no-save --no-package-lock --prefix $T --os=linux --cpu=arm64 --libc=glibc sharp@0.35.5 && " +
                "rsync -a --ignore-existing $T/node_modules/ .open-next/server-functions/default/node_modules/ && rm -rf $T",
            }
          : {}),
        // SST 4.17.2 passes Lambda runtimes through, but its type union ends at Node 24.
        // @ts-expect-error Remove once SsrSiteArgs includes nodejs26.x.
        server: { runtime: "nodejs26.x", architecture: "arm64", layers: [ssmLayer] },
        ...("router" in where ? {} : { edge: { viewerRequest: { injection: originInjection } } }),
        environment: {
          ...env,
          ...(app === "onboarding" ? { RATE_LIMIT_TABLE: quotaTable.name, RATE_LIMIT_REQUIRE_SHARED: "true" } : {}),
          PRIVACY_LOG_EPOCH: "20261213",
          ORIGIN_GUARD_REQUIRED: String(enforceOriginGuard),
          ...analytics,
          ...sentryWebEnv,
          API_SIGV4_HOSTS: tesserix ? $interpolate`${apiHosts},${new URL(TESSERIX_PLATFORM_API.url).hostname}` : apiHosts,
          ...asLambdaSsm({ ...secrets, ORIGIN_GUARD_SECRET: "origin-guard" }),
        },
        permissions: [...ssmRead({ ORIGIN_GUARD_SECRET: "origin-guard" }), ...(app === "onboarding" ? [quotaAccess] : []), ...invokeApis, ...(tesserix ? platformInvoke : []), ...(Object.keys(secrets).length ? ssmRead(secrets) : [])],
        ...(tesserix ? { transform: { server: (args: sst.aws.FunctionArgs) => void (args.transform = { ...args.transform, role: (r: aws.iam.RoleArgs) => void (r.name = tesserix.role) }) } } : {}),
      }, { dependsOn: [originSecret] });

    // One distribution owns *.<base>: CloudFront lets only one hold a wildcard alias, and admin
    // hosts ({slug}-admin.<base>, admin.<base>) sit under it. The Router matches the host against
    // each route's pattern (* becomes .*), longest pattern first, so `*admin.<base>` beats the
    // storefront's `*.<base>`. shortcut: `*admin` also catches store slugs that end in "admin"
    // without a hyphen (e.g. sysadmin.<base>); reserve such slugs or split the hosts if one appears.
    const web = rollout >= 2 ? new sst.aws.Router("Web", { domain: domain(`*.${base}`) }) : undefined;

    const storefrontSite = site(
      "Storefront",
      "storefront",
      web ? { router: { instance: web, domain: `*.${base}` } } : {},
      {
        MARKETPLACE_API_URL: storefrontUrl,
        // The merchant app's door (app/api/v1/mobile): api.<base> rides this site, and the
        // mobile admin routes live on the admin-mode function.
        MARKETPLACE_ADMIN_API_URL: adminUrl,
        PLATFORM_API_URL: $interpolate`${storefrontUrl}/platform`,
        STOREFRONT_BASE_DOMAIN: base,
        NEXT_PUBLIC_GOOGLE_SIGNIN: googleSignin ? "true" : "false", // build time
      },
      {
        MARKETPLACE_STOREFRONT_KEY: "storefront-key",
        // Address autocomplete (api/locations/autocomplete).
        GEOAPIFY_API_KEY: "geoapify/api-key",
        MARKETPLACE_INTERNAL_AUTH_SECRET: "internal-auth-secret",
        PLATFORM_INTERNAL_AUTH_SECRET: "platform-internal-auth-secret",
        // The storefront signs shopper sessions that marketplace-api checks with this secret.
        SESSION_ENCRYPT_KEY: "marketplace-api/customer-session-secret",
      },
    );
    // ─── Merchants' own domains (CloudFront SaaS Manager) ─────────────────
    // One multi-tenant distribution serves every custom domain from the same
    // storefront origins; marketplace-api adds a distribution tenant per domain
    // (CloudFront issues and renews its certificate). Merchants CNAME to
    // edge.<base>, the connection group's routing endpoint.
    const customDomains = (() => {
      if (!web) return undefined;
      const host = (u: $util.Input<string>) => $util.output(u).apply((v) => new URL(v).hostname);
      const oac = new aws.cloudfront.OriginAccessControl("CustomDomainsAssetsOac", {
        originAccessControlOriginType: "s3",
        signingBehavior: "always",
        signingProtocol: "sigv4",
      });
      // OpenNext reads the shopper's host from x-forwarded-host (the Router does the same).
      const forwardHost = new aws.cloudfront.Function("CustomDomainsForwardHost", {
        runtime: "cloudfront-js-2.0",
        code: `function handler(event){${originInjection}event.request.headers['x-forwarded-host']=event.request.headers.host;return event.request;}`,
      });
      // AWS managed policies.
      const cachingOptimized = "658327ea-f89d-4fab-a63d-7e88639e58f6";
      const allViewerExceptHost = "b689b0a8-53d0-40ab-baf2-68738e2966ac";
      const imageCache = new aws.cloudfront.CachePolicy("CustomDomainsImageCache", {
        defaultTtl: 86400, maxTtl: 31536000, minTtl: 0,
        parametersInCacheKeyAndForwardedToOrigin: {
          cookiesConfig: { cookieBehavior: "none" },
          headersConfig: { headerBehavior: "whitelist", headers: { items: ["accept"] } },
          queryStringsConfig: { queryStringBehavior: "all" },
          enableAcceptEncodingBrotli: true, enableAcceptEncodingGzip: true,
        },
      });
      const all = ["GET", "HEAD", "OPTIONS", "PUT", "POST", "PATCH", "DELETE"];
      const get = ["GET", "HEAD", "OPTIONS"];
      const custom = [{ httpPort: 80, httpsPort: 443, originProtocolPolicy: "https-only", originSslProtocols: ["TLSv1.2"] }];
      const fa = [{ eventType: "viewer-request", functionArn: forwardHost.arn }];
      const assets = (pathPattern: string) => ({
        pathPattern, targetOriginId: "assets", viewerProtocolPolicy: "redirect-to-https", compress: true,
        cachePolicyId: cachingOptimized, allowedMethods: { items: get, cachedMethods: ["GET", "HEAD"] },
      });
      const distribution = new aws.cloudfront.MultitenantDistribution("CustomDomains", {
        comment: `${$app.stage} merchant custom domains`,
        enabled: true,
        httpVersion: "http2and3",
        tenantConfig: {},
        webAclId: wafArn("cloudfront"),
        viewerCertificate: { cloudfrontDefaultCertificate: true },
        restrictions: { geoRestriction: { restrictionType: "none" } },
        origins: [
          { id: "server", domainName: host(storefrontSite.nodes.server.url), customOriginConfigs: custom },
          // next/image through the *.<base> Router, which sends /_next/image straight to the
          // storefront's image function (it does not depend on the host). SST exposes no
          // handle on that function, and a name lookup fails on the deploy that creates it.
          { id: "image", domainName: `images-origin.${base}`, customOriginConfigs: custom },
          { id: "assets", domainName: storefrontSite.nodes.assets.nodes.bucket.bucketRegionalDomainName, originPath: "/_assets", originAccessControlId: oac.id },
        ],
        cacheBehaviors: [
          assets("/_next/static/*"),
          assets("/favicon.ico"),
          assets("/icon-*"),
          {
            pathPattern: "/_next/image*", targetOriginId: "image", viewerProtocolPolicy: "redirect-to-https", compress: true,
            cachePolicyId: imageCache.id, allowedMethods: { items: get, cachedMethods: ["GET", "HEAD"] },
          },
        ],
        defaultCacheBehavior: {
          targetOriginId: "server", viewerProtocolPolicy: "redirect-to-https", compress: true,
          cachePolicyId: cachingDisabled, originRequestPolicyId: allViewerExceptHost,
          allowedMethods: { items: all, cachedMethods: ["GET", "HEAD"] },
          functionAssociations: fa,
          lambdaFunctionAssociations: [
            { eventType: "origin-request", lambdaFunctionArn: originProof.qualifiedArn, includeBody: false },
            { eventType: "origin-response", lambdaFunctionArn: outagePage.qualifiedArn, includeBody: false },
          ],
        },
      });
      const group = new aws.cloudfront.ConnectionGroup("CustomDomainsEdge", { name: `${$app.name}-${$app.stage}-edge`, enabled: true });
      // Production: edge.<base> is pointed at group.routingEndpoint at cutover (outputs).
      if (!prod)
        new aws.route53.Record("CustomDomainsEdgeRecord", {
          zoneId: aws.route53.getZoneOutput({ name: base }).zoneId,
          name: `edge.${base}`, type: "CNAME", ttl: 300, records: [group.routingEndpoint],
        });
      new aws.ssm.Parameter("CustomDomainsParam", {
        name: `${ssmPrefix}/custom-domains`,
        type: "String",
        value: $jsonStringify({ distributionId: distribution.id, connectionGroupId: group.id }),
      });
      return { distribution, group };
    })();

    const adminSite = web
      ? site(
          "Admin",
          "admin",
          { router: { instance: web, domain: `*admin.${base}` } },
          {
            MARK8LY_RELEASE_SHA: releaseRevision,
            MARK8LY_CLI_VERSION: cliVersion,
            MARK8LY_CLI_CHANNEL: cliChannel,
            MARKETPLACE_API_URL: adminUrl,
            PLATFORM_API_URL: $interpolate`${adminUrl}/platform`,
            AUTH_BFF_URL: adminUrl,
            // NEXT_PUBLIC_* are fixed at build time.
            NEXT_PUBLIC_GOOGLE_SIGNIN: googleSignin ? "true" : "false",
            // Platform support tickets and the announcements banner, through Tesserix platform-api.
            NEXT_PUBLIC_PLATFORM_SUPPORT_ENABLED: tesserixUrl ? "true" : "false",
            ...(tesserixUrl ? { TESSERIX_PLATFORM_API_URL: tesserixUrl } : {}),
            // Live support chat with the Tesserix team (LIVE_CHAT); chats are tagged by the caller's role.
            NEXT_PUBLIC_SUPPORT_CHAT_ENABLED: LIVE_CHAT[stage] ? "true" : "false",
            ...(LIVE_CHAT[stage] ? { TESSERIX_SUPPORT_CHAT_URL: TESSERIX_PLATFORM_API.url } : {}),
            NEXT_PUBLIC_ADMIN_URL: `https://admin.${base}`,
            NEXT_PUBLIC_MARKETING_URL: `https://${base}`,
            // Shows "Connect with Stripe" in Settings → Payments (read at request time).
            ...(station ? { STRIPE_KEY_MODE: station.stripe.mode } : {}),
            STRIPE_CONNECT_ENABLED: STRIPE_CONNECT[stage] ? "true" : "false",
            SQUARE_CONNECT_ENABLED: SQUARE_CONNECT[stage] ? "true" : "false",
            // admin.<base>/.well-known/assetlinks.json: verifies the app's Android App Links.
            ANDROID_ADMIN_CERT_SHA256: androidAdminCerts.join(","),
            ...sessionCookie,
          },
          {
            MARKETPLACE_INTERNAL_AUTH_SECRET: "internal-auth-secret",
            PLATFORM_INTERNAL_AUTH_SECRET: "platform-internal-auth-secret",
            // Verifies the API's admin handoff codes.
            SESSION_ENCRYPT_KEY: "auth/session-encrypt-key",
            GEOAPIFY_API_KEY: "geoapify/api-key",
          },
          { role: `mark8ly-${stage}-admin-server` },
        )
      : undefined;
    const onboardingSite = site(
      "Onboarding",
      "onboarding",
      // No www alias or redirect here. www falls through to the `*.<base>` Web router, where the
      // storefront middleware 301s it to the apex (lib/host-policy.ts, #147), so it never serves a
      // duplicate of the marketing site. An SST `redirects` entry would build a second CloudFront
      // distribution for www, which production cannot create while Cloudflare's www record points
      // at CloudFront (409 CNAMEAlreadyExists, 2026-12-12).
      { domain: { name: base } },
      {
        MARKETPLACE_API_URL: adminUrl,
        PLATFORM_API_URL: $interpolate`${adminUrl}/platform`,
        BASE_URL: `https://${base}`,
        NEXT_PUBLIC_ADMIN_URL_TEMPLATE: `https://{slug}-admin.${base}`,
        ANDROID_ADMIN_CERT_SHA256: androidAdminCerts.join(","),
      },
      {},
    );

    const originReadyDeps: $util.Input<$util.Resource>[] = [originProof];
    if (web) originReadyDeps.push(web.nodes.cdn.nodes.distribution);
    if (onboardingSite.nodes.cdn) originReadyDeps.push(onboardingSite.nodes.cdn.nodes.distribution);
    if (customDomains) originReadyDeps.push(customDomains.distribution);
    new aws.ssm.Parameter("OriginRuntimeReady", {
      name: `${ssmPrefix}/security/origin-guard-runtime-ready`, type: "String", value: "true",
    }, { dependsOn: originReadyDeps });

    // ─── Alerts: CloudWatch alarms → SNS → Slack ────────────────────────
    // AWS Chatbot is denied by the org SCP in member accounts, so a small function posts to the
    // Slack incoming webhook kept in SSM (slack/alerts-webhook, entered by hand).
    const alerts = new sst.aws.SnsTopic("Alerts");
    const alertsToSlack = alerts.subscribe("AlertsToSlack", {
      handler: "functions/alerts-to-slack.handler",
      architecture: "arm64",
      layers: [ssmLayer],
      environment: { STAGE: stage, ...asLambdaSsm({ SLACK_WEBHOOK_URL: "slack/alerts-webhook" }) },
      permissions: [
        { actions: ["ssm:GetParameter"], resources: [paramArn("slack/alerts-webhook")] },
        {
          actions: ["kms:Decrypt"],
          resources: ["*"],
          conditions: [{ test: "StringEquals", variable: "kms:ViaService", values: [`ssm.${region}.amazonaws.com`] }],
        },
      ],
    });
    const alarm = (
      name: string,
      description: string,
      args: Omit<aws.cloudwatch.MetricAlarmArgs, "alarmActions" | "okActions" | "alarmDescription" | "name">,
    ) =>
      new aws.cloudwatch.MetricAlarm(name, {
        name: `mark8ly-${stage}-${name}`,
        alarmDescription: description,
        alarmActions: [alerts.arn],
        okActions: [alerts.arn],
        ...args,
      });
    // Count matches only. Never send the event (contains the object key) to SNS.
    const unsafeMedia = new aws.cloudwatch.EventRule("MediaScanExceptions", {
      eventPattern: $util.jsonStringify({
        source: ["aws.guardduty"], "detail-type": ["GuardDuty Malware Protection Object Scan Result"],
        detail: { s3ObjectDetails: { bucketName: [media.name, mediaPrivate.name] },
          scanResultDetails: { scanResultStatus: [{ "anything-but": "NO_THREATS_FOUND" }] } },
      }),
    });
    alarm("MediaScanExceptionsAlarm", "Media scan detected a threat or could not clear an upload", {
      namespace: "AWS/Events", metricName: "TriggeredRules", dimensions: { RuleName: unsafeMedia.name },
      statistic: "Sum", period: 300, evaluationPeriods: 1, threshold: 1,
      comparisonOperator: "GreaterThanOrEqualToThreshold", treatMissingData: "notBreaching",
    });
    const fiveMin = { period: 300, evaluationPeriods: 1 };
    if (aiSetup) {
      alarm("AiSetupDlq", "An AI setup stage crashed or timed out; the seller's run needs a person", {
        namespace: "AWS/SQS", metricName: "ApproximateNumberOfMessagesVisible",
        dimensions: { QueueName: aiSetup.dlq.nodes.queue.name }, statistic: "Maximum",
        comparisonOperator: "GreaterThanOrEqualToThreshold", threshold: 1, treatMissingData: "notBreaching", ...fiveMin,
      });
    }
    for (const [label, fn] of [
      ["Admin", marketplaceAdmin],
      ["Storefront", marketplaceStorefront],
    ] as const) {
      alarm(`Api${label}5xx`, `marketplace-api ${label.toLowerCase()} answered 5xx`, {
        namespace: "AWS/Lambda",
        metricName: "Url5xxCount",
        dimensions: { FunctionName: fn.name },
        statistic: "Sum",
        comparisonOperator: "GreaterThanOrEqualToThreshold",
        threshold: 5,
        treatMissingData: "notBreaching",
        ...fiveMin,
      });
    }
    // Errors summed over mark8ly's own functions only: the account also runs other products.
    // CloudWatch allows at most 10 metrics in one alarm.
    const senderName = (p: typeof sellers) =>
      p.pool.nodes.userPool.lambdaConfig.apply((c) => c?.customEmailSender?.lambdaArn?.split(":").pop() ?? "");
    const serverName = (s?: sst.aws.Nextjs) => (s ? $util.output(s.nodes.server).apply((f) => f?.name ?? "") : undefined);
    const watched = [
      marketplaceAdmin.name,
      marketplaceStorefront.name,
      serverName(storefrontSite),
      serverName(adminSite),
      serverName(onboardingSite),
      senderName(sellers),
      senderName(shoppers),
    ].filter((n): n is $util.Output<string> => n !== undefined);
    new aws.cloudwatch.Dashboard("Calls", {
      dashboardName: `mark8ly-${stage}-calls`,
      dashboardBody: $util.all(watched).apply(names =>
        $util.jsonStringify(callDashboard(stage, region, names, [media.name, mediaPrivate.name]))),
    });
    new aws.cloudwatch.MetricAlarm("LambdaErrors", {
      name: `mark8ly-${stage}-LambdaErrors`,
      alarmDescription: "mark8ly Lambdas failing (APIs, web servers, Cognito email senders)",
      alarmActions: [alerts.arn],
      okActions: [alerts.arn],
      comparisonOperator: "GreaterThanOrEqualToThreshold",
      threshold: 5,
      evaluationPeriods: 1,
      treatMissingData: "notBreaching",
      metricQueries: [
        ...watched.map((fn, i) => ({
          id: `f${i}`,
          returnData: false,
          metric: { namespace: "AWS/Lambda", metricName: "Errors", dimensions: { FunctionName: fn }, period: 300, stat: "Sum" },
        })),
        { id: "total", expression: "SUM(METRICS())", label: "mark8ly Lambda errors", returnData: true },
      ],
    });
    // Payment, webhook and billing failures: metric filters on the API's JSON log lines, summed
    // over both API functions and the Backend task. Messages: scripts/log-alarms.mjs. What to do
    // when one fires: docs/runbooks/alarms.md.
    const { LOG_ALARMS, filterPattern } = await import("./scripts/log-alarms.mjs");
    const apiLogGroups: Record<string, $util.Output<string>> = {
      Admin: marketplaceAdmin.nodes.logGroup.apply((g) => g!.name),
      Storefront: marketplaceStorefront.nodes.logGroup.apply((g) => g!.name),
      Backend: backend.nodes.taskDefinition.containerDefinitions.apply(
        (defs): string => JSON.parse(defs).find((c: { name: string }) => c.name === "marketplace-workers").logConfiguration.options["awslogs-group"],
      ),
    };
    const opsNamespace = `mark8ly/${stage}`;
    for (const a of LOG_ALARMS) {
      for (const [source, logGroupName] of Object.entries(apiLogGroups)) {
        new aws.cloudwatch.LogMetricFilter(`${a.metric}${source}`, {
          logGroupName,
          pattern: filterPattern(a.messages),
          metricTransformation: { name: a.metric, namespace: opsNamespace, value: "1", unit: "Count" },
        });
      }
      alarm(a.metric, a.description, {
        namespace: opsNamespace,
        metricName: a.metric,
        statistic: "Sum",
        comparisonOperator: "GreaterThanOrEqualToThreshold",
        threshold: a.threshold,
        period: a.period,
        evaluationPeriods: 1,
        treatMissingData: "notBreaching",
      });
    }
    // Production only. Development's Backend sleeps at zero tasks (dev-sleep.yml), and its
    // database is shared with other products, so its alarms belong to aws-foundation.
    if (prod) {
      // The Slack path itself. A failing forwarder drops every alert silently (it did on
      // 2026-12-09, before its webhook parameter existed), so its errors go to a separate topic
      // with an email subscription. ALERTS_FALLBACK_EMAIL empty: the alarm still records state.
      const fallback = new sst.aws.SnsTopic("AlertsFallback");
      // An email subscription, not topic.subscribe(): that takes a Lambda handler and would try
      // to build a function from the address (the failed production deploy of b5f6ffaf).
      if (ALERTS_FALLBACK_EMAIL)
        new aws.sns.TopicSubscription("AlertsFallbackEmail", {
          topic: fallback.arn,
          protocol: "email",
          endpoint: ALERTS_FALLBACK_EMAIL,
        });
      new aws.cloudwatch.MetricAlarm("AlertsForwarderFailing", {
        name: `mark8ly-${stage}-AlertsForwarderFailing`,
        alarmDescription: "The function that posts alarms to Slack is failing: alerts are not reaching Slack",
        alarmActions: [fallback.arn],
        okActions: [fallback.arn],
        namespace: "AWS/Lambda",
        metricName: "Errors",
        dimensions: { FunctionName: alertsToSlack.apply((sub) => sub.nodes.function.name) },
        statistic: "Sum",
        comparisonOperator: "GreaterThanOrEqualToThreshold",
        threshold: 1,
        treatMissingData: "notBreaching",
        ...fiveMin,
      });

      // Outside-in uptime: every 5 minutes, from this region. The shop probe renders a real
      // storefront page, so it covers the web server, the storefront API and the database.
      // Missing data counts as down, so a checker that stops running alerts too.
      const uptimeTargets: Record<string, string> = {
        Marketing: `https://${base}/`,
        Admin: `https://admin.${base}/api/health`,
        Shop: `https://the-bondi-store.${base}/`,
      };
      new sst.aws.CronV2("UptimeCheck", {
        schedule: "rate(5 minutes)",
        function: {
          handler: "functions/uptime-check.handler",
          architecture: "arm64",
          timeout: "30 seconds",
          environment: { STAGE: stage, UPTIME_TARGETS: Object.entries(uptimeTargets).map(([k, v]) => `${k}=${v}`).join(",") },
        },
      });
      for (const target of Object.keys(uptimeTargets)) {
        alarm(`Uptime${target}`, `${uptimeTargets[target]} is not answering (two failed checks in a row)`, {
          namespace: "mark8ly/Uptime",
          metricName: "Up",
          dimensions: { Stage: stage, Target: target },
          statistic: "Minimum",
          comparisonOperator: "LessThanThreshold",
          threshold: 1,
          treatMissingData: "breaching",
          period: 300,
          evaluationPeriods: 2,
        });
      }

      // No CPU datapoints means no running task: the workers and crons are down.
      alarm("BackendDown", "Backend (workers and crons) has no running task", {
        namespace: "AWS/ECS",
        metricName: "CPUUtilization",
        dimensions: { ClusterName: cluster.nodes.cluster.name, ServiceName: backend.nodes.service.name },
        statistic: "SampleCount",
        comparisonOperator: "LessThanThreshold",
        threshold: 1,
        treatMissingData: "breaching",
        period: 300,
        evaluationPeriods: 2,
      });
      // RDS metrics include every product on the shared production instance.
      const dbDims = { DBInstanceIdentifier: sharedPostgres("instance-id") };
      alarm("DbCpu", "Postgres CPU above 80% for 15 minutes", {
        namespace: "AWS/RDS",
        metricName: "CPUUtilization",
        dimensions: dbDims,
        statistic: "Average",
        comparisonOperator: "GreaterThanThreshold",
        threshold: 80,
        period: 300,
        evaluationPeriods: 3,
      });
      alarm("DbStorage", "Postgres free storage below 2 GB", {
        namespace: "AWS/RDS",
        metricName: "FreeStorageSpace",
        dimensions: dbDims,
        statistic: "Minimum",
        comparisonOperator: "LessThanThreshold",
        threshold: 2 * 1024 ** 3,
        ...fiveMin,
      });
      // db.t4g.small allows about 225 connections (2 GiB / 9.5 MB); daily peaks are 21-25.
      alarm("DbConnections", "Postgres above 150 connections for 15 minutes (limit about 225)", {
        namespace: "AWS/RDS",
        metricName: "DatabaseConnections",
        dimensions: dbDims,
        statistic: "Maximum",
        comparisonOperator: "GreaterThanThreshold",
        threshold: 150,
        period: 300,
        evaluationPeriods: 3,
      });
      alarm("DbMemory", "Postgres freeable memory below 100 MB", {
        namespace: "AWS/RDS",
        metricName: "FreeableMemory",
        dimensions: dbDims,
        statistic: "Minimum",
        comparisonOperator: "LessThanThreshold",
        threshold: 100 * 1024 ** 2,
        period: 300,
        evaluationPeriods: 2,
      });
    }

    return {
      onboarding: onboardingSite.url,
      storefront: storefrontSite.url,
      admin: adminSite?.url,
      cdn: cdn.url,
      dbHost: db.host,
      marketplaceAdmin: marketplaceAdmin.url,
      marketplaceAdminUrl: marketplaceAdmin.url,
      marketplaceStorefront: marketplaceStorefront.url,
      sellersPool: sellers.pool.id,
      shoppersPool: shoppers.pool.id,
      // Cutover targets (production DNS is pointed at these by hand in Cloudflare).
      webDistribution: web?.nodes.cdn.nodes.distribution.domainName,
      cdnDistribution: cdn.nodes.cdn.nodes.distribution.domainName,
      onboardingDistribution: onboardingSite.nodes.cdn?.nodes.distribution.domainName,
      customDomainsEdge: customDomains.group.routingEndpoint,
    };
  },
});
