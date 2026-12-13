# Model branch

Repo ini hanya punya dua branch tetap:

| Branch | Isi | Dipasang di |
|---|---|---|
| `main` | Yang sedang live (stabil). Hanya berubah lewat rilis dari `dev` atau hotfix. | space.himasif.id + kanal update desktop `stable` |
| `dev` | Pengembangan umum; semua pekerjaan masuk ke sini dulu. | Pratinjau spacedev.himasif.id |

## Branch fitur

- Perubahan kecil boleh langsung lewat PR ke `dev`.
- Fitur besar dapat branch sendiri dari `dev`: `feat/…`, `fix/…`, `design/…`, `docs/…`, `chore/…`. Buka PR (draft) ke `dev`, bukan ke `main`.
- Setelah digabung ke `dev`, hapus branch-nya (GitHub: "Delete branch").
- Hotfix untuk yang live: branch dari `main` (`fix/<versi>-…`), gabung ke `dev` dulu dan uji di pratinjau, lalu ikut rilis berikutnya ke `main`. Kalau mendesak, PR langsung ke `main`, lalu `main` digabung balik ke `dev`.

## Alur rilis dev → main

1. `dev` hijau: `make check`, `make test-db`, CI lulus, dicoba di spacedev.himasif.id.
2. Naikkan versi di `dev` (`app/mygo.json`, `app/main.go`, `CHANGELOG.md` "Belum dirilis" → bagian versi, `internal/changelog/changelog.json`).
3. PR `dev` → `main` berjudul "Rilis X.Y.Z"; maintainer menggabungkannya setelah CI hijau.
4. Maintainer membangun, memasang ke stabil (backup dulu, rilis sebelumnya disimpan untuk rollback) dan menerbitkan update desktop. Lihat `docs/operations/`.
5. Bila ada perbaikan langsung di `main`, gabungkan `main` balik ke `dev`.

## Branch yang diarsipkan

Branch lama yang belum pernah digabung tidak dihapus begitu saja: ujungnya disimpan sebagai tag `archive/<nama-branch>`, lalu branch-nya dihapus. Daftar arsip:

```sh
git fetch origin --tags
git tag -l 'archive/*'
```

Memulihkan satu branch (contoh `design/darurat-sheets`), satu perintah:

```sh
git push origin refs/tags/archive/design/darurat-sheets:refs/heads/design/darurat-sheets
```

Atau secara lokal saja: `git switch -c design/darurat-sheets archive/design/darurat-sheets`.
