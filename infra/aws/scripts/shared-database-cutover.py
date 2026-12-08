import json
import subprocess
import os
import pathlib
import sys
import datetime
from urllib.parse import urlsplit

if not __debug__:
    raise RuntimeError("Safety checks require Python without optimization")
root = pathlib.Path(os.environ["CUTOVER_EVIDENCE_DIR"])
pg = (
    os.environ.get("POSTGRES_BIN", "/opt/homebrew/opt/postgresql@17/bin").rstrip("/")
    + "/"
)


def aws(*a):
    output = subprocess.check_output(
        [
            "aws",
            *a,
            "--profile",
            "tesserix-development",
            "--region",
            "ap-south-1",
            "--output",
            "json",
        ]
    )
    return json.loads(output) if output.strip() else {}


def connection(ident, port):
    d = aws("rds", "describe-db-instances", "--db-instance-identifier", ident)[
        "DBInstances"
    ][0]
    arn = (
        d.get("MasterUserSecret", {}).get("SecretArn")
        or "mark8ly-development-DbProxySecret-btrtwbxf"
    )
    c = json.loads(
        aws("secretsmanager", "get-secret-value", "--secret-id", arn)["SecretString"]
    )
    return dict(
        os.environ,
        PGUSER=c["username"],
        PGPASSWORD=c["password"],
        PGHOST="127.0.0.1",
        PGPORT=str(port),
        PGSSLMODE="require",
        PGCONNECT_TIMEOUT="10",
        PGOPTIONS="-c statement_timeout=60000",
    )


def sql(env, query, db="mark8ly_marketplace_api"):
    p = subprocess.run(
        [pg + "psql", "-X", "-qAt", "-v", "ON_ERROR_STOP=1", "-d", db],
        input=query,
        env=env,
        capture_output=True,
        text=True,
    )
    if p.returncode:
        raise RuntimeError("Database query failed; SQL output suppressed")
    return p.stdout.strip()


def inventory(env):
    query = r"""BEGIN TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY;
 SELECT format($q$SELECT json_build_object('schema',%L,'table',%L,'count',count(*),'digest',md5(coalesce(string_agg(h,'' ORDER BY h),''))) FROM (SELECT md5(row_to_json(t)::text) h FROM %I.%I t) hashes;$q$,schemaname,tablename,schemaname,tablename)
 FROM pg_tables WHERE schemaname NOT IN ('pg_catalog','information_schema') ORDER BY schemaname,tablename
 \gexec
 COMMIT;
 """
    return [json.loads(line) for line in sql(env, query).splitlines()]


account = "737498657979"
source_id = "development-dbinstance"
target_id = "development-shared-postgres"
cluster = "arn:aws:ecs:ap-south-1:737498657979:cluster/mark8ly-development-ClusterCluster-hetksbrd"
functions = [
    "mark8ly-development-MarketplaceAdminFunction-erxrznhf",
    "mark8ly-development-MarketplaceStorefrontFunction-bbcakrzm",
]
runtime_parameter = "/mark8ly/development/marketplace-api/database-url"


def save(name, value):
    (root / name).write_text(json.dumps(value, indent=2))
    (root / name).chmod(0o600)


def validate():
    assert aws("sts", "get-caller-identity")["Account"] == account
    result = []
    for name, resource, vpc in [
        (source_id, "db-INTIDZYQMZQ65HSYHGPVRMOYII", "vpc-00fc458c02b82ce74"),
        (target_id, "db-3JVMXNZ43HN2PRVLUOVJWQSAQU", "vpc-0bdd0f13b1cb22fdd"),
    ]:
        db = aws("rds", "describe-db-instances", "--db-instance-identifier", name)[
            "DBInstances"
        ][0]
        assert db["DbiResourceId"] == resource and db["DBSubnetGroup"]["VpcId"] == vpc
        assert (
            db["StorageEncrypted"]
            and not db["PubliclyAccessible"]
            and db["DBInstanceStatus"] == "available"
        )
        result.append(db)
    return result


def sequences(env):
    return json.loads(
        sql(
            env,
            "SELECT coalesce(json_agg(to_jsonb(s) ORDER BY schemaname,sequencename),'[]') FROM pg_sequences s WHERE schemaname NOT IN ('pg_catalog','information_schema');",
        )
    )


def dump(env, name):
    with open(root / name, "wb") as out, open(root / (name + ".log"), "w") as err:
        p = subprocess.run(
            [
                pg + "pg_dump",
                "--format=custom",
                "--create",
                "--dbname=mark8ly_marketplace_api",
            ],
            env=env,
            stdout=out,
            stderr=err,
        )
    assert p.returncode == 0, "Dump failed; inspect protected diagnostics"
    print("Captured protected logical backup:", name, flush=True)


def isolate_target(env):
    sql(
        env,
        "REVOKE ALL ON DATABASE mark8ly_marketplace_api FROM PUBLIC; GRANT CONNECT,TEMPORARY ON DATABASE mark8ly_marketplace_api TO marketplace_app; REVOKE CONNECT,TEMPORARY ON DATABASE mark8ly_marketplace_api FROM openfga;",
        db="postgres",
    )


def restore(env):
    with open(root / "restore.log", "w") as err:
        p = subprocess.run(
            [
                pg + "pg_restore",
                "--exit-on-error",
                "--clean",
                "--if-exists",
                "--create",
                "--dbname=postgres",
                str(root / "mark8ly-final.dump"),
            ],
            env=env,
            stdout=err,
            stderr=err,
        )
    assert p.returncode == 0, (
        "Restore failed; leave old writers fenced and inspect protected restore.log"
    )
    isolate_target(env)


def verify_copy(source, target):
    assert (root / "freeze-started.json").exists()
    assert (root / "mark8ly-final.dump").exists()
    old = connection(source_id, 55441)
    new = connection(target_id, 55442)
    assert (
        sql(old, "SELECT rolcanlogin FROM pg_roles WHERE rolname='marketplace_app';")
        == "f"
    )
    isolate_target(new)
    before = json.loads((root / "final-source-tables.json").read_text())
    seq = json.loads((root / "final-source-sequences.json").read_text())
    after = inventory(new)
    assert before == after, "Restored table counts or digests differ"
    assert seq == sequences(new), "Restored sequence state differs"
    assert (
        sql(
            new,
            "SELECT has_database_privilege('roamie_app','mark8ly_marketplace_api','CONNECT');",
        )
        == "f"
    )
    assert (
        sql(
            new,
            "SELECT has_database_privilege('marketplace_app','roamie_development','CONNECT');",
        )
        == "f"
    )
    assert (
        sql(new, "SELECT rolcanlogin FROM pg_roles WHERE rolname='marketplace_app';")
        == "t"
    )
    snapshot = json.loads((root / "final-snapshot.json").read_text())["DBSnapshot"][
        "DBSnapshotIdentifier"
    ]
    save("restored-target-tables.json", after)
    save(
        "copy-complete.json",
        {
            "time": datetime.datetime.now(datetime.timezone.utc).isoformat(),
            "tables": len(before),
            "rows": sum(t["count"] for t in before),
            "snapshot": snapshot,
            "source": source["DbiResourceId"],
            "target": target["DbiResourceId"],
        },
    )
    print("Latest Mark8ly data and product isolation reconciled", flush=True)


def freeze_copy(source, target):
    assert not (root / "copy-complete.json").exists(), (
        "Already copied: never overwrite the active target on a retry"
    )
    assert not (root / "freeze-started.json").exists(), (
        "Freeze already started: inspect checkpoints before resuming"
    )
    canary = json.loads((root / "canary-proof.json").read_text())
    assert canary["success"] and canary["targetResource"] == target["DbiResourceId"]
    old = connection(source_id, 55441)
    new = connection(target_id, 55442)
    assert (
        sql(
            new,
            "SELECT count(*) FROM pg_stat_activity WHERE datname='mark8ly_marketplace_api' AND pid<>pg_backend_pid();",
        )
        == "0"
    )
    service = aws(
        "ecs", "describe-services", "--cluster", cluster, "--services", "Backend"
    )["services"][0]
    definition = aws(
        "ecs",
        "describe-task-definition",
        "--task-definition",
        service["taskDefinition"],
    )["taskDefinition"]
    save("source-service.json", service)
    save("source-task-definition.json", definition)
    save("source-rds.json", source)
    save("target-rds.json", target)
    for fn in functions:
        config = aws("lambda", "get-function-configuration", "--function-name", fn)
        assert config["VpcConfig"]["VpcId"] == source["DBSubnetGroup"]["VpcId"]
        save(fn + ".json", config)
    save(
        "source-role.json",
        json.loads(
            sql(
                old,
                "SELECT row_to_json(r) FROM (SELECT rolname,rolcanlogin,rolconnlimit FROM pg_roles WHERE rolname='marketplace_app') r;",
            )
        ),
    )
    save(
        "freeze-started.json",
        {
            "time": datetime.datetime.now(datetime.timezone.utc).isoformat(),
            "source": source["DbiResourceId"],
            "target": target["DbiResourceId"],
        },
    )
    for fn in functions:
        aws(
            "lambda",
            "put-function-concurrency",
            "--function-name",
            fn,
            "--reserved-concurrent-executions",
            "0",
        )
    aws(
        "ecs",
        "update-service",
        "--cluster",
        cluster,
        "--service",
        "Backend",
        "--desired-count",
        "0",
    )
    aws("ecs", "wait", "services-stable", "--cluster", cluster, "--services", "Backend")
    assert not aws(
        "ecs", "list-tasks", "--cluster", cluster, "--service-name", "Backend"
    )["taskArns"]
    sql(
        old,
        "ALTER ROLE marketplace_app NOLOGIN; SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE usename='marketplace_app' AND datname='mark8ly_marketplace_api' AND pid<>pg_backend_pid();",
    )
    print(
        "Old dev API admission and worker stopped; old application login fenced",
        flush=True,
    )
    snapshot = "development-mark8ly-final-" + datetime.datetime.now(
        datetime.timezone.utc
    ).strftime("%Y%m%d-%H%M%S")
    save(
        "final-snapshot.json",
        aws(
            "rds",
            "create-db-snapshot",
            "--db-instance-identifier",
            source_id,
            "--db-snapshot-identifier",
            snapshot,
        ),
    )
    before = inventory(old)
    seq = sequences(old)
    save("final-source-tables.json", before)
    save("final-source-sequences.json", seq)
    dump(old, "mark8ly-final.dump")
    dump(new, "mark8ly-target-before-copy.dump")
    restore(new)
    after = inventory(new)
    save("restored-target-tables.json", after)
    assert before == after, "Restored table counts or digests differ"
    assert seq == sequences(new), "Restored sequence state differs"
    assert (
        sql(new, "SELECT rolcanlogin FROM pg_roles WHERE rolname='marketplace_app';")
        == "t"
    )
    assert (
        sql(
            new,
            "SELECT has_database_privilege('roamie_app','mark8ly_marketplace_api','CONNECT');",
        )
        == "f"
    )
    assert (
        sql(
            new,
            "SELECT has_database_privilege('marketplace_app','roamie_development','CONNECT');",
        )
        == "f"
    )
    save(
        "copy-complete.json",
        {
            "time": datetime.datetime.now(datetime.timezone.utc).isoformat(),
            "tables": len(before),
            "rows": sum(t["count"] for t in before),
            "snapshot": snapshot,
            "source": source["DbiResourceId"],
            "target": target["DbiResourceId"],
        },
    )
    print(
        "Latest Mark8ly data restored: all table digests, sequences and product isolation verified",
        flush=True,
    )


def switch(source, target):
    proof = json.loads((root / "copy-complete.json").read_text())
    assert proof["target"] == target["DbiResourceId"]
    original = aws(
        "ssm", "get-parameter", "--name", runtime_parameter, "--with-decryption"
    )["Parameter"]["Value"]
    u = urlsplit(original)
    if u.hostname == target["Endpoint"]["Address"]:
        print("Runtime parameter already points to the shared target")
        return
    assert (
        u.hostname == source["Endpoint"]["Address"]
        and u.path == "/mark8ly_marketplace_api"
        and u.username == "marketplace_app"
    )
    # Preserve the exact user, password, database and TLS options; change only the host.
    replacement = original.replace(
        "@" + source["Endpoint"]["Address"], "@" + target["Endpoint"]["Address"], 1
    )
    assert replacement != original
    p = subprocess.run(
        [
            "aws",
            "ssm",
            "put-parameter",
            "--name",
            runtime_parameter,
            "--type",
            "SecureString",
            "--overwrite",
            "--value",
            "file:///dev/stdin",
            "--profile",
            "tesserix-development",
            "--region",
            "ap-south-1",
        ],
        input=replacement,
        text=True,
        capture_output=True,
    )
    assert p.returncode == 0, "Runtime parameter update failed; diagnostics suppressed"
    save(
        "runtime-switched.json",
        {
            "time": datetime.datetime.now(datetime.timezone.utc).isoformat(),
            "target": target["DbiResourceId"],
            "parameter": runtime_parameter,
        },
    )
    print(
        "Runtime SecureString moved by hostname only; no credential rotation",
        flush=True,
    )


if __name__ == "__main__":
    os.umask(0o077)
    assert root.is_dir() and not root.is_symlink()
    assert len(sys.argv) == 2 and sys.argv[1] in [
        "freeze-copy",
        "verify-copy",
        "switch",
    ]
    source, target = validate()
    if sys.argv[1] == "freeze-copy":
        freeze_copy(source, target)
    elif sys.argv[1] == "verify-copy":
        verify_copy(source, target)
    else:
        switch(source, target)
