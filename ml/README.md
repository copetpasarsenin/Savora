# SavePlate Offline ML Workspace

Folder ini digunakan untuk menyiapkan dataset, melatih model ringan (TF-IDF + Logistic Regression / content-based ranking), lalu mengekspor bobot JSON ke backend Go (`Savora/backend/`).

## Menambah Dataset Kaggle Opsional
Jika ingin menggabungkan CSV dari Kaggle (mis. *GoFood Resto Review* atau *Tokopedia Product Reviews*):
1. Taruh file `.csv` ke `Savora/ml/data/raw/kaggle/`.
2. Jalankan `.venv/bin/python prepare_dataset.py` — skrip otomatis membaca semua `.csv` di folder tersebut.
