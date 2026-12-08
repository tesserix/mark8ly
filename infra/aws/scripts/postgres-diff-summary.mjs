import { readFileSync, statSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";

const prefix = "urn:pulumi:development::mark8ly::";
const component = `${prefix}sst:aws:Postgres::Db`;
const version = `${prefix}sst:aws:Postgres$sst:sst:Version::DbVersion`;
const group = `${prefix}aws:ec2/securityGroup:SecurityGroup::Db`;
const operations = new Set(["same", "create", "read", "update", "delete", "replace", "create-replacement", "delete-replaced", "read-replacement", "discard", "discard-replaced", "import", "import-replacement", "refresh", "remove-pending-replace"]);
const readOnly = new Set(["same", "read", "read-replacement", "discard", "discard-replaced"]);

export function summarize(text) {
  const rows = JSON.parse(text);
  if (!Array.isArray(rows)) throw new Error("Invalid SST preview metadata");
  const resources = [];
  let unsafe = false;
  for (const row of rows) {
    if (!row || typeof row !== "object" || typeof row.urn !== "string" || typeof row.op !== "string") {
      throw new Error("Invalid SST preview metadata");
    }
    if (row.urn !== component && row.urn !== group && !row.urn.startsWith(`${prefix}sst:aws:Postgres$`)) continue;
    const name = row.urn.split("::").at(-1);
    if (!/^[A-Za-z0-9_-]{1,120}$/.test(name) || !operations.has(row.op)) throw new Error("Invalid SST database preview metadata");
    resources.push({name, operation: row.op});
    if (row.urn !== component && row.urn !== version && !readOnly.has(row.op)) unsafe = true;
  }
  return {resources, unsafe};
}

if (process.argv[1] && pathToFileURL(resolve(process.argv[1])).href === import.meta.url) {
  try {
    const file = process.argv[2];
    if (!file || statSync(file).size > 16 * 1024 * 1024) throw new Error("Invalid preview capture");
    const result = summarize(readFileSync(file, "utf8"));
    console.log(JSON.stringify(result));
    if (result.unsafe) process.exitCode = 2;
  } catch {
    console.error("Could not validate database preview metadata; private input was not published.");
    process.exitCode = 1;
  }
}
