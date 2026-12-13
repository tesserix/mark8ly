import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { needsMigrateFirst } from './migrate-first.mjs';

const base = 'a'.repeat(40);
const check = (files, compareStatus = 'ahead') => needsMigrateFirst({ base, compareStatus, files, fileCount: files.length });

test('without a deployed base commit the deploy migrates first', () => {
  assert.equal(needsMigrateFirst({ base: '', compareStatus: 'ahead', files: [], fileCount: 0 }), true);
});

test('a diverged or behind comparison migrates first', () => {
  assert.equal(check(['README.md'], 'diverged'), true);
  assert.equal(check(['README.md'], 'behind'), true);
  assert.equal(check(['README.md'], null), true);
});

test('a truncated or unreadable file list migrates first', () => {
  assert.equal(check(Array.from({ length: 300 }, (_, i) => `apps/web/f${i}.ts`)), true);
  assert.equal(needsMigrateFirst({ base, compareStatus: 'ahead', files: undefined, fileCount: 0 }), true);
  assert.equal(needsMigrateFirst({ base, compareStatus: 'ahead', files: ['README.md'], fileCount: undefined }), true);
});

test('the cap counts the entries GitHub listed, not the names renames add', () => {
  // 150 renames list 150 entries but contribute 300 names.
  const names = Array.from({ length: 300 }, (_, i) => `apps/web/f${i}.ts`);
  assert.equal(needsMigrateFirst({ base, compareStatus: 'ahead', files: names, fileCount: 150 }), false);
});

test('a marketplace migration migrates first', () => {
  assert.equal(check(['apps/web/page.tsx', 'services/marketplace-api/migrations/000200_x.up.sql']), true);
  assert.equal(check(['services/marketplace-api/migrations.go']), true);
});

test('a platform migration migrates first', () => {
  assert.equal(check(['services/marketplace-api/internal/platform/migrations/000050_y.up.sql']), true);
});

test('a reference seed source migrates first', () => {
  assert.equal(check(['services/marketplace-api/cmd/platform-seed/main.go']), true);
  assert.equal(check(['services/marketplace-api/internal/platform/seed/locations.json']), true);
});

test('app, infra and doc changes take the plain rollout', () => {
  assert.equal(check(['apps/web/page.tsx', 'infra/aws/sst.config.ts', 'docs/runbook.md',
    'services/marketplace-api/internal/orders/service.go']), false);
});

test('an identical comparison takes the plain rollout', () => {
  assert.equal(check([], 'identical'), false);
});

test('the CLI counts renamed files under their old name and fails safe on bad input', () => {
  const dir = mkdtempSync(join(tmpdir(), 'migrate-first-'));
  const file = join(dir, 'compare.json');
  const run = (...args) => execFileSync(process.execPath, [new URL('./migrate-first.mjs', import.meta.url).pathname, ...args], { encoding: 'utf8' });
  writeFileSync(file, JSON.stringify({ status: 'ahead', files: [{ filename: 'apps/web/a.ts' }] }));
  assert.match(run(base, file), /^migrate-first=false$/m);
  writeFileSync(file, JSON.stringify({ status: 'ahead', files: [{ filename: 'old/x.sql', previous_filename: 'services/marketplace-api/migrations/000001_x.up.sql' }] }));
  assert.match(run(base, file), /^migrate-first=true$/m);
  writeFileSync(file, 'not json');
  assert.match(run(base, file), /^migrate-first=true$/m);
  assert.match(run('', file), /^migrate-first=true$/m);
  assert.match(run('not-a-sha', file), /^migrate-first=true$/m);
});
