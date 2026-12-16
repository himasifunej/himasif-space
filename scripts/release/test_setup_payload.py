import hashlib
import json
from pathlib import Path
import tempfile
import unittest

import publish_update
import setup_payload


class SetupPayload(unittest.TestCase):
    def folder(self, tmp):
        files = Path(tmp) / 'windows-amd64'
        files.mkdir()
        (files / 'Space.exe').write_bytes(b'MZ' + b'x' * 1000)
        (files / 'icon.png').write_bytes(b'png')
        (files / '.mygo-files').write_bytes(b'Space.exe\nicon.png\n')
        nsis = files / 'space-setup-1.2.0-amd64.exe'
        nsis.write_bytes(b'MZ nsis installer')
        return files, nsis

    def test_payload_lists_what_nsis_installs(self):
        with tempfile.TemporaryDirectory() as tmp:
            files, nsis = self.folder(tmp)
            out = Path(tmp) / 'payload'
            p = setup_payload.write_payload(nsis, files, '1.2.0', out)
            self.assertEqual((out / 'space-setup.exe').read_bytes(), nsis.read_bytes())
            written = json.loads((out / 'payload.json').read_text())
            self.assertEqual(written, p)
            self.assertEqual(p['sha256'], hashlib.sha256(nsis.read_bytes()).hexdigest())
            self.assertEqual(p['bytes'], len(b'MZ nsis installer'))
            self.assertEqual({f['name']: f['bytes'] for f in p['files']},
                             {'Space.exe': 1002, 'icon.png': 3, '.mygo-files': 19})

    def test_refuses_another_version_or_missing_files(self):
        with tempfile.TemporaryDirectory() as tmp:
            files, nsis = self.folder(tmp)
            with self.assertRaises(ValueError):
                setup_payload.write_payload(nsis, files, '1.2.1', Path(tmp) / 'p')
            (files / 'icon.png').unlink()
            with self.assertRaises(ValueError):
                setup_payload.write_payload(nsis, files, '1.2.0', Path(tmp) / 'p')

    def test_names_agree_with_publish_and_the_server(self):
        self.assertEqual(setup_payload.bootstrapper_name('1.2.0'), 'Pasang-Space-1.2.0.exe')
        self.assertEqual(publish_update.bootstrapper_name('1.2.0'), setup_payload.bootstrapper_name('1.2.0'))
        server = (Path(__file__).resolve().parents[2] / 'internal/server/cards.go').read_text()
        self.assertIn('"Pasang-Space-" + version + ".exe"', server)

    def test_publish_checks_installer_c_carries_the_nsis_installer(self):
        with tempfile.TemporaryDirectory() as tmp:
            nsis = Path(tmp) / 'space-setup-1.2.0-amd64.exe'
            nsis.write_bytes(b'NSIS-BYTES-1.2.0')
            good = Path(tmp) / 'good.exe'
            good.write_bytes(b'MZ go program ' + nsis.read_bytes() + b' more')
            bad = Path(tmp) / 'bad.exe'
            bad.write_bytes(b'MZ go program NSIS-BYTES-1.1.2')
            self.assertTrue(publish_update.embeds(good, nsis))
            self.assertFalse(publish_update.embeds(bad, nsis))


if __name__ == '__main__':
    unittest.main()
