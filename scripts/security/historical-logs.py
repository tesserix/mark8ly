#!/usr/bin/env python3
"""Plan a metadata-only Mark8ly CloudWatch stream purge; deletion requires a pinned plan."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import datetime
import hashlib
import json
import pathlib
import subprocess

ACCOUNTS = {"development": "737498657979", "production": "838547582458"}
REGION = "ap-south-1"


def in_scope(name, stage):
    return name.startswith(f"/aws/lambda/mark8ly-{stage}-") or name.startswith(f"/sst/cluster/mark8ly-{stage}-")


def validate(plan, account):
    if plan.get("account") != account or ACCOUNTS.get(plan.get("stage")) != account or plan.get("region") != REGION:
        raise ValueError("plan account/stage/region mismatch")
    cutoff = plan["cutoffMs"]
    if not isinstance(cutoff, int) or cutoff <= 0:
        raise ValueError("invalid cutoff")
    seen = set()
    for group in plan["groups"]:
        if not in_scope(group["name"], plan["stage"]):
            raise ValueError("foreign log group")
        for stream in group["streams"]:
            pair = (group["name"], stream["name"])
            if pair in seen or stream["created"] >= cutoff or stream["lastIngestion"] >= cutoff:
                raise ValueError("duplicate or active/new stream")
            seen.add(pair)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--stage", choices=ACCOUNTS, required=True)
    parser.add_argument("--profile")
    parser.add_argument("--cutoff", help="UTC ISO time; only streams created and last ingested before it")
    parser.add_argument("--plan", type=pathlib.Path, required=True)
    parser.add_argument("--apply-sha256", help="Explicit authorization pins the reviewed plan bytes")
    args = parser.parse_args()

    def aws(service, operation, *extra):
        command = ["aws", service, operation, "--region", REGION, "--output", "json", *extra]
        if args.profile:
            command += ["--profile", args.profile]
        result = subprocess.run(command, check=True, capture_output=True, text=True)
        return json.loads(result.stdout or "{}")

    account = aws("sts", "get-caller-identity")["Account"]
    if account != ACCOUNTS[args.stage]:
        raise ValueError("active AWS identity belongs to the wrong account")
    if args.apply_sha256:
        raw = args.plan.read_bytes()
        if hashlib.sha256(raw).hexdigest() != args.apply_sha256:
            raise ValueError("plan digest mismatch")
        plan = json.loads(raw)
        validate(plan, account)
        if plan["stage"] != args.stage:
            raise ValueError("stage mismatch")
        # Recheck every stream before any deletion. Abort the whole operation if one is active.
        for group in plan["groups"]:
            live = {s["logStreamName"]: s for s in aws("logs", "describe-log-streams", "--log-group-name", group["name"])["logStreams"]}
            for stream in group["streams"]:
                current = live.get(stream["name"])
                if current is not None and current.get("lastIngestionTime", 0) >= plan["cutoffMs"]:
                    raise ValueError("planned stream received newer data; regenerate and review")
        pending = []
        for group in plan["groups"]:
            live = {s["logStreamName"] for s in aws("logs", "describe-log-streams", "--log-group-name", group["name"])["logStreams"]}
            pending.extend((group["name"], stream["name"]) for stream in group["streams"] if stream["name"] in live)
        def delete(pair):
            aws("logs", "delete-log-stream", "--log-group-name", pair[0], "--log-stream-name", pair[1])
            return 1
        with ThreadPoolExecutor(max_workers=4) as pool:
            deleted = sum(pool.map(delete, pending))
        print(json.dumps({"deletedStreams": deleted, "planSha256": args.apply_sha256}))
        return
    if not args.cutoff:
        parser.error("--cutoff is required to generate a read-only plan")
    cutoff = datetime.datetime.fromisoformat(args.cutoff.replace("Z", "+00:00"))
    if cutoff.tzinfo is None or cutoff >= datetime.datetime.now(datetime.timezone.utc):
        raise ValueError("cutoff must be a past timezone-aware timestamp")
    cutoff_ms = int(cutoff.timestamp() * 1000)
    groups = []
    remaining = 0
    for group in aws("logs", "describe-log-groups")["logGroups"]:
        if not in_scope(group["logGroupName"], args.stage):
            continue
        streams = []
        for stream in aws("logs", "describe-log-streams", "--log-group-name", group["logGroupName"])["logStreams"]:
            if stream["creationTime"] >= cutoff_ms:
                continue
            if stream.get("lastIngestionTime", 0) >= cutoff_ms:
                remaining += 1
                continue
            streams.append({"name": stream["logStreamName"], "created": stream["creationTime"], "lastIngestion": stream.get("lastIngestionTime", 0)})
        groups.append({"name": group["logGroupName"], "retentionDays": group.get("retentionInDays"), "kmsKeyId": group.get("kmsKeyId"), "streams": streams})
    plan = {"account": account, "stage": args.stage, "region": REGION, "cutoffMs": cutoff_ms, "groups": groups, "historicalStreamsStillActive": remaining}
    validate(plan, account)
    raw = (json.dumps(plan, indent=2) + "\n").encode()
    args.plan.parent.mkdir(parents=True, exist_ok=True)
    args.plan.write_bytes(raw)
    args.plan.chmod(0o600)
    print(json.dumps({"plan": str(args.plan), "sha256": hashlib.sha256(raw).hexdigest(), "groups": len(groups), "streams": sum(len(g["streams"]) for g in groups), "historicalStreamsStillActive": remaining}))


if __name__ == "__main__":
    main()
