# Atelýam yeni altyapı

## Şu an çalışan ilk aşama

- PostgreSQL 15 ve mevcut Django verileri korunuyor.
- Go servisi yalnızca yeni admin API'sini sunuyor. Flutter'ın eski `/mobile/`
  istekleri hâlâ Django'ya gidiyor.
- React + TypeScript admin paneli Gilroy fontunu kullanıyor ve gerçek yerel
  veritabanındaki kullanıcı, ürün, işletme ve OTP kayıtlarını gösteriyor.
- Panel Türkçe, İngilizce, Rusça ve Türkmence kullanılabiliyor. Dil seçimi
  tarayıcıda saklanıyor; tarih ve sayılar seçilen dile göre biçimleniyor.
- Yetkili Django personel hesapları giriş yapabiliyor. Ürün ve işletme onayını
  yalnızca süper kullanıcılar verebiliyor. Onay ve uygulayan kişi ayrı işlem
  geçmişine yazılıyor.
- Yeni admin oturumu 12 saat geçerli. Oturum çerezi HTTP-only ve SameSite Strict;
  yazma işlemlerinde CSRF doğrulaması var. Yerel portlar yalnızca `127.0.0.1`
  üzerinde açılıyor.

Proje üst klasöründen:

```sh
docker compose up -d db api admin web
```

Admin: <http://localhost:5173/>
Go API sağlık kontrolü: <http://localhost:8080/health>

Mobil uygulama yerel Django API'sine derleme sırasında bağlanabilir:

```sh
cd app
# iOS simülatörü
flutter run --dart-define=ATELYAM_API_BASE_URL=http://localhost:8000
# Android emülatörü
flutter run --dart-define=ATELYAM_API_BASE_URL=http://10.0.2.2:8000
```

Fiziksel cihazda Mac'in ağ IP adresini kullan. Tanım verilmezse uygulama önceki
sunucu adresini kullanmaya devam eder; yeni telemetri uçları o sunucuya henüz
taşınmadığı için canlı uygulamada bu veriler şu aşamada dolmaz.
Android debug derlemesi API 37, Android Gradle Plugin 9.1.1, Gradle 9.3.1 ve
Kotlin 2.4.21 ile doğrulandı. Bazı Flutter eklentileri hâlâ eski Kotlin Gradle
Plugin yolunu kullandığından `android.builtInKotlin=false` geçiş ayarı korunur.

Mevcut Django süper kullanıcı adı ve parolasıyla giriş yapılır. Yerel geliştirme
için ayrıca `atelyam_local_admin` süper kullanıcısı vardır; parolası önceki
kurulum notunda paylaşılmıştır. `docker compose down` veritabanı volume'ünü
silmez. Yeni admin tabloları ve indeksler hakkında ayrıntı:
[`db/README.md`](db/README.md).

Bu panel şu anda **yerel geliştirme sürümüdür**. Vite geliştirme sunucusu ve
PostgreSQL dump'ı üretim dağıtımına doğrudan taşınmamalı. Üretimde TLS ile
`ADMIN_COOKIE_SECURE=1`, statik admin derlemesi ve Go API'nin güvenli ters vekil
arkasında sunulması gerekir.

## Admin kapsamı

Genel bakış, bekleyen ve yayındaki ürünler, işletme başvuruları, kayıtlı
kullanıcılar, son OTP kayıtları, ürün/işletme ayrıntıları, onay ve işlem geçmişi
var. Kullanıcı ve OTP listelerinde arama tüm veritabanında ve sayfalı çalışır;
ürün ve işletme listelerinde arama yalnızca yüklenmiş satırlarda çalışır.
Kullanıcı, OTP, ürün, işletme ve işlem geçmişi listelerinde numaralı sayfalar vardır.
Kullanıcı ve OTP bölümleri yalnızca süper kullanıcılara açıktır; OTP kodları
listede doğrudan görünür. Bekleyen OTP sayısı sol menüde ve OTP durum
sekmesinde gösterilir. OTP listesi varsayılan olarak en yeni TM ve UZ kodlarını
gösterir; gönderilmiş kodlar ayrıca filtrelenebilir. Bölge sütunu yoktur;
TM telefonları `+993`, UZ telefonları `+998` ile görünür. Liste yerel dump'tan gelir; sunucuda
dump'tan sonra üretilen OTP'ler burada yer almaz.

Kullanıcı satırı açılınca son kullanım, toplam ön planda geçirilen süre ve
kayıtlı cihaz sayısı görünür. Yeni mobil sürüm, FCM tokenını kaydederken cihazın
platformunu, modelini ve işletim sistemi sürümünü de yollar. Eski tokenların
cihaz modeli bilinmediğinden panelde “Cihaz bilgisi yok” yazar. Uygulamanın yeni sürümü 30 saniyede bir ve arka
plana geçerken kümülatif süreyi `/mobile/activity/` adresine yollar. Tekrar
gönderilen raporlar süreyi iki kez saymaz. Önceki sürümlerden tarihsel süre
verisi yoktur; alanlar yeni sürüm kullanıldıkça dolar. Google Analytics
topluluk raporları ve User Explorer için kullanılabilir, fakat paneldeki
müşteri bazlı değerler kendi veritabanımızdan okunur. Analytics kullanıcı
kimliği artık telefon numarası yerine sunucunun sayısal kullanıcı kimliğidir.

Yeni mobil sürüm, açılan ürünleri ve favori durumlarını hesaba bağlı olarak
`/mobile/products/<id>/interaction/` üzerinden kaydeder. Kullanıcı ayrıntısında
beğenilen ürün görselleri, son bakılan ürünler, en çok bakılan ürün ve favorilerde
en sık geçen kategori görünür. Eski `mobile_devices` görüntülemeleri kullanıcı
kimliğine güvenilir biçimde bağlı değildir; telefondaki eski favoriler de
sunucuda yoktur. Dolayısıyla bu alanlar yalnızca yeni sürüm kullanıldıkça dolar.
Flutter favori ekranı artık `/mobile/my/favorites/` üzerinden hesabın güncel
listesini alır; ağ yoksa aynı hesabın yerel listesini gösterir. Yerel favori
anahtarı kullanıcıya özeldir, böylece aynı telefondaki hesaplar birbirinin
favorilerini görmez. Eski ortak yerel favori listesi güvenli biçimde bir hesaba
atfedilemediği için otomatik içe aktarılmaz.

Süper yönetici, hesabına cihaz tokenı bağlı bir kullanıcı için başlık ve mesaj
hazırlayıp onayladıktan sonra kişiye özel FCM bildirimi gönderebilir. Go servisi
FCM HTTP v1 kullanır; aynı istek kimliği tekrarlandığında ikinci kez göndermez.
Gönderimler `atelyam_admin_pushes` tablosunda kayıtlıdır. Yereldeki servis hesabı
gerçek Firebase projesine bağlıdır; **gönder düğmesi gerçek kullanıcıya bildirim
gönderir**. Testlerde gerçek bildirim gönderilmedi.

Kullanıcılar sayfasındaki “Toplu bildirim gönder” düğmesi tüm kullanıcılar,
işletme hesabı olanlar veya diğer kullanıcılar için kullanılabilir. “Tüm
kullanıcılar” hesaba bağlı etkin kullanıcı tokenlarını ve eski, hesaba bağlı
olmayan kayıtlı FCM tokenlarını kapsar. Tekrarlanan tokenlar tekilleştirilir.
İşletme ve normal kullanıcı filtreleri yalnızca etkin hesaba bağlı tokenları
kapsar. Token sayısı tekil kişi sayısı değildir; eski tokenların bir kısmı artık
geçersiz olabilir. Panel toplam hesap, bağlı hesap, eski token ve hedef token
sayılarını ayrı gösterir.
Göndermeden önce hedef kitle ve sayı ikinci kez onaylanır. Alıcı tokenları
`atelyam_admin_broadcast_deliveries` tablosunda bir iş olarak saklanır; Go
servisi arka planda gönderir ve panel sonucu izler. İstek kimliği tekrarlanırsa
çift gönderim yapılmaz. Servis kesilirse bekleyen tokenlar sürdürülür; sonucu
kesinleşmemiş tokenlar tekrar gönderilmeyip “belirsiz” sayılır. İşlem
`atelyam_admin_broadcasts` tablosuna kaydedilir. Yerel servis hesabı
`notifications/atelyam.json` dosyasındadır; dosya git dışında tutulur. Sunucu
geçişinde servis anahtarını güvenli ortam değişkeni veya secret mount ile ayrıca kurmak gerekir.

Reddetme, düzenleme, ürün görseli yükleme, kullanıcı hesaplarını düzenleme ve
kapsamlı içerik yönetimi henüz eklenmedi. Yeni Go onay işlemi
Firebase bildirimi göndermiyor; üretime alınmadan önce bildirim akışı
tasarlanmalı.

## Sonraki veritabanı ve API işleri

1. Mobilde korunacak ekran ve işlemleri sabitle; eski API yanıtlarını örneklerle
   kaydet. Mevcut yerel Flutter değişiklikleri ayrıca korunmalı.
2. OTP kodlarının açık listelendiği eski uçları, yalnızca SMS göndericisinin
   kullanabildiği kimlik doğrulamalı bir kuyrukla değiştir. Kodlara son kullanma
   süresi, deneme sınırı ve hız sınırı ekle. Eski numara bazlı atlama yolunu kaldır.
3. Sipariş toplamları ve müşteri borcunu model `save()` yan etkileri yerine
   işlem sınırları içinde güncelle. Bir siparişin iki kez işlendiğinde aynı sonucu
   vermesini sağla ve eski toplamlarla uzlaştır.
4. Bildirimleri kayıt `save()` çağrısında göndermek yerine işlem sonrası kuyruğa
   yaz. Yerel geliştirmede gerçek Firebase gönderimini kapat.
5. Kullanıcı/işletme, ürün, sipariş ve medya kimliklerini koruyarak Go mobil
   API'sini bölüm bölüm geliştir. Veritabanında eski ve yeni şemaların bir süre
   birlikte çalışmasına izin ver.
6. Sunucu geçişinde son güncel dump ve media kopyasını al; kayıt sayıları,
   örnek API yanıtları ve Flutter akışlarını karşılaştır. Geri dönüş yolu eski
   Django servisini aynı veriler üzerinde tekrar çalıştırmak olacak.

Mevcut dump'ta iki hesabın birden fazla işletme kaydı var; bu yüzden iş kuralı
netleşmeden `user_id` üzerine benzersiz kısıt konulmayacak. Ürün görüntüleme
tablosundaki 465 bin kayıt korunuyor; 16 tekrarlı çift ve 31 sayaç farkı ayrıca
değerlendirilecek.
