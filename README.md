# Jentera Desktop

Aplikasi Jentera untuk komputer, dibuat dengan Go dan [Wails](https://v3.wails.io/) v3. Windows didahulukan, Linux sudah bisa dipakai, dan macOS menyusul.

- **Workspace Lokal** langsung terbuka tanpa login dan tanpa server Jentera. Datanya hanya ada di komputer ini.
- **Beberapa workspace** untuk Jentera kantor atau server Jentera milik sendiri. Tiap workspace punya login dan data sendiri. Pindahnya lewat pemilih di kiri bawah.
- **Komputer ini**: pilih workspace mana yang boleh membuka terminal di komputer ini, lihat sesinya, ambil alih, atau hentikan. Awalnya semua mati.
- **Profil AI**: pilih login Codex dan Claude Code mana yang boleh dipakai tiap workspace di komputer ini, urutannya, dan mana yang harus ditanyakan dulu.
- **Folder project**: tempat AI menaruh pekerjaannya di komputer ini, satu folder per project. Bawaannya `projects` di folder akunmu. Pilih saat mengizinkan workspace, atau nanti di Pengaturan. Folder lama tidak ikut dipindah, dan AI tetap bisa membuka folder lain milik akunmu.
- **Editor di komputer ini**: file di server bisa dibuka di VS Code atau editor lain. Setiap kali kamu menyimpan di sana, file di server ikut berubah.
- **Tray dan notifikasi**: aplikasi tetap jalan saat jendela ditutup, dan memberi tahu saat AI minta izin, bertanya, selesai bekerja, atau gagal. Keduanya bisa dimatikan sendiri-sendiri di **Pengaturan aplikasi**. Untuk workspace server, kabar selesai butuh Jentera versi terbaru di server itu.

## Memasang di Windows

1. Jalankan `Jentera-<versi>-setup.exe`. Windows 10 atau 11, 64-bit. Pemasangan butuh hak administrator.
2. Pemasang belum ditandatangani, jadi SmartScreen bisa muncul. Klik **More info**, lalu **Run anyway**.
3. Buka **Jentera** dari menu Start.

Aplikasi dipasang di `C:\Program Files\Jentera`, supaya AI yang memakai akunmu tidak bisa mengganti programnya. Buka aplikasinya secara biasa, bukan sebagai Administrator, karena izin "Komputer ini" sengaja menolak itu.

Menghapus aplikasi tidak menghapus datamu. Untuk menghapusnya juga, hapus folder `%LOCALAPPDATA%\Jentera` dan entri `Jentera` di Credential Manager.

## Memasang di Linux

Butuh Ubuntu 24.04, Debian 13, atau yang lebih baru, 64-bit.

```bash
sudo apt install ./jentera_<versi>_amd64.deb
```

Paketnya dipasang di `/opt/jentera`, yang hanya bisa diubah root. Yang perlu diketahui:

- **Hak administrator.** AI memintanya dengan `jentera-admin COMMAND`. Popup persetujuannya milik desktop (GNOME, KDE, dan lainnya lewat polkit), dan password hanya diketik di sana. Tanpa popup, command ditolak.
- **Sudo dan Docker.** Kalau akunmu bisa `sudo` tanpa password atau bisa memakai Docker, AI tidak perlu popup itu. Aplikasi memperingatkannya sebelum kamu menekan **Izinkan**.
- **Penyimpanan aman.** Login dan kunci disimpan lewat Secret Service, misalnya GNOME Keyring atau KWallet.
- **Tray.** GNOME tanpa ekstensi AppIndicator tidak menampilkan ikon tray. Buka Jentera lagi dari menu aplikasi untuk memunculkan jendelanya.
- **AppArmor.** Paketnya memasang profil `/etc/apparmor.d/jentera`, karena Ubuntu melarang sandbox WebKitGTK untuk program tanpa profil.

Menghapus aplikasi dengan `sudo apt purge jentera` tidak menghapus datamu di `~/.local/share/jentera`.

## Menyambungkan aplikasi AI

Setiap workspace punya halaman **Koneksi** dengan command untuk menyambungkan Claude Code, Codex, dan aplikasi AI lain. Untuk workspace server, aplikasi AI terhubung ke server itu. Untuk workspace Lokal, aplikasi AI di komputer ini menjalankan `Jentera.exe mcp`, atau `jentera mcp` di Linux:

```powershell
claude mcp add jentera-lokal -- "C:\Program Files\Jentera\Jentera.exe" mcp
codex mcp add jentera-lokal -- "C:\Program Files\Jentera\Jentera.exe" mcp
```

Program itu hanya meneruskan ke aplikasi Jentera yang sedang terbuka, jadi Jentera harus terbuka lebih dulu. Saat aplikasi AI pertama kali memakai tool, Jentera bertanya server, folder, dan kemampuan apa yang boleh dipakai.

## Menghubungkan GitHub

Di halaman **Koneksi**, tekan **Hubungkan GitHub**. Halaman GitHub terbuka di browser komputer ini, tempat kamu sudah login ke GitHub. Di sana tekan **Create GitHub App**, pilih repo, lalu tekan **Install**. Git di semua terminal dan agent workspace itu lalu langsung login.

Untuk workspace server, GitHub mengembalikan browser ke alamat server itu. Untuk workspace Lokal, ke aplikasi ini, jadi biarkan Jentera terbuka sampai selesai. Kunci app-nya disimpan terenkripsi di Jentera workspace itu.

## Profil AI

Halaman **Komputer ini** punya bagian **Profil AI**:

- **Bawaan** adalah login Codex atau Claude Code yang sudah ada di komputer ini. Jentera hanya membacanya dan tidak pernah mengubahnya.
- **Tambah profil** membuat login terpisah, misalnya "Claude kantor". Login-nya lewat browser dengan program resminya, jadi Codex atau Claude Code harus sudah terpasang.
- Setiap profil dinyalakan sendiri untuk setiap workspace. Awalnya semua mati, termasuk Bawaan.
- **Catatan pemakaian** dibaca kamu dan AI. **Tanya dulu sebelum dipakai** membuat AI meminta izin setiap kali mau memakai profil itu.

Pengaturan ini berlaku untuk sesi AI yang dijalankan Jentera, dan bukan batas keamanan: AI yang boleh membuka terminal di komputer ini bisa menjalankan Codex atau Claude Code sendiri. Jentera di server harus versi terbaru; yang lebih lama tetap memakai Bawaan, dan aplikasi memberi tahu.

## Mengedit file server di komputer ini

Di halaman **File**, buka menu sebuah file lalu pilih **Buka di VS Code**. File sebuah skill dibuka dengan cara yang sama dari halaman **Skill**. Nama tombolnya mengikuti editor yang ditemukan: VS Code, Cursor, VSCodium, Zed, Sublime Text, Notepad++, Notepad, atau editor bawaan Linux. Editor lain bisa dipilih di **Pengaturan aplikasi**.

- **Simpan seperti biasa** di editor. Aplikasi mengirimnya ke server dalam sekitar satu detik, dengan pemilik, izin, encoding, dan akhiran baris yang tetap sama.
- **Kalau file berubah di server** sejak dibuka, misalnya oleh AI, aplikasi tidak menimpanya. Kamu memilih versimu atau versi server.
- **Kalau koneksi putus**, aplikasi mencoba lagi sendiri. Perubahan yang belum terkirim disimpan dan dikirim saat aplikasi dibuka lagi.
- **Klik Selesai** setelah selesai. Salinan file di komputer ini lalu dihapus, begitu juga saat aplikasi keluar. Editor bisa menyimpan salinannya sendiri, misalnya riwayat lokal VS Code, dan itu tidak ikut terhapus.
- Hanya untuk file teks sampai 2 MB. File yang tidak boleh diubah user Jentera di server, misalnya milik root, tidak bisa disimpan dengan cara ini.

File tidak pernah dibuka dengan program bawaan sistem untuk jenis itu, karena untuk script itu berarti menjalankannya.

## Tempat data

| Data | Tempat |
|---|---|
| Daftar workspace dan pengaturan | `workspace.json` |
| Workspace Lokal (server, sesi, audit) | `lokal/jentera.db`, SQLite |
| Workspace yang mengenal komputer ini, dan daftar profil AI | `komputer/pc.json` |
| Login profil AI tambahan, ditulis oleh Codex dan Claude Code | `.jentera/ai/<ID profil>` di folder home |
| Salinan file server yang sedang dibuka di editor | `edit/<ID workspace>` |
| Pintu untuk aplikasi AI di komputer ini, selama aplikasi terbuka | `mcp.sock` |
| Catatan aplikasi | `jentera.log` |
| Login, kunci komputer, dan kunci workspace Lokal | Credential Manager (Windows), Keychain (macOS), Secret Service (Linux) |

Foldernya `%LOCALAPPDATA%\Jentera` di Windows, `~/.local/share/jentera` di Linux, dan `~/Library/Application Support/Jentera` di macOS. `JENTERA_DATA` menggantinya.

SSH key server di workspace Lokal tersimpan di `jentera.db`, dienkripsi dengan kunci dari penyimpanan aman sistem.

## Susunan kode

| Folder | Isi |
|---|---|
| `main.go`, `desktop.go`, `parts.go` | Jendela, tray, notifikasi, dan penyambung semua bagian |
| `shell/` | Isi aplikasi di luar workspace: pemilih workspace, "Komputer ini", pengaturan, pembaruan |
| `gateway/` | Satu alamat lokal per workspace. Menyajikan tampilan web, menambahkan login, dan meneruskan ke server. `edit.go` mengurus file server yang dibuka di editor, `github.go` menghubungkan GitHub lewat browser |
| `editor/` | Mencari editor di komputer ini dan membuka file di sana |
| `stdio/` | Menyambungkan aplikasi AI di komputer ini ke workspace Lokal lewat MCP |
| `workspace/`, `secret/` | Daftar workspace dan penyimpanan rahasia |
| `ui/` | Tampilan bar, "Komputer ini", dan pengaturan (Svelte). Teks statusnya di `ui/src/computer/texts.ts` |
| `frontend/` | Submodule [PUBLIC_Jentera_FE](https://github.com/Alphanusa/PUBLIC_Jentera_FE), dipakai apa adanya |
| `headless.go` | Aplikasi tanpa jendela, untuk tes layar |

Mesin workspace Lokal datang dari package `local` di [PUBLIC_Jentera_BE](https://github.com/Alphanusa/PUBLIC_Jentera_BE), dan kendali komputer dari package `windows/agent` di [PUBLIC_Jentera_Agent](https://github.com/Alphanusa/PUBLIC_Jentera_Agent). Kodenya tidak disalin ke sini.

## Mengembangkan

Butuh Go 1.27, Node.js 22, dan NSIS untuk pemasang Windows. Semua build bisa dari Linux. Paket Linux dibuat di Debian atau Ubuntu dengan `libgtk-4-dev` dan `libwebkitgtk-6.0-dev`.

```bash
git clone --recurse-submodules https://github.com/Alphanusa/PUBLIC_Jentera_Desktop
VERSION=1.0.0 scripts/build windows   # dist/Jentera-1.0.0-setup.exe
VERSION=1.0.0 scripts/build linux     # dist/jentera_1.0.0_amd64.deb
scripts/build macos
```

```bash
scripts/build prepare                 # sekali, sebelum go test
go test -race ./...

# Tes layar dengan backend sungguhan. Yang pertama dijalankan di repo backend.
PUBLIC_URL=http://localhost:8080 make mock
npm --prefix ui run e2e
```

Jalankan tes layar dengan akun biasa di Linux yang boleh memakai Docker. "Komputer ini" menolak akun root, dan tes editor memakai server tiruan dari `make mock`.

## Vibe Code Starter Pack

Folder `.claude/` siap pakai untuk Claude Code. Isinya membuat Claude:

- menjawab singkat dan langsung ke inti (**caveman**),
- menulis kode sesedikit mungkin dan memakai ulang yang sudah ada (**ponytail**),
- menyusun jawaban yang gampang ditindaklanjuti (**i-have-adhd**),
- memakai peta repo sebelum menjelajah kode (**graphify**),
- tidak membaca file yang sama dua kali (**read-once**).

Semua skill dan script sudah ditanam di repo ini. Tidak perlu install plugin. Ketiga skill pertama otomatis aktif di setiap sesi, dan Claude selalu menjawab dalam Bahasa Indonesia.

### Isi

| Path | Isi |
|---|---|
| `.claude/skills/` | 24 skill: caveman (+15 turunannya), ponytail (+5), i-have-adhd, graphify |
| `.claude/agents/` | 3 subagent cavecrew dari caveman |
| `.claude/hooks/` | Hook milik starter pack: `session-start.sh`, `read-once-guard.sh` |
| `.claude/caveman-hooks/`, `.claude/ponytail-hooks/`, `.claude/read-once-hooks/` | Hook bawaan tiap skill |
| `.claude/settings.json` | Pendaftaran semua hook + setting default |
| `.claude/licenses/` | Lisensi tiap sumber |
| `CLAUDE.md` | Aturan cadangan kalau hook gagal |
| `scripts/sync-skills`, `scripts/sources.txt` | Update skill dari repo aslinya |
| `SOURCES.md` | Versi tiap sumber yang sedang ditanam |

### Syarat di laptop

| Program | Dipakai untuk | Kalau tidak ada |
|---|---|---|
| Git (Windows: Git for Windows, sudah termasuk Git Bash) | Semua hook bash | Hook tidak jalan |
| Node.js | Hook bawaan caveman dan ponytail | Tetap aktif lewat `session-start.sh`, tapi tanpa fitur ganti mode dan statusline |
| jq | read-once | Penahan baca ulang mati diam-diam |
| Python 3.10+ dan pipx | graphify | Peta repo tidak tersedia |

### Pasang sekali per laptop

```bash
# graphify (versi harus sama dengan SOURCES.md)
pipx install graphifyy==0.9.90

# jq
brew install jq            # macOS (macOS 15 ke atas sudah punya)
winget install jqlang.jq   # Windows
sudo apt install jq        # Ubuntu/Debian
```

Belum punya pipx? macOS: `brew install pipx`. Ubuntu: `sudo apt install pipx`. Windows: `python -m pip install --user pipx` lalu `python -m pipx ensurepath`.

### Pasang ke project

**Project baru:** buat repo dari starter pack ini. Di GitHub, buka repo ini lalu klik **Use this template**. Kalau tombolnya belum ada, owner repo bisa menyalakannya di Settings → General → Template repository.

**Project yang sudah ada:** salin ke root project:

1. Folder `.claude/` dan `scripts/`, plus file `SOURCES.md`.
2. Isi `CLAUDE.md`. Kalau project sudah punya CLAUDE.md, tempel di bagian paling atas.
3. Isi `.gitignore`.

Kalau project sudah punya `.claude/settings.json`, gabungkan isinya. Jangan ditimpa.

Buka Claude Code di project itu, lalu setujui saat diminta mempercayai folder. Ketik `/hooks` untuk memastikan hook sudah terdaftar.

### Pemakaian sehari-hari

| Ketik | Hasil |
|---|---|
| `/caveman`, `/ultracave` | Mode singkat, atau mode paling singkat |
| `stop caveman` | Matikan caveman di sesi ini |
| `/ponytail lite`, `/ponytail full`, `/ponytail ultra` | Ganti tingkat "malas nulis kode" |
| `stop ponytail` | Matikan ponytail di sesi ini |
| `stop adhd mode` | Matikan i-have-adhd di sesi ini |
| `/caveman-commit` | Pesan commit singkat |
| `/caveman-review` | Review perubahan, satu baris per temuan |
| `/ponytail-review` | Review perubahan: logika, keamanan, test, dan baris yang tidak perlu |
| `/ponytail-audit` | Audit seluruh repo: bug, celah keamanan, kode tanpa test, bagian yang bisa dihapus |
| `/ponytail-debt` | Daftar jalan pintas (`shortcut:`) yang sengaja ditunda |
| `/caveman-stats` | Pemakaian token di sesi ini |
| `/graphify .` | Bangun peta repo |

Di sesi baru setelah `stop ...`, skill otomatis aktif lagi.

### graphify

Paling terasa manfaatnya di repo besar (sekitar 100 file atau lebih) yang dikerjakan berkali-kali. Di project kecil boleh dilewati.

1. Di Claude Code, ketik `/graphify .` sekali. Kode dipetakan lokal tanpa biaya token. Dokumen, PDF, dan gambar dibaca lewat Claude, jadi makan token.
2. Supaya peta ikut diperbarui tiap commit, jalankan `graphify hook install` di terminal, sekali per clone. Perintah ini juga menambah satu baris di `.gitattributes`, dan baris itu boleh ikut di-commit.
3. Mulai sesi berikutnya, Claude otomatis mendapat ringkasan peta. Claude juga diingatkan memakai `graphify query` sebelum grep atau membaca file.

Folder `graphify-out/` tidak di-commit. Tiap laptop membangun petanya sendiri, jadi tidak ada konflik merge. Lihat komentar di `.gitignore` kalau repo kalian banyak dokumen.

### Cara kerja

| Kapan | Hook | Fungsi |
|---|---|---|
| Sesi mulai, resume, `/clear`, dan setelah compact | `hooks/session-start.sh` | Bahasa Indonesia, i-have-adhd, aturan gabungan, ringkasan graphify. Tanpa Node, ikut menyuntik caveman dan ponytail |
| | `caveman-hooks/caveman-activate.js` | Menyuntik skill caveman |
| | `ponytail-hooks/ponytail-activate.js` | Menyuntik skill ponytail level full. Peta bawaannya dimatikan (`PONYTAIL_MAP=0`) karena sudah ada graphify |
| Subagent mulai | hook subagent caveman dan ponytail | Subagent ikut aturan yang sama |
| Setiap prompt | mode tracker caveman dan ponytail | Mencatat ganti mode seperti `/ultracave` atau `stop caveman` |
| Sebelum Read | `hooks/read-once-guard.sh` | Menolak baca ulang file yang belum berubah. Kalau file berubah, Claude hanya diberi diff-nya. Catatan baca dipisah per subagent |
| Sebelum Read, Glob, Grep, Bash | `graphify hook-guard` | Mengingatkan Claude memakai peta, kalau peta ada |
| Setelah compact | `read-once-hooks/compact.sh` | Mengosongkan catatan baca, karena isi file sudah hilang dari context |
| Sesi selesai | `caveman-stats.js --record` | Mencatat statistik token |

### Update skill

1. Ubah versi di `scripts/sources.txt`. Pakai tag, branch, atau commit SHA.
2. Jalankan `bash scripts/sync-skills`. Hanya butuh bash dan git.
3. Kalau versi graphify berubah, script otomatis menyamakan baris `pipx install` di README ini. Minta tim menjalankan `pipx install --force graphifyy==<versi baru>`.
4. Cek perubahan dengan `git diff`, lalu commit.

Script hanya menghapus dan menulis ulang path yang tercatat di `.claude/.vendored`, jadi file milik project sendiri di `.claude/` aman.

### Catatan

- **Statusline:** di sesi pertama, caveman dan ponytail masing-masing menawarkan badge statusline. Claude Code hanya bisa memakai satu statusline, jadi pilih salah satu atau tolak dua-duanya. Tawarannya tidak diulang.
- **Yang sengaja tidak ditanam:** skill caveman untuk Caveman Cloud (`caveman-setup`, `caveman-discover`, `caveman-learn`, `caveman-manage`, `caveman-optimize`, `caveman-evidence-review`). Semuanya butuh layanan berbayar, dan `caveman-setup` mengalihkan request LLM repo ke gateway mereka. Hook always-on bawaan i-have-adhd juga tidak dipakai, karena perannya sudah diambil `session-start.sh`.
- **Sesi headless** (`claude -p`, Agent SDK): caveman sengaja tidak aktif di sesi ini, sesuai aturan bawaannya.
- **Lisensi:** caveman dan graphify memakai Apache-2.0. ponytail, i-have-adhd, dan read-once memakai MIT. Teks lengkapnya ada di `.claude/licenses/`, rinciannya di `SOURCES.md`.
