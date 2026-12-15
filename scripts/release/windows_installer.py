#!/usr/bin/env python3
"""Add Space-owned registry cleanup and Space's own pages to MyGo's NSIS
installer, then compile it.

Used only by build_release.py's temporary makensis wrapper. The SDK remains
unchanged. Fail on an unexpected template rather than shipping partial cleanup.

The pages (option A of the installer canvas f7630851126f) are Indonesian,
with a welcome page, Sarang-styled side and header images picked for the
screen's scale, and "Buka Space" on the finish page. None of it runs in a
silent install (/S), which the updater uses: NSIS shows no page then and
calls no .onGUIInit.
"""
import json
import os
from pathlib import Path
import sys

ROOT = Path(__file__).resolve().parents[2]
IMAGES = Path(__file__).resolve().parent / 'installer'
SCALES = (100, 150, 200)

MARKER = '; Space desktop registration cleanup'
# Card links from the web open the app (0.4.6): the template must register
# space:// (urlSchemes in app/mygo.json) as well as himasif-space://.
SCHEMES = ('Software\\Classes\\himasif-space\\shell\\open\\command', 'Software\\Classes\\space\\shell\\open\\command')
ANCHOR = 'Section "Uninstall"\n  Push "$INSTDIR"\n  Call un.CloseApp\n'
INSTALL_ANCHOR = 'Section\n  Call OwnFolder\n  Push "$INSTDIR"\n  Call CloseApp\n'
CLOSE_ANCHOR = "  close:\n  nsExec::Exec "
UPDATES = r'$APPDATA\himasif-space\device\updates'
# The handle lives until NSIS exits, including on cancel or failure.
INSTALLER_ACTIVE = r"""  System::Call 'kernel32::CreateMutexW(p 0, i 0, w "Local\HIMASIF.Space.Installer") p .r0'""" + '\n'
# Older Space versions ignore the mutex. Invalidate their queued download
# before sending WM_CLOSE, so their own checksum check prevents a launch.
DISCARD_READY = f'  Delete "{UPDATES}\\ready.json"\n  Delete "{UPDATES}\\space-setup-*.exe"\n  ClearErrors\n'
CLEANUP = r'''
  ; Space desktop registration cleanup
  ; A portable/other installation may own the entry: compare before deleting.
  ReadRegStr $0 HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "HIMASIF Space"
  StrCmp $0 '$\"$INSTDIR\Space.exe$\" --background' 0 space_keep_startup
    DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Run" "HIMASIF Space"
    DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run" "HIMASIF Space"
  space_keep_startup:
  ReadRegStr $0 HKCU "Software\Classes\AppUserModelId\id.himasif.space" "SpaceExecutable"
  StrCmp $0 "$INSTDIR\Space.exe" 0 space_keep_notifier
    DeleteRegKey HKCU "Software\Classes\AppUserModelId\id.himasif.space"
  space_keep_notifier:
'''


# The two messages of MyGo's CloseApp (installer and uninstaller each have
# one): English in the SDK, Indonesian in Space's installer. The second
# also shows under /S, so an update that cannot close Space says it too.
MESSAGES = (
    ('"Space is running. Close it to continue?"',
     '"Space sedang berjalan. Tutup Space untuk melanjutkan?"'),
    ('"Space is still running. Quit it, then try again."',
     '"Space masih berjalan. Keluar dari Space, lalu coba lagi."'),
)
PAGES_ANCHOR = '!insertmacro MUI_PAGE_DIRECTORY\n!insertmacro MUI_PAGE_INSTFILES\n!insertmacro MUI_PAGE_FINISH\n'
UNPAGES_ANCHOR = '!insertmacro MUI_UNPAGE_CONFIRM\n!insertmacro MUI_UNPAGE_INSTFILES\n'
LANGUAGE_ANCHOR = ('!insertmacro MUI_LANGUAGE "English"\n'
                   'LangString MYGO_DESKTOP_SHORTCUT ${LANG_ENGLISH} "Create a desktop shortcut"\n')
BRANDING_ANCHOR = 'BrandingText " "\n'


def nsis_path(path):
    return '"' + str(path).replace('"', '$\\"') + '"'


def image_pick(function, uninstaller):
    """The .onGUIInit function that swaps the 100% images MUI extracted for
    the ones of the screen's scale: the dialog grows with the DPI (Space's
    installer is DPI aware), so an image drawn for that size stays sharp."""
    lines = ['Function ' + function,
             '  ; LOGPIXELSX of the screen: 96 at 100%, 144 at 150%, 192 at 200%.',
             "  System::Call 'user32::GetDC(p 0) p .r1'",
             "  System::Call 'gdi32::GetDeviceCaps(p r1, i 88) i .r0'",
             "  System::Call 'user32::ReleaseDC(p 0, p r1)'"]
    # Each step jumps to the next when the screen is below its DPI.
    for scale, dpi, below in ((200, 168, 'space_image_150'), (150, 120, 'space_image_100')):
        lines.append('  IntCmp $0 %d 0 %s' % (dpi, below))
        if not uninstaller:
            lines.append('  File "/oname=$PLUGINSDIR\\modern-wizard.bmp" ' + nsis_path(IMAGES / ('sisi-%d.bmp' % scale)))
        lines += ['  File "/oname=$PLUGINSDIR\\modern-header.bmp" ' + nsis_path(IMAGES / ('kepala-%d.bmp' % scale)),
                  '  Goto space_image_set',
                  below + ':']
    lines += ['  Return',
              'space_image_set:',
              '  SetBrandingImage /IMGID=1046 /RESIZETOFIT "$PLUGINSDIR\\modern-header.bmp"',
              'FunctionEnd', '']
    return '\n'.join(lines)


def pages(version):
    side, head = IMAGES / 'sisi-100.bmp', IMAGES / 'kepala-100.bmp'
    return ('; Space installer pages\n'
            'Caption "Pemasangan Space"\n'
            'UninstallCaption "Copot Space"\n'
            'MiscButtonText "< &Kembali" "&Berikutnya >" "Batal" "&Tutup"\n'
            'InstallButtonText "&Pasang"\n'
            'UninstallButtonText "&Copot"\n'
            'SpaceTexts "Dibutuhkan: " "Tersedia: "\n'
            '!define MUI_HEADERIMAGE\n'
            '!define MUI_HEADERIMAGE_RIGHT\n'
            '!define MUI_HEADERIMAGE_BITMAP ' + nsis_path(head) + '\n'
            '!define MUI_WELCOMEFINISHPAGE_BITMAP ' + nsis_path(side) + '\n'
            '!define MUI_CUSTOMFUNCTION_GUIINIT space.PickImages\n'
            '!define MUI_CUSTOMFUNCTION_UNGUIINIT un.space.PickImages\n'
            '!define MUI_FINISHPAGE_RUN_TEXT "Buka Space"\n'
            '!define MUI_WELCOMEPAGE_TITLE "Selamat datang di pemasangan Space"\n'
            '!define MUI_WELCOMEPAGE_TEXT "Pemasangan ini memasang Space ' + version + ' untuk akun Windows-mu, tanpa izin admin.$\\r$\\n$\\r$\\n'
            'Bila Space sedang terbuka, installer menutupnya dulu.$\\r$\\n$\\r$\\nTekan Berikutnya untuk melanjutkan."\n'
            '!insertmacro MUI_PAGE_WELCOME\n'
            '!define MUI_PAGE_HEADER_TEXT "Pilih lokasi pemasangan"\n'
            '!define MUI_PAGE_HEADER_SUBTEXT "Pilih folder untuk memasang Space."\n'
            '!define MUI_DIRECTORYPAGE_TEXT_TOP "Space akan dipasang di folder berikut. Untuk memasang di folder lain, tekan Cari."\n'
            '!define MUI_DIRECTORYPAGE_TEXT_DESTINATION "Folder Space"\n'
            '!insertmacro MUI_PAGE_DIRECTORY\n'
            '!define MUI_PAGE_HEADER_TEXT "Memasang"\n'
            '!define MUI_PAGE_HEADER_SUBTEXT "Tunggu sebentar, Space sedang dipasang."\n'
            '!define MUI_INSTFILESPAGE_FINISHHEADER_TEXT "Selesai"\n'
            '!define MUI_INSTFILESPAGE_FINISHHEADER_SUBTEXT "Space sudah terpasang."\n'
            '!insertmacro MUI_PAGE_INSTFILES\n'
            '!define MUI_FINISHPAGE_TITLE "Space sudah terpasang"\n'
            '!define MUI_FINISHPAGE_TEXT "Space sudah terpasang di komputer ini.$\\r$\\n$\\r$\\nTekan Selesai untuk menutup pemasangan."\n'
            '!define MUI_FINISHPAGE_BUTTON "&Selesai"\n'
            '!insertmacro MUI_PAGE_FINISH\n')


UNPAGES = ('!define MUI_PAGE_HEADER_TEXT "Copot Space"\n'
           '!define MUI_PAGE_HEADER_SUBTEXT "Hapus Space dari komputer ini."\n'
           '!define MUI_UNCONFIRMPAGE_TEXT_TOP "Space akan dicopot dari folder berikut. Akun, preferensi, dan draf di perangkat ini tetap disimpan."\n'
           '!define MUI_UNCONFIRMPAGE_TEXT_LOCATION "Folder Space:"\n'
           '!insertmacro MUI_UNPAGE_CONFIRM\n'
           '!define MUI_PAGE_HEADER_TEXT "Mencopot"\n'
           '!define MUI_PAGE_HEADER_SUBTEXT "Tunggu sebentar, Space sedang dicopot."\n'
           '!define MUI_INSTFILESPAGE_FINISHHEADER_TEXT "Selesai"\n'
           '!define MUI_INSTFILESPAGE_FINISHHEADER_SUBTEXT "Space sudah dicopot."\n'
           '!insertmacro MUI_UNPAGE_INSTFILES\n')

LANGUAGE = ('!insertmacro MUI_LANGUAGE "Indonesian"\n'
            'LangString MYGO_DESKTOP_SHORTCUT ${LANG_INDONESIAN} "Buat pintasan di desktop"\n')


def app_version():
    return json.loads((ROOT / 'app' / 'mygo.json').read_text(encoding='utf-8'))['version']


def patch_installer(text, version=None):
    if MARKER in text:
        raise ValueError('Space cleanup is already present; refusing a second rewrite')
    if (not text.startswith('Unicode true\n') or text.count(ANCHOR) != 1 or
            text.count(INSTALL_ANCHOR) != 1 or text.count(CLOSE_ANCHOR) != 2 or
            'Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\id.himasif.space' not in text or
            'CreateShortCut "$SMPROGRAMS\\Space.lnk" "$INSTDIR\\Space.exe"' not in text):
        raise ValueError('unexpected Space installer template; review the SDK installer before releasing')
    for scheme in SCHEMES:
        if scheme not in text:
            raise ValueError('the installer does not register ' + scheme + '; check urlSchemes in app/mygo.json')
    for anchor in (PAGES_ANCHOR, UNPAGES_ANCHOR, LANGUAGE_ANCHOR, BRANDING_ANCHOR):
        if text.count(anchor) != 1:
            raise ValueError('unexpected pages in the Space installer template; review the SDK installer before releasing')
    if 'MUI_PAGE_WELCOME' in text or '.onGUIInit' in text or 'MUI_CUSTOMFUNCTION_' in text:
        raise ValueError('the Space installer template has its own welcome page or GUI init; review the SDK installer before releasing')
    for scale in SCALES:
        for name in ('sisi', 'kepala'):
            if not (IMAGES / ('%s-%d.bmp' % (name, scale))).is_file():
                raise ValueError('missing installer image %s-%d.bmp; run scripts/release/installer/buat_gambar.mjs' % (name, scale))
    for english, indonesian in MESSAGES:
        if text.count(english) != 2:
            raise ValueError('unexpected CloseApp messages in the Space installer template; review the SDK installer before releasing')
        text = text.replace(english, indonesian)
    version = version or app_version()
    text = text.replace(INSTALL_ANCHOR, INSTALL_ANCHOR.replace('  Push', INSTALLER_ACTIVE + '  Push'), 1)
    text = text.replace(ANCHOR, ANCHOR.replace('  Push', INSTALLER_ACTIVE + '  Push')
                        + f'  RMDir /r "{UPDATES}"\n  ClearErrors\n' + CLEANUP, 1)
    text = text.replace(CLOSE_ANCHOR, '  close:\n' + DISCARD_READY + '  nsExec::Exec ')
    text = text.replace(BRANDING_ANCHOR, 'BrandingText "Space ' + version + '"\n', 1)
    text = text.replace(PAGES_ANCHOR, pages(version), 1)
    text = text.replace(UNPAGES_ANCHOR, UNPAGES, 1)
    text = text.replace(LANGUAGE_ANCHOR, LANGUAGE + image_pick('space.PickImages', False) + image_pick('un.space.PickImages', True), 1)
    return 'Target amd64-unicode\n' + text


def main():
    compiler = os.environ.get('SPACE_NSIS_COMPILER')
    if not compiler or not Path(compiler).is_absolute():
        raise ValueError('SPACE_NSIS_COMPILER must name the real NSIS compiler')
    scripts = [Path(arg) for arg in sys.argv[1:] if arg.endswith('.nsi')]
    if len(scripts) != 1:
        raise ValueError('expected exactly one Space NSIS script')
    script = scripts[0]
    patched = patch_installer(script.read_text(encoding='utf-8-sig'))
    script.write_text(patched, encoding='utf-8-sig')
    # Preserve the actual compiler input alongside verification logs.
    evidence = os.environ.get('SPACE_NSIS_EVIDENCE')
    if evidence:
        Path(evidence).write_text(patched, encoding='utf-8')
    os.execv(compiler, [compiler, *sys.argv[1:]])


if __name__ == '__main__':
    try:
        main()
    except (ValueError, OSError) as error:
        print('Space installer: ' + str(error), file=sys.stderr)
        sys.exit(1)
