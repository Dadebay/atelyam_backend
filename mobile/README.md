# Atelýam mobil uygulamaları

| Klasör | Uygulama | GitHub deposu |
| --- | --- | --- |
| `app/` | Müşteri ve işletmeler için Flutter uygulaması (Android/iOS) | [Atelyam](https://github.com/Dadebay/Atelyam), `main` |
| `sms/` | Android telefondan OTP/SMS gönderimi | [SMS_rassylka_app](https://github.com/Dadebay/SMS_rassylka_app), `for_client` |

Her uygulama kendi Git geçmişini korur. Kök backend deposu bu iki klasörün
içeriğini takip etmez. Yeni bir çalışma alanında, **kök klasörden** klonlayın:

```sh
git clone git@github.com:Dadebay/Atelyam.git mobile/app
git clone --branch for_client https://github.com/Dadebay/SMS_rassylka_app.git mobile/sms
```

Mevcut klasörler varsa yeniden klonlamayın. Her uygulamanın klasöründe
`flutter pub get` ve `flutter run` çalıştırın. Firebase, imzalama ve cihaz
eşleştirme ayrıntıları için [müşteri uygulaması](app/README.md) ve
[SMS uygulaması](sms/README.md) belgelerini okuyun.

Backend ve admin paneli için Docker komutları çalışma alanının kökünde çalışır.
