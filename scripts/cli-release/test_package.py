import hashlib
import json
import pathlib
import platform
import subprocess
import sys
import tarfile
import tempfile
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[2]
SCRIPT = ROOT / 'scripts/cli-release/package.py'


class PackageTest(unittest.TestCase):
    def test_development_never_uses_a_stable_tag_or_latest(self):
        from publish import release_tag, publication_policy
        dev = dict(channel='development', version='1.0.0-dev.gaaaaaaaaaaaa', revision='a'*40)
        self.assertEqual(release_tag(dev), 'cli-v1.0.0-dev.gaaaaaaaaaaaa')
        self.assertEqual(publication_policy(dev), (True, False))
        prod = dict(channel='production', version='1.0.1', revision='a'*40)
        self.assertEqual(release_tag(prod), 'v1.0.1')
        self.assertEqual(publication_policy(prod), (False, True))
        self.assertEqual(publication_policy(prod, 'v1.0.2'), (False, False))
        self.assertEqual(publication_policy(prod, 'v1.0.0'), (False, True))
        with self.assertRaises(ValueError): publication_policy(dict(dev, version='1.0.0'))
        with self.assertRaises(ValueError): publication_policy(dict(prod, version=dev['version']))

    def test_stable_publication_requires_successful_production_deployment(self):
        from publish import require_production_deployment
        with self.assertRaises(ValueError): require_production_deployment([])
        with self.assertRaises(ValueError): require_production_deployment([dict(context='deployed/development', state='success')])
        with self.assertRaises(ValueError): require_production_deployment([dict(context='deployed/production', state='failure'), dict(context='deployed/production', state='success')])
        require_production_deployment([dict(context='deployed/production', state='success')])

    def test_publication_refuses_wrong_source_and_tampered_downloads(self):
        from package import TARGETS
        from publish import verify
        with tempfile.TemporaryDirectory() as temp:
            dest = pathlib.Path(temp)
            revision = 'a' * 40
            manifest = dict(channel='development', version='1.0.0-dev.gaaaaaaaaaaaa', protocol=1, revision=revision, targets=list(TARGETS))
            (dest / 'build.json').write_text(json.dumps(manifest))
            for target in TARGETS:
                (dest / ('mark8ly_' + target.replace('/', '_') + '.tar.gz')).write_bytes(b'fixture archive')
            files = sorted(dest.iterdir())
            (dest / 'SHA256SUMS').write_text(''.join(
                f'{hashlib.sha256(path.read_bytes()).hexdigest()}  {path.name}\n' for path in files))
            self.assertEqual(verify(dest, revision)['revision'], revision)
            with self.assertRaisesRegex(ValueError, 'source'):
                verify(dest, 'b' * 40)
            files[-1].write_bytes(b'changed in transit')
            with self.assertRaisesRegex(ValueError, 'checksum'):
                verify(dest, revision)

    def test_native_archive_identifies_source_and_has_valid_checksums(self):
        system = {'Darwin': 'darwin', 'Linux': 'linux'}[platform.system()]
        arch = {'arm64': 'arm64', 'aarch64': 'arm64', 'x86_64': 'amd64'}[platform.machine()]
        revision = subprocess.check_output(['git', 'rev-parse', 'HEAD'], cwd=ROOT, text=True).strip()
        for channel, selected in [('development', None), ('production', '1.0.1')]:
            with tempfile.TemporaryDirectory() as temp:
                dest = pathlib.Path(temp)
                subprocess.run([sys.executable, str(SCRIPT), '--output', temp, '--revision', revision,
                                '--target', f'{system}/{arch}', '--channel', channel, *(['--version', selected] if selected else [])], cwd=ROOT, check=True)
                manifest = json.loads((dest / 'build.json').read_text())
                self.assertEqual(manifest['revision'], revision)
                self.assertEqual(manifest['channel'], channel)
                self.assertEqual(manifest['version'], selected or '1.0.0-dev.g'+revision[:12])
                self.assertIn(revision, manifest['documentation'])
                archive = dest / f'mark8ly_{system}_{arch}.tar.gz'
                with tarfile.open(archive) as tf:
                    self.assertEqual(set(tf.getnames()), {'mark8ly', 'README.md'})
                    self.assertTrue(tf.getmember('mark8ly').mode & 0o111)
                    tf.extractall(dest / 'unpacked', filter='data')
                result = subprocess.check_output([str(dest / 'unpacked/mark8ly'), 'version', '--json'], text=True)
                version = json.loads(result)
                self.assertEqual(version['revision'], revision)
                self.assertEqual(version['version'], manifest['version'])
                required_go = next(line.split()[1] for line in (ROOT / 'cli/go.mod').read_text().splitlines() if line.startswith('go '))
                self.assertEqual(version['go_version'], 'go' + required_go)
                for line in (dest / 'SHA256SUMS').read_text().splitlines():
                    digest, name = line.split('  ')
                    self.assertEqual(digest, hashlib.sha256((dest / name).read_bytes()).hexdigest())

    def test_invalid_revision_cannot_be_published_as_a_build(self):
        with tempfile.TemporaryDirectory() as temp:
            result = subprocess.run([sys.executable, str(SCRIPT), '--output', temp,
                                     '--revision', 'not-a-commit'], capture_output=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertEqual(list(pathlib.Path(temp).iterdir()), [])


if __name__ == '__main__':
    unittest.main()
