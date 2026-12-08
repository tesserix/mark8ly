import { readFileSync, statSync } from 'node:fs';
import { resolve } from 'node:path';
import { pathToFileURL } from 'node:url';

export function ciPassed(text, sha, mainSha) {
  if (!/^[a-f0-9]{40}$/.test(sha)) throw new Error('Invalid deployment source');
  if (mainSha !== sha) return false;
  const pages = JSON.parse(text);
  if (!Array.isArray(pages) || pages.length > 100) throw new Error('Invalid check metadata');
  const checks = pages.flatMap(page => {
    if (!page || !Array.isArray(page.check_runs)) throw new Error('Invalid check metadata');
    return page.check_runs;
  });
  const gates = checks.filter(check => check?.name === 'CI gate' && check?.head_sha === sha
    && check?.app?.slug === 'github-actions');
  if (!gates.every(check => Number.isSafeInteger(check.id) && check.id > 0)) throw new Error('Invalid check metadata');
  const latest = gates.sort((a, b) => b.id - a.id)[0];
  return latest?.status === 'completed' && latest?.conclusion === 'success';
}

if (process.argv[1] && pathToFileURL(resolve(process.argv[1])).href === import.meta.url) {
  try {
    const file = process.argv[3];
    if (!file || statSync(file).size > 4 * 1024 * 1024 || !ciPassed(readFileSync(file, 'utf8'), process.argv[2], process.argv[4])) {
      throw new Error('Required CI unavailable');
    }
    console.log('Required CI gate passed for the exact deployment source.');
  } catch {
    console.error('Source is stale or its required CI gate has not passed; no deployment authorized.');
    process.exitCode = 1;
  }
}
