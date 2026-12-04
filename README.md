# Atelýam çalışma alanı

Projeler üç ana klasörde toplanır:

| Klasör | İçerik |
| --- | --- |
| [`mobile/`](mobile/README.md) | Müşteri ve işletme uygulaması (`app/`) ile Android SMS uygulaması (`sms/`); iki ayrı Git deposu |
| [`admin/`](admin/README.md) | React + TypeScript yönetim paneli |
| [`backend/`](backend/README.md) | Django mobil API, Go admin/SMS API, migration dosyaları ve dağıtım araçları (`deploy/`) |

Bu Git deposu admin, backend ve çalışma alanı belgelerini içerir. Mobil depoların
geçmişi ayrıdır; yeni bir kurulumda [mobil kurulum adımlarını](mobile/README.md)
uygulayın.

## Yerel çalıştırma

`docker-compose.yml` ve özel `.env` dosyası çalışma alanının kökündedir. Docker
komutlarını bu klasörden çalıştırın:

```sh
docker compose up -d db api admin web
docker compose down
```

Compose dosyasının konumu ve mevcut `pgdata` volume adı korunmuştur. `down`
veritabanını silmez; `down -v` yerel verileri sileceğinden kullanmayın.

Mobil uygulamaları kendi klasörlerinde çalıştırın:

```sh
cd mobile/app
flutter pub get
flutter run
```

SMS uygulaması için kökten `cd mobile/sms` ile aynı komutları kullanın;
cihaz eşleştirmesi [SMS uygulamasının README dosyasında](mobile/sms/README.md)
açıklanır.

## Dağıtım ve yerel dosyalar

Sunucu bağlantısı ve dağıtım araçları [backend/deploy/](backend/deploy/README.md)
altındadır. Kök klasörden SSH bağlantısı:

```sh
bash backend/deploy/Servere-Baglan.command
```

Git'e eklenmeyen yerel dosyalar gizli `.local/` klasöründe saklanır:

- `.local/output/`: derlemeler, dağıtım paketleri, raporlar ve sunucu yedekleri.
- `.local/archive/`: önceki projeler ve eski kaynak yedekleri.
- `.local/database/fason_latest.sql`: yalnız boş yerel PostgreSQL'in ilk
  kurulumunda kullanılan özel veritabanı dökümü.

Finder'da gizli dosyaları görmek için **⌘⇧.** kullanabilirsiniz. `.env`, veritabanı
dökümleri, müşteri görselleri, imza dosyaları ve servis kimlik bilgileri Git'e
eklenmez. Yeni kurulumda gerekli ayarları ve geliştirme verisini kendi güvenli
ortamınızdan sağlayın.
