import { readFileSync, statSync } from 'node:fs';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';

// Paths whose change means the Backend may need a newer schema or reference seed than the one
// running: the SQL migrations, the files that pin ExpectedSchemaVersion, and what platform-seed
// runs and reads (cmd/platform-seed, plus internal/platform/seed/*.json via the '/seed' rule).
const SCHEMA_PATHS = [
  'services/marketplace-api/migrations/',
  'services/marketplace-api/migrations.go',
  'services/marketplace-api/internal/platform/migrations/',
  'services/marketplace-api/internal/platform/migrations.go',
  'services/marketplace-api/cmd/platform-seed/',
];
// GitHub's compare API lists at most 300 files.
const FILE_LIST_CAP = 300;

const touchesSchema = path => SCHEMA_PATHS.some(prefix => path.startsWith(prefix))
  || (path.startsWith('services/') && path.includes('/seed'));

// Returns [needsMigrateFirst, reason]. Anything it cannot vouch for counts as a schema change.
// `fileCount` is the number of entries GitHub listed, which is what its cap applies to; `files`
// holds more names than that when a rename contributes both of its paths.
export function decide({ base, compareStatus, files, fileCount }) {
  if (!base) return [true, 'no deployed base commit found'];
  if (compareStatus !== 'ahead' && compareStatus !== 'identical') return [true, `compare status is ${compareStatus}`];
  if (!Array.isArray(files) || !Number.isSafeInteger(fileCount) || fileCount >= FILE_LIST_CAP) {
    return [true, 'the changed-file list is incomplete'];
  }
  const hit = files.find(path => typeof path !== 'string' || touchesSchema(path));
  if (hit !== undefined) return [true, `${hit} changes the schema or seed`];
  return [false, `${fileCount} changed files since ${base.slice(0, 8)}, none in the schema or seed`];
}

export const needsMigrateFirst = input => decide(input)[0];

if (process.argv[1] && pathToFileURL(resolve(process.argv[1])).href === import.meta.url) {
  let result = [true, 'the comparison could not be read'];
  try {
    const [base, file] = process.argv.slice(2);
    if (base && !/^[a-f0-9]{40}$/.test(base)) throw new Error('Invalid base');
    let compare = {};
    if (base) {
      if (!file || statSync(file).size > 16 * 1024 * 1024) throw new Error('Invalid comparison');
      compare = JSON.parse(readFileSync(file, 'utf8'));
    }
    // A rename counts under both names, so moving a migration out of its folder still counts.
    const files = Array.isArray(compare?.files)
      ? compare.files.flatMap(f => f?.previous_filename ? [f.filename, f.previous_filename] : [f?.filename])
      : undefined;
    result = decide({ base, compareStatus: compare?.status, files, fileCount: compare?.files?.length });
  } catch {
    // Fail safe: keep result as migrate-first.
  }
  console.log(`migrate-first=${result[0]}`);
  console.log(`reason=${result[1]}`);
}
