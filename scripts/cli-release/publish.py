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
    if not re.fullmatch(r'\d+\.\d+\.\d+', manifest['version']):
        raise ValueError('invalid semantic version')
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
    tag = f"cli-v{manifest['version']}-{args.revision[:12]}"

    def gh(*arguments, check=True):
        return subprocess.run(['gh', *arguments, '--repo', args.repo],
                              check=check, capture_output=True, text=True)

    latest = gh('release', 'view', '--json', 'tagName,targetCommitish', check=False)
    make_latest = True
    if latest.returncode == 0:
        current = json.loads(latest.stdout)
        source = current['targetCommitish']
        if re.fullmatch('[0-9a-f]{40}', source) and source != args.revision:
            subprocess.run(['git', 'fetch', '--no-tags', 'origin', source], check=True,
                           stdout=subprocess.DEVNULL)
            relation = subprocess.run(['git', 'merge-base', '--is-ancestor', args.revision, source])
            if relation.returncode not in (0, 1):
                raise RuntimeError('could not determine release ordering')
            make_latest = relation.returncode != 0
    existing = gh('release', 'view', tag, '--json', 'targetCommitish,isDraft,assets', check=False)
    files = [str(p) for p in sorted(args.directory.iterdir())]
    notes = args.directory.parent / ('notes-' + args.revision + '.md')
    notes.write_text(
        f"CLI **{manifest['version']}**, protocol **{manifest['protocol']}**.\n\n"
        f"Source: `{args.revision}`. Packages are standalone macOS/Linux binaries.\n\n"
        f"[CLI documentation]({manifest['documentation']}) · "
        f"[Development walkthrough]({manifest['walkthrough']})\n\n"
        'Verify downloads against `SHA256SUMS`; `build.json` records the source and platform list.\n')
    if existing.returncode == 0:
        release = json.loads(existing.stdout)
        if release['targetCommitish'] != args.revision:
            raise ValueError('existing release points at a different source')
        if not release['isDraft']:
            if {a['name'] for a in release['assets']} != {p.name for p in args.directory.iterdir()}:
                raise ValueError('published release has incomplete assets')
            print(f'release already published: {tag}')
            return
        gh('release', 'upload', tag, *files, '--clobber')
    else:
        gh('release', 'create', tag, *files, '--draft', '--latest=false',
           '--target', args.revision, '--title', f"CLI {manifest['version']} ({args.revision[:12]})",
           '--notes-file', str(notes))
    # The latest pointer changes only after every asset is present in the draft.
    gh('release', 'edit', tag, '--draft=false', f'--latest={str(make_latest).lower()}',
       '--notes-file', str(notes))
    print(json.dumps(dict(tag=tag, revision=args.revision, latest=make_latest)))


if __name__ == '__main__':
    main()
