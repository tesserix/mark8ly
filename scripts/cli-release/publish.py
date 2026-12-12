#!/usr/bin/env python3
"""Publish source-pinned CLI assets; advance latest only after complete upload."""
import argparse
import hashlib
import json
import pathlib
import re
import subprocess

from package import TARGETS


def verify(directory, revision):
    manifest = json.loads((directory / 'build.json').read_text())
    if manifest['revision'] != revision or not re.fullmatch(r'[0-9a-f]{40}', revision):
        raise ValueError('package source does not match the checked-out commit')
    if set(manifest['targets']) != set(TARGETS):
        raise ValueError('all supported platforms must be packaged')
    publication_policy(manifest)
    expected = {'build.json'} | {'mark8ly_' + t.replace('/', '_') + '.tar.gz' for t in TARGETS}
    lines = (directory / 'SHA256SUMS').read_text().splitlines()
    seen = set()
    for line in lines:
        digest, name = line.split('  ')
        if name not in expected or name in seen or not re.fullmatch('[0-9a-f]{64}', digest):
            raise ValueError('unexpected checksum entry')
        seen.add(name)
        path = directory / name
        if path.is_symlink() or hashlib.sha256(path.read_bytes()).hexdigest() != digest:
            raise ValueError('package checksum mismatch')
    if seen != expected or {p.name for p in directory.iterdir()} != expected | {'SHA256SUMS'}:
        raise ValueError('package files are missing or unexpected')
    return manifest


def publication_policy(manifest, latest_tag=None):
    channel, version = manifest.get('channel'), manifest['version']
    if channel == 'development' and re.fullmatch(r'\d+\.\d+\.\d+-dev\.g' + manifest['revision'][:12], version):
        return True, False
    if channel == 'production' and re.fullmatch(r'(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)', version):
        current = re.fullmatch(r'v(\d+)\.(\d+)\.(\d+)', latest_tag or '')
        latest = current is None or tuple(map(int, version.split('.'))) >= tuple(map(int, current.groups()))
        return False, latest
    raise ValueError('release version does not match its channel')


def release_tag(manifest):
    publication_policy(manifest)
    return ('cli-v' if manifest['channel'] == 'development' else 'v') + manifest['version']


def require_production_deployment(statuses):
    current = next((s for s in statuses if s['context'] == 'deployed/production'), None)
    if current is None or current['state'] != 'success':
        raise ValueError('stable CLI publication requires a successful production deployment of this source')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--directory', type=pathlib.Path, required=True)
    parser.add_argument('--revision', required=True)
    parser.add_argument('--repo', required=True, choices=['tesserix/mark8ly'])
    args = parser.parse_args()
    manifest = verify(args.directory, args.revision)
    checked_out = subprocess.check_output(['git', 'rev-parse', 'HEAD'], text=True).strip()
    if checked_out != args.revision:
        raise ValueError('refusing publication from a different source checkout')

    def gh(*arguments, check=True):
        return subprocess.run(['gh', *arguments, '--repo', args.repo],
                              check=check, capture_output=True, text=True)

    prerelease, make_latest = publication_policy(manifest)
    if not prerelease:
        statuses = subprocess.check_output(['gh', 'api', f'repos/{args.repo}/commits/{args.revision}/statuses?per_page=100'], text=True)
        require_production_deployment(json.loads(statuses))
        latest = gh('release', 'view', '--json', 'tagName', check=False)
        if latest.returncode == 0:
            _, make_latest = publication_policy(manifest, json.loads(latest.stdout)['tagName'])
    tag = release_tag(manifest)
    existing = gh('release', 'view', tag, '--json', 'targetCommitish,isDraft,isPrerelease,assets', check=False)
    files = [str(p) for p in sorted(args.directory.iterdir())]
    notes = args.directory.parent / ('notes-' + args.revision + '.md')
    notes.write_text(
        f"CLI **{manifest['version']}** ({manifest['channel']}), protocol **{manifest['protocol']}**.\n\n"
        f"Source: `{args.revision}`. Packages are standalone macOS/Linux binaries.\n\n"
        f"[CLI documentation]({manifest['documentation']}) · "
        f"[Development walkthrough]({manifest['walkthrough']})\n\n"
        'Verify downloads against `SHA256SUMS`; `build.json` records the source and platform list.\n')
    if existing.returncode == 0:
        release = json.loads(existing.stdout)
        if release['targetCommitish'] != args.revision:
            raise ValueError('existing release points at a different source')
        if release['isPrerelease'] != prerelease:
            raise ValueError('existing release belongs to a different channel; refusing to relabel binaries')
        if not release['isDraft']:
            if {a['name'] for a in release['assets']} != {p.name for p in args.directory.iterdir()}:
                raise ValueError('published release has incomplete assets')
            print(f'release already published: {tag}')
            return
        gh('release', 'upload', tag, *files, '--clobber')
    else:
        gh('release', 'create', tag, *files, '--draft', f'--prerelease={str(prerelease).lower()}', '--latest=false',
           '--target', args.revision, '--title', f"Mark8ly CLI {tag}",
           '--notes-file', str(notes))
    # The latest pointer changes only after every asset is present in the draft.
    gh('release', 'edit', tag, '--draft=false', f'--prerelease={str(prerelease).lower()}', f'--latest={str(make_latest).lower()}',
       '--notes-file', str(notes))
    print(json.dumps(dict(tag=tag, revision=args.revision, latest=make_latest)))


if __name__ == '__main__':
    main()
