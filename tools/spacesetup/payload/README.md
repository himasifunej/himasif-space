# Muatan installer C

`scripts/release/build_release.py` menaruh dua berkas di sini sebelum
membangun `tools/spacesetup`, lalu keduanya ikut tertanam di exe:

- `space-setup.exe`: installer NSIS (opsi A) versi yang sama, yang
  dijalankan diam-diam dengan `/S /D=…`;
- `payload.json`: versi, SHA-256 dan ukurannya, serta berkas yang ditulis
  NSIS ke folder Space beserta ukurannya, untuk progres.

Keduanya hasil build dan tidak di-commit (`.gitignore`). Tanpa keduanya,
exe tetap terbangun dan jendelanya bilang "Installer ini rusak".
