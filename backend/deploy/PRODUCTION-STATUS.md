# Atelyam sunucu geçişi — 29 Kasım 2026

## 3 Aralık — OTP yeniden gönderim düzeltmesi

- Yönetici panelindeki yeniden gönderme işlemi, eski OTP'nin tarihini koruduğu
  için telefonun 10 dakikalık gönderim filtresine takılıyordu. İş kuyruğa ekleniyor
  ancak dashboard saymıyor; iş alımı sırasında da süresi geçmiş sayılıyordu.
- Açık yeniden gönderme isteği artık aynı kod için yeni bir 10 dakikalık gönderim
  süresi başlatır. Kullanılmış, daha yeni bir kodla değiştirilmiş veya hâlen
  gönderilmekte olan kayıtları reddeden kontroller korunur.
- Hata ayrı PostgreSQL test veritabanında eski kodla tekrar üretildi. Düzeltilmiş
  TM/UZ yeniden gönderim testleri ve Go birim testleri geçti; Linux API derlendi.
  Canlı API güncellendi, şema ve yapılandırma değişmedi. Önceki binary yedeği:
  `/home/ubuntu/atelyam-backups/sms-resend-20261203/`.
- İstenen iki kayıt (TM 3176 ve 3180), bağlı Android telefonda 3 Aralık 13:44
  Aşkabat saatinde birer denemeyle `sent` durumuna geçti. Telefonun SMS işlemi,
  uygulamadaki gönderildi kartları ve canlı paneldeki Sent durumları doğrulandı.
  Bu, operatöre gönderimin başarılı olduğunu gösterir; alıcı teslim teyidi yoktur.
- Arka plan servisi yalnız bildirim gösterir; gerçek otomatik OTP gönderimi hâlâ
  uygulama ön plandayken çalışır. İlk isteklerin neden kaçtığı geçmiş telefon
  kayıtlarından kesinleştirilemedi. Diğer eski bekleyen kodlar gönderilmedi.
- SSH yardımcısının macOS Bash 3.2 boş dizi hatası düzeltildi; bağlı Ethernet
  yoksa Wi-Fi arayüzünü kullanır. Yeniden bağlantı ve canlı erişim doğrulandı.

## 30 Kasım — üç marka bannerı

Hazırlanan moda, gelinlik ve güzellik bannerları canlıya aktarıldı (kimlikler
30, 31, 32). Hepsi WebP, `show_on_home=True`; -30, -20, -10 sıralarıyla
ana sayfa sliderının ilk üç öğesidir. Önceki 3 banner korunur, toplam 6 görünür
banner vardır. Mobil banner API sırası, HTTP görsel erişimi ve dosya özetleri
doğrulandı. Rapor: `backend/imports/2026-W48/banners/production-verification.json`.
Sunucu kayıtları: `/home/ubuntu/atelyam-imports/banners-20261130/`.

## 30 Kasım — ilk 91 ürünün canlı aktarımı

- Kullanıcının talebiyle önceden hazırlanan 91 ürün, canlı `fason` veritabanına
  aktarıldı ve önceki parti onayına uygun yayımlandı. Canlı kimlikler 1298–1388;
  toplam ürün sayısı 1.170, onaylı ürün sayısı 1.168. Yerel veritabanı yüklenmedi.
- 13 ürün kategorisinin her birine 7 ürün eklendi. 91 WebP dosyasının HTTP 200
  yanıtı, kategori akışları ve keşfet kapsamı doğrulandı. Eski 1.079 ürün korundu.
- Mevcut 14 satıcı kullanıldı. Eksik 5 satıcı, yönetici tarafından yönetilen
  `pending` dizin taslaklarıdır. Eski mobil uygulamanın satıcıları karıştırmaması
  için her taslak ayrı, girişi kapalı ve yönetici yetkisiz teknik kullanıcıya
  bağlandı; gerçek satıcının kayıt olduğu veya sahipliği doğruladığı iddia edilmez.
- 32 fiyat biliniyor, 59 fiyat belirsiz. Kaynak gözlem tarihleri ve 23 Kasım parti
  haftası korundu. Push/SMS gönderilmedi. Kullanıcı hesabı sayısı, eklenen 5 kapalı
  teknik hesapla 1.425'ten 1.430'a çıktı; mevcut parolalar/yetkiler değiştirilmedi.
- Doğrulama: `backend/imports/2026-W48/production/verification.json`.
  Sunucu kayıtları: `/home/ubuntu/atelyam-imports/initial-91-20261130/`.
  Geçici yükleme arşivi ve raw kopyalar doğrulamadan sonra temizlendi;
  canlı medya dosyaları ve yerel kaynaklar korunur.
- Mac'teki VPN rotası erişimi engelleyebiliyor. Ethernet `en13` ile erişim
  doğrulandı. Mevcut SSH oturumu: `~/.ssh/atelyam-deploy.sock`;
  yeniden bağlantı yardımcısı `backend/deploy/Servere-Baglan.command`.

Sunucu: `216.250.11.255` · Sürüm: `20261128T190539Z`

## Tamamlanan işlemler

- Yeni Django backend, Go admin/SMS API ve React admin derlemesi sunucuya kuruldu.
- `atelyam`, `atelyam-api` ve `nginx` servisleri çalışıyor.
- Mevcut canlı `fason` veritabanına eklemeli geçişler uygulandı; yerel veritabanı canlı veritabanının üzerine yüklenmedi.
- Geçiş sırasında 30 eski tablodaki her eski satır, eski sütunları üzerinden karşılaştırıldı. Tüm karşılaştırmalar geçti. Ürün sahipliği ve indeks kontrolleri geçti.
- 1.423 kullanıcı, 1.415 hesap ve 1.079 ürün korundu. İşletme profili sayısı 103'ten 107'ye çıktı: mevcut ürün sahiplerinin 4 eksik profili geçişle tamamlandı; eski profiller korundu.
- Mevcut parolalar, Django SECRET_KEY/JWT anahtarı ve yüklenmiş görseller korundu.
- 11 işletme türü logosu canlı kategori kayıtlarına uygulandı. Eski dosyalar silinmedi.
- Eski mobil sürümün 7000 portundaki `cats`, `banners`, `hashtags`, `getPopular` uçları HTTP 200 döndürüyor; yeni logo dosyası da okunuyor.
- Android SMS cihazının mevcut anahtar özeti, aynı mevcut yetkili yöneticiye bağlandı. SMS API kimlik doğrulaması HTTP 200 ile doğrulandı; cihazın sunucuya düzenli eriştiği `last_used_at` üzerinden görüldü.
- Bu geçiş sırasında gerçek SMS, toplu SMS veya push bildirimi gönderilmedi.

## Şimdiki erişim

Admin paneli ve SMS API: **http://216.250.11.255:7000**.

Sunucu sahibinin açık isteğiyle sertifika çalışması durduruldu ve HTTP etkinleştirildi. HTTP trafiği şifreli değildir. API kimlik doğrulaması, yönetici izinleri, HttpOnly oturum çerezi, SameSite ve CSRF kontrolleri korunur; HTTP kullanımı için yalnızca oturum çerezinin Secure ayarı kapatıldı.

Yeni admin kök sayfada, API `/api/admin/` altında çalışır. Eski `/mobile/`, `/notifications/`, `/admin/`, `/static/` ve `/media/` yolları korunur. Başka port veya servis taşınmadı. `enable-http.sh` uygulanırken önceki nginx/API ayarlarının ayrı yedeği alındı.

Android SMS uygulaması güncellendi, kayıtlı uzak ve etkin adres `http://216.250.11.255:7000` yapıldı. USB API yönlendirmesi kaldırıldı. Telefonun kendi bağlantısından `/health`, `/api/admin/sms/dashboard` ve `/api/admin/sms/otps` HTTP 200 döndü. Uygulamanın doğrudan istekleri nginx kaydında görüldü. Böylece veri bağlantısı Mac/USB/SSH tüneline ihtiyaç duymaz.

Adres denetimi, uzak HTTP için sadece bu IP ve 7000 portuna izin verir; farklı HTTP hedefleri reddedilir. Release Android ağ yapılandırmasında yalnızca bu IP'ye ek HTTP izni verildi. Adres denetimi testi, seçili Dart analizleri ve Android debug/release derlemeleri geçti. Release APK aynı telefona mevcut verileri koruyarak yüklendi ve açıldı; uygulama önde, doğrudan sunucu erişimi devam ediyor. Bu cihaz APK'sı mevcut debug imzasıyla hazırlanır; mağaza yayını değildir.

Adminin giriş ekranı SSH üzerinden `http://localhost:9091` adresinde doğrulandı. Bu alternatif önizleme açık SSH bağlantısına bağlıdır. Mac'in mevcut ağından doğrudan IP tarayıcı denemesi yanıt alamadı; aynı IP'ye Android üzerinden erişim doğrulandı. Mevcut yöneticiyle tarayıcı girişi ve bir gerçek SMS teslim testi henüz yapılmadı. Bu çalışmada mağaza güncellemesi yayımlanmadı.

## Sertifika kararı

Certbot 5.4.0 Mac'e indirilip SSH üzerinden sunucuya aktarıldı. İki IP sertifikası denemesinde bazı dış doğrulayıcılar erişirken biri bağlantı reddi aldı. Kullanıcı sunucunun Türkmenistan'da olduğunu, dış erişimlerin çoğunun kapalı olduğunu belirtti ve “sertificat calismas ip ile devam et” talimatını verdi. Sertifika denemeleri durduruldu. 443 veya sertifika yenileme zamanlayıcısı etkin değil; başka doğrulama aracı kurulmadı.

HTTPS ileride ayrı bir geçiş olarak ele alınabilir. HTTP'den geçerken Secure çerez ayarı tekrar açılmalı, HTTP API erişimi ve cihazdaki HTTP istisnası ayrıca değerlendirilmelidir.

## Yedek ve geri dönüş

Sunucu yedeği: `/home/ubuntu/atelyam-backups/20261128T190539Z`.

- `fason.dump`: tam canlı veritabanı yedeği, tam olarak `pg_restore` ile okunabildi.
- `original-code-and-media.tar.gz`: eski kod ve tüm görseller, tam arşiv okuması geçti.
- `BACKUP_SHA256SUMS`: iki yedeğin SHA-256 doğrulaması sunucuda geçti.
- `before.json` ve `preservation-result.txt`: verilerin korunduğunu gösteren kayıtlar.
- Nginx yapılandırma yedeği ve eski kategori görsel yolları saklandı.

Mac yedek klasörü: `.local/output/deploy/production-backup-20261128T190539Z`. Tam veritabanı ve kod/görsel yedeği Mac’e aktarıldı; iki SHA-256 karşılaştırması da geçti. Sonuç `LOCAL-BACKUP-VERIFICATION.txt` dosyasında tutulur.

Yeni kod: `/home/ubuntu/atelyam-releases/20261128T190539Z`.
Eski kod/görseller: `/home/ubuntu/atelyam`.

Gerekirse yalnızca uygulama kodunu geri almak için:

```sh
bash /home/ubuntu/atelyam-release-20261128T190539Z/rollback.sh
```

Bu komut eski Django koduna döner, yeni API'yi durdurur ve yeni HTTPS/yerel admin sitelerini devre dışı bırakır. Canlı veritabanını eski yedeğe döndürmez; sonradan gelen müşteri verileri korunur. ADB reverse ve SSH tünelleri ayrı olarak kaldırılmalıdır.

## Kurulum notları

İlk kurulumda yalnızca kategori 10'un mevcut adı için koruma denetimi durdu (`Makyaž esbaplar`). İşlem geri alındı; logolar bu denemede değiştirilmedi. Canlı ad kontrol edilip yardımcı dosyadaki beklenen yazım düzeltildi; kayıtlı yedek/geçiş kontrolünden devam edildi. Asıl yüklenen arşiv değiştirilmedi.

Ek uygulanan dosyalar: düzeltilmiş `server_data.py`, `resume-install.sh`, `pair_sms_device.py`, `enable-http.sh` ve yerel admin sitesini de kapatan `rollback.sh`. SMS eşleme dosyası yalnızca anahtarın SHA-256 özetini içerir; düz anahtar aktarılmadı.

Sunucu diskinde son kontrolde 774 MB boş alan vardı. Yeni büyük arşivler oluşturulmadan önce alan tekrar kontrol edilmeli; bu işlemde eski müşteri dosyaları silinmedi.

## 29 Kasım ek doğrulama ve güncellemeler

- Kullanıcının açık isteğiyle yereldeki `admin` ve `atelyam_local_admin` hesapları, aynı kodlanmış parolaları ve yönetici yetkileriyle canlı veritabanına eklendi. Sunucuda zaten bulunan `123` ve `atelya` değiştirilmedi; parolalarının yereldekiyle aynı olduğu doğrulandı. Dört hesap da aktif. Eski 1.423 kullanıcı korundu; bu işlem iki yeni yönetici ekler.
- iPhone uygulaması `ATELYAM_API_BASE_URL=http://216.250.11.255:7000` ile yeniden derlenip fiziksel cihazda açıldı. Kullanıcı SMS'in geldiğini ve kodun dolduğunu doğruladı; canlı `/mobile/login/` ve `/mobile/auth/` istekleri HTTP 200 döndü.
- Otomatik OTP gönderimi için yeni API `POST /api/admin/sms/claim?kind=otp` filtresini destekler. Boş OTP kuyruğu aktif kampanyadan mesaj almaz. Bu davranış ve mevcut manuel kampanya gönderimi, ayrı geçici PostgreSQL veritabanında doğrulandı. Yeni bir şema geçişi gerekmedi.
- Android uygulaması ön plandayken her dashboard yenilemesinde yeni OTP varsa otomatik gönderir. Eski “Bekleyen OTP’leri gönder” düğmesi kaldırıldı. Saatlik 50 SMS parçası sınırı ve gönderim sonuçlarının kayıtları korunur. Arka plan bildirimleri aşağıdaki ek güncellemeyle eklendi.

## 29 Kasım — Android bekleyen SMS bildirimleri

- Native Android `remoteMessaging` foreground service, uygulama arka plandayken seçili sunucunun dashboard API'sini kontrol eder. Telefonun etkin ve izlenen adresi `http://216.250.11.255:7000`; yenileme aralığı 30 saniye. Mac veya USB yönlendirmesi kullanılmaz.
- Bekleyen OTP ve aktif kampanya mesajı sayıları yerel bildirimde gösterilir. Numara, OTP kodu ve cihaz anahtarı bildirime yazılmaz. Dokunma hedefi mevcut `MainActivity` ekranıdır. Aynı kuyruk tekrar tekrar bildirilmez; sayı değişince sessizce güncellenir, kuyruk boşalınca veya uygulama açılınca kaldırılır.
- Servis yalnızca GET dashboard isteği yapar; iş almaz ve SMS göndermez. Ön plandaki otomatik OTP ve elle başlatılan kampanya gönderim kuralları korunur. Mevcut backend ve müşteri verileri değiştirilmedi.
- Cihazda bildirim izni ve pil optimizasyonu muafiyeti açıldı. Sessiz sürekli bildirim izleyicinin durumunu gösterir. Ağ hatasında yeniden dener; 401/403 durumunda izleme durur. Servis kapandığında kısmi uyanıklık kilidi bırakılır. Kullanıcı zorla durdurursa uygulamayı yeniden açmalıdır.
- Üç Dart testi ve iki fiziksel Android testi geçti. Android testi sadece yerel örnek HTTP sunucusu kullandı; gerçek SMS göndermedi. Bildirim sayısı, tekrar uyarı vermeme, ön planda susturma, boş kuyruk, yetki kaybı ve HTTP yönlendirmesinin reddi doğrulandı.
- Fiziksel telefon ekran kapalı ve zorlanmış Doze `IDLE` durumundayken canlı dashboard kontrolü HTTP 200 döndü (28 Kasım 20:20:54 UTC / 29 Kasım 01:20:54 Aşkabat). Testin zorlanmış uyku durumu kaldırıldı. Dart analizleri ve debug/release APK derlemeleri geçti.
- Release APK mevcut veriler korunarak telefona yüklendi. Paket güncellemesi sonrası kuyruk servisi kendiliğinden yeniden başladı. Bildirim çekmecesindeki izleme bildirimine dokunularak `MainActivity` açıldığı fiziksel cihazda doğrulandı; bekleyen SMS bildirimi aynı açılış hedefini kullanır. Test APK'sı telefondan kaldırıldı; ana uygulama ve üretim eşleştirmesi korundu.

## 29 Kasım — ziyaret analitiği ve misafirler

- Canlı panel: http://216.250.11.255:7000/#analytics. Mağaza, ürün, ürün kategorisi ve işletme türü ziyaretleri; tarih aralığı, günlük grafik, arama ve sıralama eklendi.
- Misafirler rastgele uygulama kurulum kimliğiyle sayılır. Toplam ziyaret, farklı ziyaretçi, misafir ziyaretçi ve giriş yapan hesap ayrı gösterilir. Tekrar açılış sayılır; ağ tekrarları sayıyı artırmaz.
- 0020/0021 eklemeli geçişleri uygulandı. Eski kayıt kimlikleri korundu; yerel veritabanı sunucunun üzerine yüklenmedi. Kullanıcı/parola/görsel kayıtları silinmedi.
- Son paket: `atelyam-visits-20261129T081454Z`. Sunucu yedeği: `/home/ubuntu/atelyam-backups/visit-analytics-20261129T081454Z`. Mac yedeği: `.local/output/deploy/production-visits-backup-20261129T081454Z`. Ayrıntılar: `backend/deploy/VISIT-ANALYTICS.md`.
- Fiziksel Android'deki giriş yapılmamış müşteri uygulamasından 5 gerçek ekran ziyareti gönderildi; canlı admin API 1 farklı ziyaretçi, 1 misafir ve 0 hesap döndürdü. Aynı ürünün iki açılışı 2 ziyaret / 1 ziyaretçi olarak doğrulandı.
- Android müşteri uygulamasına debug test derlemesi yüklendi. Release imza yapılandırması (`mobile/app/android/key.properties`) mevcut değil; mağaza yayını yapılmadı. Android OTP uygulamasının release kurulumu ve izleme servisi korundu.
- Yeni analitik geçmişi güncel uygulamayla başlar; eski görüntüleme sayaçları geçmiş tekil ziyaretçi olarak yorumlanmaz.

## 26 Aralık — OTP 24 saat kuralı, yönetici silme, aktif olmayanlara bildirim

- Paket: `atelyam-release-20261226T081109Z`, betik `deploy-update.sh`. Sunucu yedeği: `/home/ubuntu/atelyam-backups/update-20261226T081109Z`. Mac'e kopyalanmadı.
- Son 24 saatte gönderilmemiş, numaranın en yeni OTP kodu otomatik gönderilir (önceden 10 dakika). Daha eskiler ve başarısız olanlar OTP uygulamasındaki "Gönder" düğmesiyle gönderilir.
- Eklenen geçişler: Django `0022_account_view_milestone`, SQL `0009_inactive_audience.sql`. Ürün aktarılmadı; canlıda 1212 ürün aynı kaldı.
- Saatlik OTP hatırlatması `OTP_REMINDER_USERNAME` (varsayılan `62990344`) hesabının Android cihazına gider. İlk gerçek hatırlatma henüz görülmedi.
- Aynı gün ek güncelleme (yalnızca Go programı): başarısız/belirsiz OTP'ler 5, 10, 15, 20 dakika arayla, toplam 5 kez otomatik denenir. Önceki program: `/home/ubuntu/atelyam-backups/api-20261226T082112Z`. OTP uygulaması kodları arka planda da gönderir.
- Aynı gün 63 ürün (33 Instagram, 30 TMCARS kışlık) canlıya görünür eklendi: 1212 → 1275. Yedek: `/home/ubuntu/atelyam-backups/products-20261226T083242Z`. Hepsi `mobile_productimport.week_start='2026-12-21'` ile bulunur.
- OpenVPN (`openvpn-server@server`, `openvpn-iptables`) kapatıldı, dosyaları duruyor. Boş `yitigorec` veritabanı bağlantıya kapatıldı; yedek `/home/ubuntu/backups/yitigorec-20261226.dump`. `kumush` Stock tarafından kullanılıyor.
- 1 GB `/swapfile` açıldı ve `/etc/fstab` içine eklendi (önceki hali: `/etc/fstab.bak-20261226`).
