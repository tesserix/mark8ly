// Runs `npm audit` at any severity, tolerating only the advisories listed below.
// A vulnerability passes only when EVERY advisory it stems from is allowed, so a
// package picking up an unrelated advisory still fails. Same rule as the shared
// workflow's production audit gate; keep this list in step with audit_allowlist
// in .github/workflows/ci.yml.
const { execFileSync } = require('node:child_process');

const ALLOWLIST = new Set([
  // picomatch ReDoS via extglobs; no patched release (<= 4.0.7 affected).
  // Build-time globs only. Remove once picomatch ships a fix.
  'GHSA-fc5q-39xc-vjpf',
  // glob <=14.0.5: an absolute `ignore` pattern is bypassed when root/cwd
  // contains braces. Only glob@7, under jest and Expo tooling, is affected; the
  // fix is glob 15, a major that jest@7-era callers cannot take. Dev tooling
  // only, never in a shipped bundle. Remove once jest/expo move off glob 7.
  'GHSA-c6wh-w8c3-cv3g',
  // glob <=15.0.4: an includeChildMatches:false ignore pattern built from an
  // unescaped directory name leaks children (published 2026-12-30). glob 14 is
  // pulled in only by jest, Expo, sucrase and the Sentry bundler plugin, all build
  // or test tooling over our own paths; the fix is glob 15.0.5, a major they do
  // not accept. Remove once they allow glob 15.
  'GHSA-ph72-6qx5-m2gq',
  // glob <15.0.14: literal path prefixes bypass childrenIgnored() (low, published
  // 2026-12-31). Same paths as above: glob 14 only via @sentry/bundler-plugins,
  // jest and Expo, build/test tooling; the fix is glob 15. Remove with the one above.
  'GHSA-w4g8-mp59-hhc3',
  // css-what <8.1.0: stack exhaustion on deeply nested selectors, and delimiter
  // re-emission (published 2026-12-10). Only reached via css-select <- react-native-svg,
  // whose CSS module (SvgCss) we never import, and never on untrusted selectors.
  // The fix needs css-select 7, which react-native-svg (^5.1.0) does not accept yet.
  // Remove once react-native-svg moves to css-select 7.
  'GHSA-4x64-245j-54h4',
  'GHSA-2xp8-p559-r942',
  'GHSA-9j36-46c5-8qff',
  // domutils <=4.0.2 CPU/stack exhaustion on deeply nested documents (published
  // 2026-12-22). Same path as css-what above: css-select 5 <- react-native-svg in the
  // merchant app only, SvgCss never imported, no untrusted input; css-select 5 needs
  // domutils 3, which has no fix. Remove with the css-what entries.
  'GHSA-42h4-gpjh-8xhf',
  'GHSA-67qx-9g9r-35qr',
  'GHSA-pvqx-4ghw-x6gp',
  'GHSA-qx47-vpjg-465w',
  'GHSA-f3vc-4w2g-4762',
  'GHSA-5pwf-qwq7-cwxj',
  // parse5 7.x has no fixed release; only the mobile jest jsdom and @types/jsdom use it.
  'GHSA-wp8c-jm64-5g84',
  // plist 3.x in Expo prebuild tooling, which parses our own app plists; fix is a major.
  'GHSA-rwwr-mcmf-whxp',
]);

function advisoryIds(name, vulns, seen = new Set()) {
  if (seen.has(name)) return new Set();
  seen.add(name);
  const ids = new Set();
  for (const via of vulns[name]?.via ?? []) {
    if (typeof via === 'string') {
      for (const id of advisoryIds(via, vulns, seen)) ids.add(id);
    } else {
      const id = String(via.url ?? '').split('/').pop();
      // An advisory we cannot identify can never be allowed.
      ids.add(id || `unknown:${name}`);
    }
  }
  return ids;
}

function blocking(report, allowlist = ALLOWLIST) {
  const vulns = report.vulnerabilities ?? {};
  return Object.keys(vulns).filter((name) => {
    const ids = advisoryIds(name, vulns);
    return ids.size === 0 || [...ids].some((id) => !allowlist.has(id));
  });
}

module.exports = { blocking };

if (require.main === module) {
  let out;
  try {
    out = execFileSync('npm', ['audit', '--json'], { encoding: 'utf8', maxBuffer: 64 * 1024 * 1024 });
  } catch (err) {
    // npm audit exits non-zero whenever it finds anything; the gate below decides.
    out = err.stdout;
  }
  const report = JSON.parse(out);
  if (report.error) {
    console.error('npm audit failed:', report.error.summary ?? report.error);
    process.exit(1);
  }
  const bad = blocking(report);
  if (bad.length) {
    console.error(`Vulnerable packages not covered by the allowlist: ${bad.join(', ')}`);
    console.error('Run `npm audit` for details.');
    process.exit(1);
  }
  console.log(`npm audit: no vulnerabilities outside the allowlist (${[...ALLOWLIST].join(', ')}).`);
}
