#!/usr/bin/env python3
"""Build reproducible standalone CLI archives and source-linked metadata."""
import argparse
import gzip
import hashlib
import io
import json
import os
import pathlib
import re
import subprocess
import tarfile
import tempfile

ROOT = pathlib.Path(__file__).resolve().parents[2]
TARGETS = ('darwin/arm64', 'darwin/amd64', 'linux/arm64', 'linux/amd64')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--output', required=True, type=pathlib.Path)
    parser.add_argument('--revision', required=True)
    parser.add_argument('--channel', choices=['development','production'], default='development')
    parser.add_argument('--version', help='Stable version allocated by production promotion')
    parser.add_argument('--target', action='append', choices=TARGETS)
    args = parser.parse_args()
    if not re.fullmatch(r'[0-9a-f]{40}', args.revision):
        parser.error('revision must be a full Git commit SHA')
    protocol = json.loads((ROOT / 'cli/internal/command/protocol.json').read_text())
    version_args = ['node', str(ROOT / 'scripts/cli-release/version.mjs'), args.channel, args.revision]
    if args.version: version_args.append(args.version)
    version = subprocess.check_output(version_args, text=True).strip()
    targets = args.target or list(TARGETS)
    if len(set(targets)) != len(targets):
        parser.error('duplicate build target')
    args.output.mkdir(parents=True, exist_ok=True)
    if any(args.output.iterdir()):
        parser.error('output directory must be empty')
    base = f'https://github.com/tesserix/mark8ly/blob/{args.revision}'
    manifest = {
        'version': version, 'channel': args.channel, 'protocol': protocol['protocol'],
        'revision': args.revision, 'targets': targets,
        'documentation': f'{base}/cli/README.md',
        'walkthrough': f'{base}/docs/cli/end-to-end-development.md',
    }
    readme = (f"Mark8ly CLI {version}\nSource: {args.revision}\n\n"
              'Install: mkdir -p "$HOME/.local/bin" && install -m 0755 mark8ly "$HOME/.local/bin/mark8ly"\n'
              'Add $HOME/.local/bin to PATH, then run: mark8ly version\n\n'
              f"CLI documentation: {manifest['documentation']}\n"
              f"Development walkthrough: {manifest['walkthrough']}\n")
    with tempfile.TemporaryDirectory(prefix='mark8ly-cli-build-') as temp:
        binary = pathlib.Path(temp) / 'mark8ly'
        for target in targets:
            goos, goarch = target.split('/')
            env = dict(os.environ, GOWORK='off', CGO_ENABLED='0', GOOS=goos, GOARCH=goarch)
            subprocess.run(['go', 'build', '-trimpath', '-buildvcs=false', '-ldflags',
                            '-s -w -X github.com/mark8ly/cli/internal/command.revision=' + args.revision + ' -X github.com/mark8ly/cli/internal/command.buildVersion=' + version,
                            '-o', str(binary), './cmd/mark8ly'], cwd=ROOT / 'cli', env=env, check=True)
            archive = args.output / f'mark8ly_{goos}_{goarch}.tar.gz'
            with archive.open('wb') as raw:
                with gzip.GzipFile(filename='', fileobj=raw, mode='wb', mtime=0) as compressed:
                    with tarfile.open(fileobj=compressed, mode='w') as tar:
                        for name, data, mode in [('mark8ly', binary.read_bytes(), 0o755),
                                                 ('README.md', readme.encode(), 0o644)]:
                            entry = tarfile.TarInfo(name)
                            entry.size, entry.mode, entry.mtime = len(data), mode, 0
                            tar.addfile(entry, io.BytesIO(data))
            print(f'built {archive.name}', flush=True)
    (args.output / 'build.json').write_text(json.dumps(manifest, indent=2) + '\n')
    files = sorted(args.output.iterdir())
    (args.output / 'SHA256SUMS').write_text(''.join(
        f'{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n' for path in files))


if __name__ == '__main__':
    main()
