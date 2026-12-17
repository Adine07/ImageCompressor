# ImageCompressor

Aplikasi GUI *cross-platform* (Linux & Windows) bertema gelap untuk mengompres gambar yang ukurannya melebihi batas (default **2 MB**) menjadi di bawah batas tersebut **tanpa menghapus metadata EXIF, lokasi GPS, maupun profil warna ICC**.

## Fitur

- **Cross-Platform GUI (PySide6)**: Tampilan minimalis *dark-themed*, berjalan di Linux dan Windows tanpa dependensi sistem tambahan.
- **Drag & Drop + Batch Folder**: Mendukung pemilihan banyak file sekaligus atau satu folder penuh beserta subfoldernya.
- **Smart Compression**:
  - Melewati (*skip*) otomatis foto yang ukurannya sudah di bawah batas target.
  - Menggunakan *binary search* kualitas JPEG/WebP terlebih dahulu sebelum melakukan *downscale* resolusi bertahap jika ukuran masih di atas batas.
- **Metadata Aman**: Menyalin penuh blok `exif` (termasuk `GPSLatitude`, `GPSLongitude`, tanggal, model kamera) dan menyesuaikan tag `Orientation` secara aman.

## Instalasi & Setup (`venv`)

Disarankan menggunakan **virtual environment (`venv`)** di Linux maupun Windows.

### Linux (Ubuntu / Linux Mint)

```bash
cd ~/Projects/ImageCompressor
python3 -m venv .venv
source .venv/bin/activate
pip install --upgrade pip
pip install -r requirements.txt
```

Jalankan aplikasi:
```bash
python app.py
```

### Windows (PowerShell / CMD)

```powershell
cd path\to\ImageCompressor
python -m venv .venv
.venv\Scripts\activate
pip install --upgrade pip
pip install -r requirements.txt
python app.py
```

### Build `.exe` Standalone untuk Windows (Opsional)

Ada dua cara mendapatkan `ImageCompressor.exe`:

1. **Otomatis via GitHub Actions (Recommended jika develop di Linux):**
   - Push repository ini ke GitHub (branch `main` atau `master`), atau jalankan manual lewat tab **Actions → Build Windows Executable → Run workflow**.
   - Setelah selesai, unduh file `.exe` pada bagian **Artifacts** (`ImageCompressor-Windows-exe`).

2. **Build Manual di Windows:**
   ```powershell
   pip install pyinstaller
   pyinstaller --noconsole --onefile --name ImageCompressor app.py
   ```
   File `ImageCompressor.exe` akan tersedia di folder `dist\`.
