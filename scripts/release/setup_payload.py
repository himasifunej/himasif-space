#!/usr/bin/env python3
"""Put the NSIS installer into tools/spacesetup/payload and build installer C.

Installer C ("Pasang Space", canvas f7630851126f, design C) is a MyGo
window that runs the NSIS installer of the same version silently. The NSIS
installer stays the engine and the update file: the update manifest keeps
pointing at it. This writes payload/space-setup.exe and payload.json (the
installer's checksum and the files it writes into Space's folder, whose
sizes the progress follows), then builds tools/spacesetup for Windows.

    python3 scripts/release/setup_payload.py --nsis dist/.../space-setup-1.2.0-amd64.exe \
        --files dist/.../windows-amd64 --version 1.2.0 --out dist/setup

build_release.py calls it on its source snapshot. Run by hand on a working
tree, it leaves the payload in tools/spacesetup/payload (git ignores it).
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[2]
# The files the NSIS installer writes into Space's folder (MyGo's
# template: the program, its icon and its list of files). Space.exe is
# nearly all of the bytes.
INSTALLED = ('Space.exe', 'icon.png', '.mygo-files')
# A budget for the program: MyGo's minimal Windows program is about 12 MB
# and the NSIS installer about 8 MB. More means something else got in.
MAX_MB = 26


def bootstrapper_name(version):
    """The download's name, distinct from the NSIS installer's
    (space-setup-<version>-amd64.exe), which updates keep using."""
    return 'Pasang-Space-' + version + '.exe'


def sha256(path):
    digest = hashlib.sha256()
    with Path(path).open('rb') as source:
        for chunk in iter(lambda: source.read(1 << 20), b''):
            digest.update(chunk)
    return digest.hexdigest()


def write_payload(nsis, files, version, payload_dir):
    nsis, files, payload_dir = Path(nsis), Path(files), Path(payload_dir)
    if f'-{version}-' not in nsis.name:
        raise ValueError(f'{nsis.name} is not the NSIS installer of {version}')
    listed = []
    for name in INSTALLED:
        path = files / name
        if not path.is_file():
            raise ValueError(f'{path} is missing: the payload lists what NSIS installs')
        listed.append({'name': name, 'bytes': path.stat().st_size})
    payload_dir.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(nsis, payload_dir / 'space-setup.exe')
    payload = {'version': version, 'installer': nsis.name, 'sha256': sha256(nsis),
               'bytes': nsis.stat().st_size, 'files': listed}
    (payload_dir / 'payload.json').write_text(json.dumps(payload, indent=2) + '\n', encoding='utf-8')
    return payload


def build(source, version, out, env, go='go', output=None):
    """Builds tools/spacesetup of source for windows/amd64 into out and
    returns the program, renamed for download."""
    out = Path(out)
    work = out / 'mygo'
    subprocess.run([go, 'tool', 'mygo', 'build', '-platform', 'windows/amd64', '-skip-installer',
                    '-version', version, '-max-size', str(MAX_MB), '-o', str(work), './tools/spacesetup'],
                   cwd=source, env=env, check=True, stdout=output, stderr=subprocess.STDOUT if output else None)
    programs = [p for p in work.rglob('*.exe')]
    if len(programs) != 1:
        raise ValueError(f'expected one program from mygo build, found {[str(p) for p in programs]}')
    target = out / bootstrapper_name(version)
    shutil.copyfile(programs[0], target)
    return target


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument('--nsis', required=True, help='the NSIS installer, space-setup-<version>-amd64.exe')
    parser.add_argument('--files', required=True, help='the folder of Space.exe and icon.png it installs')
    parser.add_argument('--version', required=True)
    parser.add_argument('--out', required=True, help='where Pasang-Space-<version>.exe goes')
    parser.add_argument('--source', default=str(ROOT), help='the module to build in')
    args = parser.parse_args()
    source = Path(args.source).resolve()
    write_payload(args.nsis, args.files, args.version, source / 'tools/spacesetup/payload')
    env = dict(os.environ)
    print(build(source, args.version, Path(args.out).resolve(), env))


if __name__ == '__main__':
    try:
        main()
    except (ValueError, OSError, subprocess.CalledProcessError) as error:
        print('setup_payload: ' + str(error), file=sys.stderr)
        sys.exit(1)
