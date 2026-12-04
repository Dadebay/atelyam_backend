# Atelýam backend

- `app/`, `mobile/`, `notifications/`, `manage.py`: mevcut Django mobil API.
- `backend-go/`: yeni Go admin ve SMS API.
- `../admin/`: React yönetim paneli; kendi üst düzey klasöründedir.
- `db/migrations/`: mevcut verileri koruyan ek SQL migration dosyaları.
- `media/`: yerel ürün görselleri; Git ve Docker imajı dışında tutulur.
- `deploy/`: sunucu bağlantısı, dağıtım paketleme ve doğrulama araçları.

Eski yedekler ve ilk kurulum yardımcıları `../.local/archive/` altındadır.

Çalıştırma komutlarını **üst klasörde** uygulayın:

```sh
docker compose up -d db api admin web
docker compose down
```

Ayrıntılar: [NEW_STACK.md](NEW_STACK.md), [db/README.md](db/README.md).
