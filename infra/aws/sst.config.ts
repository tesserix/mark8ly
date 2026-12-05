/// <reference path="./.sst/platform/config.d.ts" />

// mark8ly on AWS (ap-south-1). The VPC comes from aws-foundation (SSM /platform/network/*);
// everything mark8ly-specific is here. One stage per account:
//   npx sst deploy --stage development   (tesserix-development)
//   npx sst deploy --stage production    (tesserix-prod)
//
// Shape (design A, see AGENTS.md): the HTTP APIs run on Lambda with RUN_WORKERS=false behind
// the Lambda Web Adapter; one always-on Fargate task runs the same binaries with their
// background loops and crons, next to OpenFGA. Migrations are one-off Fargate tasks.

const ACCOUNTS: Record<string, string> = {
  development: "737498657979",
  production: "838547582458",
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
        aws: {
          region: "ap-south-1",
          // Refuses to run against the wrong account, whatever credentials are loaded.
          allowedAccountIds: [ACCOUNTS[stage]],
          // CI (OIDC) and `eval "$(aws configure export-credentials --profile ... --format env)"`
          // put credentials in the environment; otherwise use the CLI profile. SST cannot follow
          // the `aws login` source_profile chain itself.
          ...(process.env.AWS_ACCESS_KEY_ID ? {} : { profile: prod ? "tesserix-prod" : "tesserix-development" }),
        },
      },
    };
  },

  async run() {
    const stage = $app.stage;
    const prod = stage === "production";
    const region = "ap-south-1";
    const account = ACCOUNTS[stage];
    const ssmPrefix = `/mark8ly/${stage}`;
    const paramArn = (name: string) => `arn:aws:ssm:${region}:${account}:parameter${ssmPrefix}/${name}`;

    // ─── Network (owned by aws-foundation) ──────────────────────────────
    const net = (n: string) => aws.ssm.getParameterOutput({ name: `/platform/network/${n}` }).value;
    const vpcId = net("vpc-id");
    const privateSubnets = net("private-subnet-ids").apply((v) => v.split(","));
    const vpcCidr = aws.ec2.getVpcOutput({ id: vpcId }).cidrBlock;

    const appSg = new aws.ec2.SecurityGroup("App", {
      vpcId,
      description: "mark8ly Lambdas and Fargate tasks",
      // The backend task's OpenFGA (8080) and internal API (8087), reached by the Lambdas.
      ingress: [8080, 8087].map((port) => ({ protocol: "tcp", fromPort: port, toPort: port, self: true })),
      egress: [{ protocol: "-1", fromPort: 0, toPort: 0, cidrBlocks: ["0.0.0.0/0"] }],
    });
    // shortcut: whole-VPC ingress so the NAT instance can double as the SSM port-forward
    // bastion for data loads; switch to SG-to-SG once loads run from a task instead.
    const dbSg = new aws.ec2.SecurityGroup("Db", {
      vpcId,
      description: "mark8ly Postgres",
      ingress: [{ protocol: "tcp", fromPort: 5432, toPort: 5432, cidrBlocks: [vpcCidr] }],
    });

    const namespace = new aws.servicediscovery.PrivateDnsNamespace("Internal", {
      name: `mark8ly.internal`,
      vpc: vpcId,
    });

    // ─── Database ───────────────────────────────────────────────────────
    // One instance, two databases: mark8ly_marketplace_api (created here; the former platform-api
    // tables live in its "platform" schema) and openfga (created during the data load, see README). The master user is the migration
    // user; apps and OpenFGA use their own roles, whose URLs are set by hand in SSM.
    const db = new sst.aws.Postgres("Db", {
      vpc: { subnets: privateSubnets },
      version: "17",
      instance: "t4g.micro",
      database: "mark8ly_marketplace_api",
      transform: {
        instance: (args) => {
          args.vpcSecurityGroupIds = [dbSg.id];
          args.storageEncrypted = true;
          args.backupRetentionPeriod = prod ? 14 : 1;
          args.deletionProtection = prod;
        },
      },
    });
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
    const marketplaceSecrets: Record<string, string> = {
      DATABASE_URL: "marketplace-api/database-url",
      MARKETPLACE_INTERNAL_AUTH_SECRET: "internal-auth-secret",
      MARKETPLACE_PLATFORM_API_SECRET: "platform-internal-auth-secret",
      INTERNAL_AUTH_SECRET: "platform-internal-auth-secret",
      AUDIT_INGEST_SECRET: "audit-ingest-secret",
      MARKETPLACE_STOREFRONT_KEY: "storefront-key",
      CUSTOMER_SESSION_SECRET: "marketplace-api/customer-session-secret",
      ENCRYPTION_KEY: "marketplace-api/encryption-key",
    };
    const asLambdaSsm = (s: Record<string, string>) => ({
      SSM_ENV: Object.entries(s).map(([k, v]) => `${k}=${ssmPrefix}/${v}`).join(","),
    });
    const asTaskSsm = (s: Record<string, string>) =>
      Object.fromEntries(Object.entries(s).map(([k, v]) => [k, paramArn(v)]));
    const ssmRead = (s: Record<string, string>) => [
      { actions: ["ssm:GetParameter"], resources: [...new Set(Object.values(s))].map(paramArn) },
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
    const dns = sst.aws.dns({ zone: aws.route53.getZoneOutput({ name: base }).zoneId, override: true });

    // ─── Media: S3 behind cdn.<base> ────────────────────────────────────
    // Public product media is read through CloudFront only; buyer artwork (private) is only
    // ever reached through presigned URLs. Browsers upload straight to S3 with presigned PUTs.
    const uploadCors = {
      allowOrigins: [`https://${base}`, `https://*.${base}`],
      allowMethods: ["PUT", "GET"] as ("PUT" | "GET")[],
      allowHeaders: ["*"],
    };
    const media = new sst.aws.Bucket("Media", { access: "cloudfront", cors: uploadCors });
    const mediaPrivate = new sst.aws.Bucket("MediaPrivate", { cors: uploadCors });
    const cdn = new sst.aws.Router("Cdn", { domain: { name: `cdn.${base}`, dns } });
    cdn.routeBucket("/", media);
    // Object access only: what the S3 media store calls (head/get/put/copy/delete). SST's
    // bucket link would grant s3:* including bucket policy and deletion.
    const mediaObjects = {
      actions: ["s3:GetObject", "s3:PutObject", "s3:DeleteObject"],
      resources: [$interpolate`${media.arn}/*`, $interpolate`${mediaPrivate.arn}/*`],
    };
    const mediaEnv = {
      MARKETPLACE_MEDIA_STORE: "s3",
      MARKETPLACE_S3_BUCKET: media.name,
      MARKETPLACE_PRIVATE_S3_BUCKET: mediaPrivate.name,
      MARKETPLACE_MEDIA_PUBLIC_BASE_URL: `https://cdn.${base}`,
    };

    const marketplaceEnv = {
      ENV: "prod",
      ENCRYPTION_MODE: "aes",
      SHIPPING_SECRET_STORE: "inline", // tenant carrier secrets move to SSM in a later step
      // The former platform-api, served under /platform. Development has no email provider keys,
      // so nothing it builds a link for is ever sent.
      PLATFORM_ENABLED: "true",
      EMAIL_FROM: "noreply@mark8ly.com",
      ADMIN_BASE_URL_TEMPLATE: `https://{slug}-admin.${base}`,
      STOREFRONT_BASE_URL_TEMPLATE: `https://{slug}.${base}`,
      ONBOARDING_BASE_URL: `https://${base}`,
      ADMIN_RESET_BASE_URL: `https://admin.${base}`,
      ...mediaEnv,
    };

    // ─── Backend task: OpenFGA + the background workers ─────────────────
    const cluster = new sst.aws.Cluster("Cluster", {
      vpc: {
        id: vpcId,
        securityGroups: [appSg.id],
        containerSubnets: privateSubnets,
        loadBalancerSubnets: privateSubnets,
        cloudmapNamespaceId: namespace.id,
        cloudmapNamespaceName: namespace.name,
      },
    });

    const marketplaceImage = { context: "../..", dockerfile: "services/marketplace-api/Dockerfile", target: "runtime" };
    const openfgaImage = "openfga/openfga:v1.8.2"; // same version as GKE, so a data copy needs no migration

    const backend = new sst.aws.Service("Backend", {
      cluster,
      permissions: [mediaObjects],
      architecture: "arm64",
      cpu: "0.5 vCPU",
      memory: "1 GB",
      // ECS SSM injection goes through the execution role; SST grants it from the ssm maps.
      containers: [
        {
          name: "openfga",
          image: openfgaImage,
          command: ["run"],
          environment: { OPENFGA_DATASTORE_ENGINE: "postgres", OPENFGA_PLAYGROUND_ENABLED: "false", OPENFGA_LOG_FORMAT: "json" },
          ssm: { OPENFGA_DATASTORE_URI: paramArn("openfga/datastore-uri") },
        },
        {
          name: "marketplace-workers",
          image: marketplaceImage,
          environment: {
            ...marketplaceEnv,
            MODE: "admin",
            RUN_WORKERS: "true",
            HTTP_PORT: "8087",
            METRICS_PORT: "9091",
            MARKETPLACE_FGA_API_URL: "http://localhost:8080",
            FGA_API_URL: "http://localhost:8080",
            MARKETPLACE_PLATFORM_API_URL: "http://localhost:8087/platform",
            MARKETPLACE_API_URL: "http://localhost:8087",
          },
          ssm: asTaskSsm(marketplaceSecrets),
        },
      ],
    });
    // Service-to-service calls stay inside the VPC: the backend task serves the full admin API
    // (and /platform) too, so Lambdas call it there rather than through the public URLs.
    const internal = (port: number) => $interpolate`http://${backend.service}:${port}`;
    const fgaUrl = internal(8080);

    // ─── One-off tasks (run by hand: npx sst shell, or aws ecs run-task) ─
    new sst.aws.Task("MarketplaceMigrate", {
      cluster,
      architecture: "arm64",
      image: marketplaceImage,
      command: ["/usr/local/bin/migrate", "up"],
      ssm: { DATABASE_URL: migratorParam.arn },
    });
    new sst.aws.Task("PlatformMigrate", {
      cluster,
      architecture: "arm64",
      image: marketplaceImage,
      command: ["/usr/local/bin/platform-migrate", "up"],
      ssm: { DATABASE_URL: migratorParam.arn },
    });
    new sst.aws.Task("OpenfgaMigrate", {
      cluster,
      architecture: "arm64",
      image: openfgaImage,
      command: ["migrate"],
      environment: { OPENFGA_DATASTORE_ENGINE: "postgres" },
      ssm: { OPENFGA_DATASTORE_URI: paramArn("openfga/datastore-uri") },
    });

    // ─── HTTP APIs on Lambda ────────────────────────────────────────────
    // The Go server runs unchanged as the Lambda bootstrap; the Lambda Web Adapter layer turns
    // invocations into HTTP on PORT. The Parameters and Secrets extension serves SSM_ENV.
    const lwaLayer = `arn:aws:lambda:${region}:753240598075:layer:LambdaAdapterLayerArm64:30`;
    const ssmLayer = aws.ssm.getParameterOutput({
      name: "/aws/service/aws-parameters-and-secrets-lambda-extension/arm64/latest",
    }).value;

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

    const api = (name: string, bundle: string, port: number, env: Record<string, $util.Input<string>>, secrets: Record<string, string>) =>
      new sst.aws.Function(name, {
        runtime: "provided.al2023",
        bundle,
        handler: "bootstrap",
        architecture: "arm64",
        memory: "512 MB",
        timeout: "30 seconds",
        vpc: { privateSubnets, securityGroups: [appSg.id] },
        layers: [lwaLayer, ssmLayer],
        // shortcut: IAM-only URLs. On GKE, Istio fronted these services; until the CloudFront
        // and auth front door exists, nothing here is reachable without AWS credentials.
        url: { authorization: "iam", cors: false },
        environment: {
          ...env,
          RUN_WORKERS: "false",
          HTTP_PORT: String(port),
          AWS_LWA_PORT: String(port),
          AWS_LWA_READINESS_CHECK_PATH: "/health",
          ...asLambdaSsm(secrets),
        },
        permissions: [...ssmRead(secrets), mediaObjects],
      });

    const marketplaceBin = goBundle("marketplace-api", "../../services/marketplace-api", "./cmd/marketplace-api");
    const lambdaEnv = {
      ...marketplaceEnv,
      MARKETPLACE_FGA_API_URL: fgaUrl,
      FGA_API_URL: fgaUrl,
      MARKETPLACE_PLATFORM_API_URL: $interpolate`${internal(8087)}/platform`,
      MARKETPLACE_API_URL: internal(8087),
    };
    const marketplaceAdmin = api("MarketplaceAdmin", marketplaceBin, 8087, { ...lambdaEnv, MODE: "admin" }, marketplaceSecrets);
    const marketplaceStorefront = api("MarketplaceStorefront", marketplaceBin, 8087, { ...lambdaEnv, MODE: "storefront" }, marketplaceSecrets);

    // ─── Next.js apps ───────────────────────────────────────────────────
    // Their servers call the IAM-only API function URLs directly, signing with their own role
    // (packages/aws-runtime); /internal never sits on a public edge.
    const fnHost = (u: $util.Output<string>) => u.apply((v) => new URL(v).hostname);
    const noSlash = (u: $util.Output<string>) => u.apply((v) => v.replace(/\/$/, ""));
    const adminUrl = noSlash(marketplaceAdmin.url);
    const storefrontUrl = noSlash(marketplaceStorefront.url);
    const apiHosts = $interpolate`${fnHost(marketplaceAdmin.url)},${fnHost(marketplaceStorefront.url)}`;
    // IAM-auth function URLs need both actions since AWS's late-2025 change; URL alone is refused.
    const invokeApis = {
      actions: ["lambda:InvokeFunctionUrl", "lambda:InvokeFunction"],
      resources: [marketplaceAdmin.arn, marketplaceStorefront.arn],
    };
    const site = (name: string, app: string, domain: { name: string; aliases?: string[] }, env: Record<string, $util.Input<string>>, secrets: Record<string, string>) =>
      new sst.aws.Nextjs(name, {
        path: `../../apps/${app}`,
        openNextVersion: "4.2.2", // 3.x image optimizer breaks on Next >=16.2.6 (sst#6867)
        domain: { ...domain, dns },
        server: { architecture: "arm64", layers: [ssmLayer], install: app === "storefront" ? ["sharp"] : undefined },
        environment: { ...env, API_SIGV4_HOSTS: apiHosts, ...(Object.keys(secrets).length ? asLambdaSsm(secrets) : {}) },
        permissions: [invokeApis, ...(Object.keys(secrets).length ? ssmRead(secrets) : [])],
      });

    const storefrontSite = site(
      "Storefront",
      "storefront",
      { name: `*.${base}` },
      {
        MARKETPLACE_API_URL: storefrontUrl,
        PLATFORM_API_URL: $interpolate`${storefrontUrl}/platform`,
        STOREFRONT_BASE_DOMAIN: base,
      },
      {
        MARKETPLACE_STOREFRONT_KEY: "storefront-key",
        MARKETPLACE_INTERNAL_AUTH_SECRET: "internal-auth-secret",
        PLATFORM_INTERNAL_AUTH_SECRET: "platform-internal-auth-secret",
        // The storefront signs shopper sessions that marketplace-api checks with this secret.
        SESSION_ENCRYPT_KEY: "marketplace-api/customer-session-secret",
      },
    );
    const onboardingSite = site(
      "Onboarding",
      "onboarding",
      { name: base, aliases: [`www.${base}`] },
      {
        MARKETPLACE_API_URL: adminUrl,
        PLATFORM_API_URL: $interpolate`${adminUrl}/platform`,
        BASE_URL: `https://${base}`,
        NEXT_PUBLIC_ADMIN_URL_TEMPLATE: `https://{slug}-admin.${base}`,
      },
      {},
    );

    return {
      onboarding: onboardingSite.url,
      storefront: storefrontSite.url,
      cdn: cdn.url,
      dbHost: db.host,
      marketplaceAdmin: marketplaceAdmin.url,
      marketplaceStorefront: marketplaceStorefront.url,
      openfga: fgaUrl,
    };
  },
});
