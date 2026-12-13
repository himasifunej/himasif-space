import re
import struct
import unittest
import windows_installer as installer


class SpaceInstallerGuards(unittest.TestCase):
    def fixture(self):
        return ('Unicode true\nManifestDPIAware true\nRequestExecutionLevel user\n' + installer.BRANDING_ANCHOR +
                '!include "MUI2.nsh"\n' + installer.PAGES_ANCHOR + installer.UNPAGES_ANCHOR + installer.LANGUAGE_ANCHOR +
                'CreateShortCut "$SMPROGRAMS\\Space.lnk" "$INSTDIR\\Space.exe"\n'
                'WriteRegStr HKCU "Software\\Microsoft\\Windows\\CurrentVersion\\Uninstall\\id.himasif.space" "DisplayName" "Space"\n'
                'WriteRegStr HKCU "Software\\Classes\\himasif-space\\shell\\open\\command" "" "$INSTDIR\\Space.exe"\n'
                'WriteRegStr HKCU "Software\\Classes\\space\\shell\\open\\command" "" "$INSTDIR\\Space.exe"\n'
                + installer.ANCHOR + '  RMDir /r "$INSTDIR"\nSectionEnd\n')

    def patched(self):
        return installer.patch_installer(self.fixture(), version='1.2.3')

    def test_cleanup_precedes_removal_and_checks_current_owner(self):
        patched = self.patched()
        self.assertTrue(patched.startswith('Target amd64-unicode\n'))
        self.assertLess(patched.index(installer.MARKER), patched.index('RMDir /r'))
        self.assertIn('StrCmp $0', patched)
        self.assertIn('space_keep_startup', patched)
        self.assertIn('space_keep_notifier', patched)
        self.assertNotIn('himasif-space\\device', patched)

    def test_pages_are_indonesian_with_welcome_and_open_space(self):
        patched = self.patched()
        self.assertIn('!insertmacro MUI_LANGUAGE "Indonesian"\n', patched)
        self.assertNotIn('"English"', patched)
        self.assertIn('${LANG_INDONESIAN} "Buat pintasan di desktop"', patched)
        order = [patched.index(m) for m in ('MUI_PAGE_WELCOME', 'MUI_PAGE_DIRECTORY', 'MUI_PAGE_INSTFILES',
                                            'MUI_PAGE_FINISH', 'MUI_UNPAGE_CONFIRM', 'MUI_UNPAGE_INSTFILES',
                                            'MUI_LANGUAGE')]
        self.assertEqual(order, sorted(order))
        self.assertIn('!define MUI_FINISHPAGE_RUN_TEXT "Buka Space"', patched)
        self.assertIn('BrandingText "Space 1.2.3"', patched)
        self.assertIn('Space 1.2.3 untuk akun Windows-mu', patched)
        # Per-user install stays as the SDK writes it.
        self.assertIn('RequestExecutionLevel user\n', patched)
        self.assertNotIn('HKLM', patched)

    def test_images_are_picked_only_while_the_window_opens(self):
        patched = self.patched()
        # A silent install (/S, the updater) calls no .onGUIInit, so the
        # images and their System calls must stay inside these functions.
        for name in ('space.PickImages', 'un.space.PickImages'):
            self.assertIn('Function ' + name + '\n', patched)
        self.assertIn('!define MUI_CUSTOMFUNCTION_GUIINIT space.PickImages', patched)
        self.assertIn('!define MUI_CUSTOMFUNCTION_UNGUIINIT un.space.PickImages', patched)
        outside = re.sub(r'Function (un\.)?space\.PickImages\n.*?FunctionEnd\n', '', patched, flags=re.S)
        self.assertNotIn('System::Call', outside)
        self.assertNotIn('modern-wizard.bmp', outside)
        un = re.search(r'Function un\.space\.PickImages\n.*?FunctionEnd\n', patched, re.S).group(0)
        self.assertNotIn('sisi-', un)  # the uninstaller has no welcome or finish page

    def test_images_exist_at_every_scale_in_their_control_sizes(self):
        sizes = {'sisi': (164, 314), 'kepala': (150, 57)}
        for name, (w, h) in sizes.items():
            for scale in installer.SCALES:
                data = (installer.IMAGES / ('%s-%d.bmp' % (name, scale))).read_bytes()
                self.assertEqual(data[:2], b'BM')
                width, height = struct.unpack('<ii', data[18:26])
                bits = struct.unpack('<H', data[28:30])[0]
                self.assertEqual((width, height, bits), (round(w * scale / 100), round(h * scale / 100), 24), name)

    def test_unknown_app_template_is_refused(self):
        for text in [self.fixture().replace('id.himasif.space', 'another.app'),
                     self.fixture().replace('Space.exe', 'Other.exe'),
                     self.fixture().replace(installer.ANCHOR, ''),
                     self.fixture().replace('Classes\\space\\', 'Classes\\other\\'),
                     self.fixture().replace(installer.PAGES_ANCHOR, '!insertmacro MUI_PAGE_INSTFILES\n'),
                     self.fixture().replace(installer.LANGUAGE_ANCHOR, '!insertmacro MUI_LANGUAGE "German"\n'),
                     self.fixture().replace(installer.BRANDING_ANCHOR, ''),
                     self.fixture() + 'Function .onGUIInit\nFunctionEnd\n']:
            with self.assertRaises(ValueError):
                installer.patch_installer(text, version='1.2.3')

    def test_repeated_injection_is_refused(self):
        with self.assertRaises(ValueError):
            installer.patch_installer(self.patched(), version='1.2.3')

    def test_version_comes_from_mygo_json(self):
        self.assertRegex(installer.app_version(), r'^\d+\.\d+\.\d+')


if __name__ == '__main__':
    unittest.main()
