# Mekari E-Sign Windows Installer (SQLite-only)

Dokumentasi untuk mem-build dan menginstall Mekari E-Sign Service di Windows.

## 📦 Apa yang Termasuk dalam Bundle

- **Mekari E-Sign Service** - Layanan utama untuk integrasi e-sign
- **SQLite (embedded)** - Database + cache + mapping dokumen + lock, langsung di dalam executable
- **Auto-Update** - Update otomatis dari GitHub Releases

Tidak ada PostgreSQL, Redis, atau NSSM yang perlu diinstall/dijalankan sebagai Windows Service.

## 🔧 Build Prerequisites

1. **Go 1.24+** - https://go.dev/dl/
2. **PowerShell 5.1+** - Sudah terinstall di Windows 10+
3. **Inno Setup 6** (opsional, untuk build installer) - https://jrsoftware.org/isinfo.php

Tidak ada download dependensi eksternal saat build — semua driver sudah ada di `go.mod`.

## 🚀 Cara Build

### Option 1: Menggunakan PowerShell Script (Recommended)

```powershell
# Clone repository
git clone https://github.com/muhammadsuryono/mekari-esign-go.git
cd mekari-esign-go

# Build dengan default settings
.\build-windows.ps1

# Atau dengan custom version dan GitHub config
.\build-windows.ps1 -Version "1.2.1" -GitHubOwner "muhammadsuryono" -GitHubRepo "mekari-esign-go"

# Build tanpa Inno Setup (hanya exe + ZIP)
.\build-windows.ps1 -SkipInstaller

# Clean build
.\build-windows.ps1 -Clean
```

### Option 2: Menggunakan Makefile (Cross-platform)

```bash
make build-windows VERSION=1.0.0
make release-windows VERSION=1.0.0
```

## 📁 Output Files

```
dist/
├── MekariEsignSetup-1.0.0.exe      # Full installer
├── mekari-esign-windows-amd64.zip  # Portable package
├── mekari-esign-windows-amd64.zip.sha256  # Checksum
└── RELEASE_NOTES.md                # Template release notes
```

## 💾 Instalasi

1. Jalankan `MekariEsignSetup-x.x.x.exe` sebagai **Administrator**
2. Ikuti wizard instalasi (hanya perlu port HTTP)
3. Selesai! Service akan otomatis berjalan dan membuat `data\mekari_esign.db`

File SQLite (`data\mekari_esign.db`, `data\mekari_esign.db-wal`, `data\mekari_esign.db-shm`) dibuat otomatis saat service pertama kali start. **Backup file ini secara berkala** karena berisi OAuth token, mapping dokumen, dan riwayat `api_logs`.

### Manual Installation

```cmd
# Extract ZIP
# Edit config.yml sesuai kebutuhan

# Install sebagai Windows Service
mekari-esign.exe -install
```

## 🔄 Auto-Update

Installer akan membuat scheduled task yang mengecek update setiap hari jam 3:00 pagi.

### Manual Update Check
```cmd
mekari-esign.exe -update
```

### Disable Auto-Update
```cmd
schtasks /delete /tn "MekariEsignUpdater" /f
```

## 📋 Command Line Options

```
mekari-esign.exe [options]

Options:
  -install    Install Windows service
  -uninstall  Uninstall Windows service
  -start      Start service
  -stop       Stop service
  -debug      Jalankan dalam console/debug mode
  -update     Check dan apply updates dari GitHub
  -version    Tampilkan versi
  -service    Nama Windows service (default: MekariEsign, untuk multi-instance)
```

### Multiple Instance (Folder & Nama Service Berbeda)

Installer hanya mendaftarkan service default `MekariEsign`. Untuk instance tambahan, extract ZIP portable ke folder terpisah (masing-masing punya `config.yml` dan `data\mekari_esign.db` sendiri), lalu install dengan `-service <Nama>`:

```cmd
"C:\Apps\MekariEsignCabang2\mekari-esign.exe" -install -service MekariEsignCabang2
"C:\Apps\MekariEsignCabang2\mekari-esign.exe" -stop -service MekariEsignCabang2
"C:\Apps\MekariEsignCabang2\mekari-esign.exe" -uninstall -service MekariEsignCabang2
```

Nama service boleh berisi huruf, angka, `_`, `.`, `-` (maks. 80 karakter). Jika ingin auto-update untuk instance tersebut:

```cmd
schtasks /create /tn "MekariEsignUpdater_MekariEsignCabang2" /tr "\"C:\Apps\MekariEsignCabang2\mekari-esign.exe\" -update -service MekariEsignCabang2" /sc daily /st 03:00 /f
```

## 🗂️ Struktur Instalasi

```
C:\Program Files\MekariEsign\
├── mekari-esign.exe          # Main executable (SQLite embedded)
├── config.yml                # Konfigurasi
├── data\
│   └── mekari_esign.db       # SQLite database
├── documents\
│   ├── ready\
│   ├── progress\
│   └── finish\
└── logs\                     # Log files
```

## 🔌 Windows Services

| Service Name | Display Name | Description |
|--------------|--------------|-------------|
| MekariEsign | Mekari E-Sign Service | Main application (SQLite embedded) |

## 🛠️ Troubleshooting

### Service tidak mau start

```cmd
sc query MekariEsign
type "C:\Program Files\MekariEsign\logs\*.log"
cd "C:\Program Files\MekariEsign"
mekari-esign.exe -debug
```

### Database connection failed

Pastikan direktori `data\` bisa ditulis oleh akun `LocalSystem` (service berjalan sebagai Local System). File DB default ada di `data\mekari_esign.db`; bisa diubah lewat `database.path` di `config.yml`.

### Upgrade dari versi lama (PostgreSQL + Redis)

Versi ini **tidak membaca** data dari PostgreSQL/Redis lama. Sebelum install ulang:
1. Stop & uninstall service lama (`MekariEsign`, dan bila ada `MekariPostgres`/`MekariRedis`)
2. Install versi baru — database SQLite baru dibuat otomatis
3. Lakukan otorisasi OAuth ulang bila diperlukan; riwayat `api_logs` lama tidak ikut pindah

## 📝 Release Process

1. Update version di code
2. Commit dan push
3. Create tag:
   ```bash
   git tag v1.2.1
   git push origin v1.2.1
   ```
4. GitHub Actions akan otomatis build Windows executable, build installer, dan upload semua assets ke GitHub Release

## 🔐 Security Notes

- File SQLite berisi OAuth access/refresh token — batasi akses filesystem ke folder `data\`
- Pertimbangkan untuk menggunakan code signing certificate untuk production

## 📄 License

[Your License Here]
