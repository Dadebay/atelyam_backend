# Atelýam çalışma alanı

Bu depo Django/Go backend, React admin paneli ve dağıtım kaynaklarını içerir.
Mobil uygulamalar ayrı depolardadır: [Atelyam](https://github.com/Dadebay/Atelyam)
ve [SMS_rassylka_app](https://github.com/Dadebay/SMS_rassylka_app).
İsterseniz bunları aşağıdaki `app/` ve `sms-app/` dizinlerine klonlayabilirsiniz.
Yerel `.env`, veritabanı dökümleri, müşteri görselleri, imza dosyaları ve servis
kimlik bilgileri bu kaynak paketine dahil değildir. Gerekli geliştirme verisini
ve ortam ayarlarını kendi güvenli ortamınızdan sağlayın.

Aktif projeler ayrı klasörlerde tutulur:

| Klasör | İçerik |
| --- | --- |
| [`admin-panel/`](admin-panel/) | React yönetim paneli |
| [`app/`](app/) | Kullanıcı ve işletmelerin Flutter uygulaması; kendi Git deposu |
| [`backend/`](backend/) | Django mobil API, Go admin/SMS API, migration ve media |
| [`sms-app/`](sms-app/) | Telefonda çalışan ATELYAM OTP/SMS Flutter uygulaması; kendi Git deposu |
| [`old/`](old/) | Önceki Kümüş projesi ve artık kullanılmayan Atelýam yedekleri |

`docker-compose.yml`, `.env` ve ilk veritabanı kurulumu için kullanılan
`fason_latest.sql` çalışma alanının kökündedir. Docker komutlarını bu klasörde
çalıştırın:

```sh
docker compose up -d db api admin web
docker compose down
```

`down` veritabanı volume'ünü silmez. Mevcut `pgdata` volume adı, compose dosyası
aynı üst klasörde kaldığı için değişmedi. `down -v` kullanmayın; yerel verileri
siler.

Flutter uygulamaları kendi klasörlerinden çalıştırılır:

```sh
cd app && flutter run
cd ../sms-app && flutter run
```

[Admin paneli](admin-panel/README.md), [backend](backend/README.md) ve
[SMS uygulaması](sms-app/README.md) kendi klasörlerinde açıklanır.
`old/` içeriği aktif Docker servislerinde kullanılmaz; silinmeden saklanır.
