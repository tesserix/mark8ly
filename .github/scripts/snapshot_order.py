"""One-time ordering repair for the failed production update 50512635214."""
import json
from pathlib import Path
import subprocess
import tempfile

KEY = "app/mark8ly/production.json"
BROKEN = "XgBiterOhqPKBr9hYzS75zit8mDPiT18"
REFERENCE = "o7IHJiQTcmWbEyKDuVtdMA6XazonrwMx"


def reorder(reference, current):
    previous, latest = [item["checkpoint"]["latest"] for item in (reference, current)]
    for snapshot in (previous, latest):
        if snapshot.get("pending_operations") or any(r.get("delete") for r in snapshot["resources"]):
            raise ValueError("pending resource operations")
    order = [row["urn"] for row in previous["resources"]]
    rows = {row["urn"]: row for row in latest["resources"]}
    if len(rows) != len(order) or len(rows) != len(latest["resources"]) or set(order) != set(rows):
        raise ValueError("resource sets differ")
    seen = set()
    for urn in order:
        row = rows[urn]
        deps = set(row.get("dependencies", []))
        for values in row.get("propertyDependencies", {}).values():
            deps.update(values)
        if row.get("parent"):
            deps.add(row["parent"])
        if row.get("provider"):
            deps.add(row["provider"].rsplit("::", 1)[0])
        if not deps.issubset(seen):
            raise ValueError("reference order cannot satisfy current dependencies")
        seen.add(urn)
    latest["resources"] = [rows[urn] for urn in order]
    return current


def aws(*args):
    return json.loads(subprocess.check_output(["aws", *args, "--output", "json"]))


def repair():
    if aws("sts", "get-caller-identity")["Account"] != "838547582458":
        raise ValueError("wrong account")
    bucket = "sst-state-atsmomkcmkhe"
    if aws("s3api", "get-bucket-versioning", "--bucket", bucket).get("Status") != "Enabled":
        raise ValueError("versioning required")
    target = ["--bucket", bucket, "--key", KEY]
    head = aws("s3api", "head-object", *target)
    if head["VersionId"] != BROKEN:
        raise ValueError("checkpoint changed")
    with tempfile.TemporaryDirectory() as temp:
        def read(version, name):
            path = Path(temp) / name
            aws("s3api", "get-object", *target, "--version-id", version, str(path))
            return path.read_bytes()

        original = read(BROKEN, "original")
        ref = json.loads(read(REFERENCE, "reference"))
        fixed = reorder(ref, json.loads(original))
        resources = fixed["checkpoint"]["latest"]["resources"]
        if len(resources) != 366 or not all(r["urn"].startswith("urn:pulumi:production::mark8ly::") for r in resources):
            raise ValueError("unexpected stack")
        # Keep the immutable original version and a second, private copy.
        backup = "mark8ly/deploy-diagnostics/production/50512635214-2/before-order-repair.json"
        aws("s3api", "put-object", "--bucket", bucket, "--key", backup, "--if-none-match", "*",
            "--body", str(Path(temp) / "original"))
        path = Path(temp) / "ordered"
        path.write_text(json.dumps(fixed, separators=(",", ":"), allow_nan=False))
        if json.loads(path.read_bytes()) != fixed:
            raise ValueError("serialization changed the checkpoint")
        result = aws("s3api", "put-object", *target, "--if-match", head["ETag"],
                     "--content-type", head["ContentType"], "--body", str(path))
        if read(result["VersionId"], "verified") != path.read_bytes():
            raise ValueError("checkpoint verification failed")
        print("Verified production dependency order for all 366 resources.")


if __name__ == "__main__":
    repair()
