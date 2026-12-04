# Haftalık gerçek ürün aktarımı

Amaç: görünür her ürün kategorisine haftada en fazla 5 yeni, farklı ürün eklemek.
Şu anda 13 kategori var; tam haftalık hedef 65 ürün. Kaynak bulunamayan kategori
uydurma ürün, fiyat veya alakasız stok fotoğrafla doldurulmaz; eksik sayı raporlanır.

## Aktarım hedefi — 30 Kasım 2026

Kullanıcının güncel talimatıyla yeni ürünler **yalnız sunucudaki canlı backend'e**
eklenir: `http://216.250.11.255:7000`, mevcut `fason` veritabanı. Yerel klasör
araştırma, manifest ve görsel hazırlığı içindir; yerel veritabanına ürün yazılmaz.
Bu akış için yerel Docker başlatılmaz. Aşağıdaki Docker komutları ilk yerel
partinin geçmişini belgeler; haftalık canlı aktarım için kullanılmaz.

Önce `backend/deploy/PRODUCTION-STATUS.md` okunur. SSH hedefi
`ubuntu@216.250.11.255`; etkin backend yolu
`systemctl show atelyam -p WorkingDirectory --value` ile doğrulanır.
Bilinen Python ortamı `/home/ubuntu/venv/bin/python`, Django ayarı
`DJANGO_SETTINGS_MODULE=app.deploy_settings` şeklindedir.

30 Kasım bağlantı kontrolünde VPN üzerinden erişim başarısız, Ethernet `en13`
üzerinden sağlık kontrolü HTTP 200 döndü. Bu ağda SSH için `-B en13`, HTTP
için `curl --interface en13` kullan. Önce mevcut SSH kontrol oturumunu
`ssh -S "$HOME/.ssh/atelyam-deploy.sock" -O check ubuntu@216.250.11.255`
ile kontrol et. Oturum açıksa SSH/SCP işlemlerinde aynı kontrol soketini kullan.
Oturum kapalıysa ve yetkili anahtar yoksa kullanıcı Terminal'de
`bash backend/deploy/Servere-Baglan.command` ile parolasını gizli girerek
bağlanabilir. Bu yardımcı yalnız SSH oturumu açar; veri aktarmaz veya yazmaz.

Kategori/satıcı kimlikleri, tekrar kontrolü ve haftalık kota canlı veritabanından
alınır. Yerel kimlikler canlıya kopyalanmaz. İlk 91 ürün 30 Kasım'da canlıya
aktarıldı; canlı ürün kimlikleri **1298–1388** (yereldekilerden farklıdır).
`2026-W48/production/verification.json` canlı aktarımın doğrulama kaydıdır.
Disk alanı kontrolünden sonra yalnız haftanın manifesti ve gerekli
görseller sunucuya yüklenir. Etkin backend dizininde `import_instagram_products`
önce doğrulama modunda, sonra `--commit` ile çalıştırılır; varsayılan 5 sınırı
korunur. Yerel veritabanı/dump'ı aktarılmaz, mevcut müşteri kayıtları değiştirilmez.
Sunucuya erişilemiyorsa yerel yazıma dönülmez; engel raporlanır.

## Seçim

- Kaynak, gerçek işletmenin herkese açık Instagram paylaşımı olmalı.
  `CategoryUser.instagram` ile gönderinin hesabını eşleştir. Yeni doğrulanmış kaynak
  gerektiğinde yönetici tarafından yönetilen `pending` işletme dizin taslağı
  oluşturulabilir; bunun satıcının kendi açtığı veya sahipliğini doğruladığı bir
  hesap olmadığını açıklamaya yaz. Eski mobil sürüm satıcıyı `Product.user`
  üzerinden seçtiği için farklı taslak satıcıları aynı `Account` altında toplama.
  İlk canlı aktarımda her yeni taslak için ayrı, girişi kapalı (`is_active=False`,
  kullanılabilir parolası olmayan, yönetici yetkisi olmayan) teknik kullanıcı ve
  `Account` kullanıldı. `Product.user` işletmenin hesabıyla eşleşmeli. Mevcut gerçek
  satıcıların kullanıcılarına veya yetkilerine dokunma.
- Kıyafetlerde gerçek insan üzerinde çekilmiş kareye öncelik ver. Kullanıcı 28 Kasım'da
  eksik kategoriler için ürün ve cansız manken çekimlerini de kabul etti. Çanta/ayakkabıda
  kullanım halinde çekim tercih et. Kumaş ve dikiş malzemelerinde ürün detayı uygundur.
- Gönderinin açıklamasını ve fotoğrafını birlikte kontrol et. Aynı elbisenin farklı
  pozlarını farklı ürün sayma. Yapay zekâ görsellerini gerçek stok kanıtı kabul etme.
- Yalnız kaynaktaki açık TMT fiyatını gir; belirtilmiyorsa `price: null` kullan.
  Siparişle dikilen örnekleri açıklamada belirt; mevcut stok veya marka özgünlüğü iddia etme.
- Fotoğrafın kamuya açık olması açık lisanslı olduğu anlamına gelmez. Bu parti gerçek
  işletme fotoğraflarından oluşur; yayın ve yeniden kullanım kontrolü panelde yapılır.
- Hesap açma, satıcıya mesaj gönderme, özel hesaplara erişme veya erişim engeli aşma.

## Çalıştırma

Proje kökünde:

```sh
docker compose up -d db api admin web
docker compose exec -T web python manage.py migrate
docker compose exec -T web python manage.py import_instagram_products /code/imports/2026-W48/products.json --per-category-limit 7
docker compose exec -T web python manage.py import_instagram_products /code/imports/2026-W48/products.json --per-category-limit 7 --commit
```

İlk aktarım komutu sadece doğrular. `--commit` veritabanına yazar. Yeni haftalarda
`imports/YYYY-Www/` altında yeni manifest oluştur; `week_start` o haftanın pazartesisi,
`observed_at` kaynağın gerçekten kontrol edildiği gün olsun. Önceden aktarılan kaynak
bağlantıları ve aynı görseller atlanır. İlk parti için kullanıcı 7 ürün/kategori istedi;
sonraki haftalarda `--per-category-limit 7` kullanma: varsayılan haftalık sınır 5'tir.

```json
{
  "week_start": "2026-11-23",
  "products": [{
    "source_url": "https://www.instagram.com/isletme/p/gercek_gonderi_kodu/",
    "business_id": 78,
    "hashtag_id": 17,
    "category_id": 13,
    "name": "Kaynakla doğrulanan ürün adı",
    "description": "Kaynakla doğrulanan kısa açıklama",
    "price": null,
    "observed_at": "2026-11-28",
    "image_path": "raw/urun.jpg"
  }]
}
```

Gönderi bağlantısı gerçek işletme kullanıcı adını içermelidir. Ürün kategorileri
`Hashtags`, işletme alanları `CategoryTitle` tablosundadır; kimlikleri karıştırma.
Aktarıcı resimleri en fazla 1600 piksele küçültür ve WebP olarak
`media/products/imported/` altına kaydeder. `raw/` indirme arşividir; uygulamaya sunulmaz.

Ürünler **İncelemede** (`pending=True`) oluşturulur, bildirim gönderilmez. Kaynak
bağlantısı, kontrol tarihi ve fiyatın bilinip bilinmediği `ProductImport` içinde
tutulur. Açıklama kaynak bağlantısını da içerir. Bilinmeyen fiyat, mevcut veritabanı
uyumluluğu için 0 tutulur; bu ücretsiz ürün anlamına gelmez. Yayın öncesinde fiyatı,
stok durumunu ve görsel kullanımını kontrol et.

## İlk parti — 28 Kasım 2026

91 yeni ürün, kimlikler 1299–1389; görünür 13 `Hashtags` kategorisinin her birinde
7 ürün tamamlandı. Hepsi WebP. Kullanıcının açık talebiyle 28 Kasım'da 91 ürünün
tamamı admin API üzerinden onaylandı; uygulamanın kategori listelerinde ve keşfet
akışında görünürlükleri doğrulandı. 32 üründe kaynak fiyatı mevcut,
59 ürünün fiyatı belirtilmemiştir. İnsanlı fotoğraflar önceliklendirildi; diğerlerinde
gerçek satıcının ürün veya cansız manken fotoğrafı kullanıldı. Renk seçenekleri adlarda
ayrıldı; aynı kıyafetin farklı pozu, çift taraflı ceketin öbür yüzü ve yalnız yazı
içeren video kapağı ayrı ürün sayılmadı.

`2026-W48/verification.json` kategori sayısı, fiyat ve WebP doğrulama sonucunu içerir.
`2026-W48/clothing-selection.json` ve `last-selection.json` inceleme notlarıdır;
aktarılacak ürünler için tek yetkili liste `products.json` dosyasıdır.

3 özgün marka bannerı `2026-W48/banners/` altında WebP olarak saklanır. Bunlar
AI ile üretilmiş reklam görselleridir, gerçek satıcı ürününün kanıtı olarak kullanılmaz.
Nihai üretim istemleri `banners/prompts.json` dosyasındadır.
Kullanıcının isteğiyle 30 Kasım'da bu 3 banner da canlı sunucuya aktarıldı:
canlı kimlikler 30, 31 ve 32; `show_on_home=True`; sıralar -30, -20 ve -10.
Moda, gelinlik ve güzellik bannerları ana sayfa sliderının ilk üç öğesidir.
Önceki 3 banner korunur. Rapor: `banners/production-verification.json`.

İlk parti tamamlandıktan sonra `atelyam-haftal-k-r-n-se-kisi` otomasyonu etkinleştirildi:
her pazartesi 10:00 (Asia/Ashgabat), kategori başına hedef 5 yeni inceleme kaydı.

`2026-W48/model-review.webp` insanlı fotoğrafların kontrol görselidir.

## İlk partinin canlı aktarımı — 30 Kasım 2026

Kullanıcı hazır 91 ürünün önce sunucuya aktarılmasını seçti. `fason` veritabanına
91 ürün eklendi ve bu ilk parti için daha önce verilen onaya uygun yayımlandı.
13 kategorinin her birine 7 ürün eklendi; toplam ürün sayısı 1.079'dan 1.170'e çıktı.
Mevcut 1.079 ürünün kimlik, sahiplik, kategori, ad, fiyat, görsel ve onay alanları
özet karşılaştırmasıyla korunduğu doğrulandı. 91 kaynak ve 91 görsel özeti farklı;
91 WebP dosyasının HTTP erişimi ve kategori/keşfet görünürlüğü geçti.

32 bilinen ve 59 belirsiz fiyat aynen korundu. Kaynak kontrol tarihleri 28 Kasım,
parti haftası 23 Kasım olarak kaldı; aktarım bu haftaya yeni gözlem diye yazılmadı.
Eksik 5 satıcı yönetilen, sahipliği doğrulanmamış `pending` dizin taslağıdır;
eski mobil uyumluluğu için bunlara 5 ayrı girişi kapalı teknik kullanıcı bağlandı.
Mevcut kullanıcıların parolaları ve yetkileri değiştirilmedi. Push/SMS gönderilmedi.

Canlı manifest ve raporlar: `2026-W48/production/`.
Sunucu kayıtları: `/home/ubuntu/atelyam-imports/initial-91-20261130/`.
Sunucuya yüklenen geçici raw dosyaları ve arşiv, doğrulama sonrasında kaldırıldı;
yerel kaynak arşivi ve canlı WebP ürün görselleri korunur. Sonraki haftalık
aktarımlarda varsayılan 5 sınırı ve `pending=True` kuralı devam eder.

Tekrar aktarım, satıcı eşleştirme, WebP çıktısı ve haftalık limit için test:

```sh
docker compose exec -T web python manage.py test mobile.test_product_import --keepdb --noinput
```
