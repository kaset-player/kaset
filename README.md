# kaset

`kaset version` veya `kaset --version` ile kurulu sürümü görebilirsin.

Linux terminali için YouTube tabanlı kişisel müzik oynatıcı ve indirici.

## İstemci kurulumu

Paketleri [Releases](https://github.com/kaset-player/kaset/releases) sayfasındaki **Assets** bölümünden indir.

**Linux** arşivini mimarine göre seç ve ayrı bir klasöre aç. Arşivin
içindeki `make install` komutu hazır ikiliyi `/usr/local/bin/kaset` yoluna
kurar. Yönetici izni olmadan kurmak için `make install PREFIX="$HOME/.local"`
kullan. Başlangıçta Kaset `mpv`, `yt-dlp`, `ffmpeg` ve `ffprobe` için PATH’i
kontrol eder. Bu araçları dağıtımının paket yöneticisinden kur. Sürümler ve
ayrıntılar için `kaset doctor` komutunu kullan.

**Windows x64** için sürümün `Kaset-Setup-*-x64.exe` kurucusunu çalıştır.
İlk kurulumda internet gerekir. Kurucu mpv, yt-dlp, FFmpeg/ffprobe, Deno
ve Vulkan yükleyicisini proje yayınlarından indirir ve SHA-256 ile doğrular.
Kaset Başlat menüsünden açılır ve **Ayarlar → Uygulamalar** listesinden
kaldırılabilir. Araçlar Kaset’in kendi kurulum dizinine konur. WinGet veya
Microsoft Store kurulumu gerekmez.


## Derleme ve kullanım

Go 1.26 veya üzeri ile `make build` çalıştır. Arama ve YouTube oynatma için `yt-dlp`, oynatma için `mpv`, indirme için `ffmpeg` ve `ffprobe` gerekir. Opus dosyalarına kapak gömmek için yt-dlp'nin kullandığı Python ortamında `mutagen` bulunmalıdır.

```sh
./bin/kaset doctor
./bin/kaset                          # Terminal arayüzü
./bin/kaset search 'lofi hip hop'
./bin/kaset play 'https://music.youtube.com/watch?v=-JdkeI1xDJk'
./bin/kaset download --format m4a -- -JdkeI1xDJk
./bin/kaset playlist create 'Akşam'
./bin/kaset playlist add 'Akşam' -- -JdkeI1xDJk
./bin/kaset playlist export 'Akşam' > aksam.m3u
./bin/kaset clean                    # Silinebilir dosyaları listeler
```

Faz 0 küçük resim prototipini `./bin/kaset thumbnail -- -JdkeI1xDJk` ile açabilirsin. Ana ekran küçük resmi sağ üstte 16 × 8 hücreyle sınırlar. `?` tuşu kısayolları gösterir. Masaüstü oturumunda `playerctl --player=kaset play-pause` kullanılabilir.

## Yapılandırma

`$XDG_CONFIG_HOME/kaset/config.toml` dosyasını oluştur. XDG değişkeni yoksa varsayılan yol `~/.config/kaset/config.toml` olur.

```toml
music_dir = "~/Music/kaset"
audio_format = "opus"
max_parallel_downloads = 2
search_limit = 20

[thumbnails]
protocol = "auto" # Ana ekranda renkli bloklar veya off

[player]
volume = 70
equalizer = "flat" # flat, bass, vocal, treble
mpv_extra_args = []
```

`doctor` etkin XDG yollarını listeler. `clean --yes` listelenen sahipsiz indirmeleri kaldırır. Playlist'ten şarkı çıkarmak dosyayı korur.

### İndirmede isteğe bağlı YouTube oturumu

Kendi bilgisayarındaki tarayıcıyla YouTube'a giriş yaptıktan sonra
`config.toml` dosyasına aşağıdaki ayarı ekleyebilirsin:

```toml
[youtube]
cookies_from_browser = "firefox"
```

Normal indirme önce anonim denenir. YouTube giriş veya yaş doğrulaması
gerektiğini bildirirse Kaset, yt-dlp'ye seçtiğin tarayıcı profilini
kullanarak bir kez daha denemesini söyler. Örneğin `firefox:Varsayılan`
biçimi bir profil seçer. Bu ayar tarayıcı profilinin adıdır. Kaset oturum
çerezlerini ayrı bir dosyaya yazmaz ve oda sunucusuna göndermez.
Ayarı kaldırarak veya boş bırakarak özelliği kapatabilirsin.

### YouTube hesap playlist’leri

Aynı tarayıcı ayarıyla **Playlistler → YouTube hesabım** bölümünü kullanabilirsin.
İlk yükleme ve elle yenileme için `R` tuşuna bas. Kaset liste adlarını ve
kimliklerini 24 saat yerel önbellekte tutar. Listeyi açtığında parçalar
YouTube’dan alınır. `d` seçili parçayı, `D` açık hesap listesinin tamamını
indirme kuyruğuna ekler. Odadayken `e` ile seçili parçayı, `E` ile listede
görünen parçaların tamamını oda kuyruğuna ekleyebilirsin.

Zen veya Firefox profilinde YouTube kapsayıcısız bir sekmede açıksa ve
Kaset yalnızca Beğenilenler ile Daha Sonra İzle’yi gösteriyorsa,
`cookies_from_browser` değerinin sonuna `::none` ekle ve `R` ile yenile.
YouTube bir kapsayıcıda açıksa `::KapsayıcıAdı` kullan.

### Odaya özel ve liste dışı playlist ekleme

**Birlikte** ekranında `p` ile YouTube playlist bağlantısını gir. Kaset
önce anonim olarak dener. Liste giriş gerektiriyorsa kendi tarayıcı
profilinle yerelde çözümlemeyi dener. Çözümlemeyi `Esc` ile iptal edebilirsin.

Odaya sıralı video kimlikleri ve parça bilgileri gönderilir. Oda kuyruğu en
fazla 200 parça tutar. Özel bir listedeki parçayı bir üye açamazsa yalnızca
o cihazda bir uyarı gösterilir. İstemci odadan ayrılmadan sıradaki parçayı
bekler.

Birlikte modunda video açıkken mpv, yeni sohbet mesajının en fazla 100
karakterini üç saniye gösterir. Bildirimi kapatmak için `config.toml`
dosyasında `[player]` bölümüne `room_chat_overlay = false` ekle.

## Şarkı sözleri ve ekolayzer

Yerel ses dosyasının yanına aynı temel ada sahip bir `.lrc` veya `.txt` yerleştir. `kaset lyrics /yol/şarkı.opus` içeriği gösterir. İndirilmiş kayıtlar için video kimliği de kullanılabilir. Ekolayzer önayarı `player.equalizer` ayarından seçilir.

## Arch paketi

`bash packaging/source.sh` ile yerel kaynak arşivini ve SHA-256 değerini üret. Ardından `cd packaging && makepkg` komutuyla paket oluştur. Paket Bash, Zsh ve Fish tamamlama dosyalarını içerir.

## İnternet dinleme odaları

Oda açmak ve katılıma izin vermek için bir [kaset-server](https://github.com/kaset-player/kaset-server) kurulumu gerekir.

### Arayüz

1. Arama alanından **Esc** ile çık. **6 → Birlikte** sekmesini aç.
   **a** ile sunucu adresini ve isteğe bağlı görünen adını kaydet.
2. Kayıtlı sunucuyu seçip **Enter**'a bas. Bağlantı kurulduğunda
   kullanıcı adını onayla. Sonra bir oda seçip **Enter**'a bas.
   Şifreli odada oda şifresi katılım sırasında sorulur.
   **c** tuşu oda oluşturur, **r** listeyi yeniler.
3. Oda oluştururken şifreyi boş bırakırsan oda herkese açık olur.
   Varsayılan olarak herkes oda oluşturabilir. Dinleyiciler varsa oda
   şifresini kullanır.
   Şarkı ekleme ve oynatma kontrolü için ayrı ayrı **y** (yönetici)
   veya **h** (herkes) seç.
4. **/** ile odadayken şarkı ara. Arama veya Kütüphane ekranında
   **e** seçili şarkıyı oda kuyruğuna ekler. **3 → Playlistler** içinde
   bir playlist açıldığında **e** tek parçayı, **E** (Shift+e) tüm
   playlist’i ekler. Playlist listesindeyken **e** tüm seçili playlist’i ekler.
5. Oynatma izni olanlar **Space** ile oynatır veya duraklatır,
   **n** ile sıradaki, **b** ile önceki parçaya geçer. **s**, çalan
   şarkının ardından gelen kuyruğu karıştırır. QuickShell ve `playerctl`,
   parça adı, sanatçı ve mevcut albüm bilgisiyle aynı kontrolleri sunar. **l** odadan ayrılır. Yönetici ayrıldığında yetki o an
   odada en uzun süredir bulunan üyeye geçer. Bağlantı kesilirse devir
   yaklaşık 25 saniye içinde gerçekleşir.

**l** ile oda listesinden kayıtlı sunuculara dön. Oda listesindeki **i**
kullanıcı adını değiştirir. Sunucu adresi, görünen adı ve son kullanıcı adı
XDG yapılandırma dizinindeki `kaset/servers.json` dosyasına yazılır.
Oda şifreleri ve sunucu oluşturma anahtarları oturum sırasında kullanılır.

Odanın **Üyeler** görünümünü **u** ile aç. Yönetici bir üyeyi seçip
**x** tuşuna basarak çıkarabilir. Onaylamak için **e** yazıp **Enter**'a bas.
Bu işlem üyenin oturumunu kapatır. Oda açık kaldığı sürece aynı
istemci kimliği veya kullanıcı adıyla yeniden katılım engellenir.
Kaset her sunucu için farklı bir istemci kimliği kullanır. Aynı istemci
bir odada iki ayrı etkin oturum açamaz. Linux'ta Kaset, aynı makinedeki
Kaset pencereleri arasında, aynı ağ ad alanında tek ortak dinleme oturumuna izin verir.
Açık oturum sırasında kimlik dosyası değişirse oturumu kapatır ve
kendiliğinden yeni kimlikle bağlanmaz. Sunucu aynı istemci UUID'sinin
eşzamanlı en fazla üç oda açmasına izin verir ve doğrulanmış oturum
isteklerine toplam kota uygular. Anonim istekler IP ve genel sunucu
limitlerine tabidir.

Oda kuyruğunda bir şarkıyı seçip **a** ile arkasına YouTube şarkı veya
playlist bağlantısı ekle. **i** ile ekleme yerini işaretleyip Arama veya
Playlistler ekranında **e** ya da **E** de kullanabilirsin. Çalan şarkıyı
seçersen ekleme bekleyen sıranın başına yapılır.

**3 → Playlistler → c** indirmesiz bir **Akış** playlist’i oluşturur.
Arama sonucunda **a** ile şarkıyı bu yerel playlist’e kaydet. Oda
dışındayken playlist’i açıp istediğin şarkıda **Enter** ile normal
oynatmayı başlat.

Oda kuyruğunda bekleyen bir şarkıyı seçip **x** ile çıkar. **z** tüm
bekleyen sırayı temizler. Her iki işlem için oynatma kontrolü yetkisi
gerekir. **e → Enter** ile onayla. Çalan şarkı devam eder.

Oda oynatırken istemci sıradaki ve önceki parçayı geçici disk
önbelleğine hazırlamayı dener. Her ön yükleme 32 MiB ile sınırlıdır.
Hazır dosya varsa mpv bu dosyayı açar. Oda geçişinde sunucu başlangıç
için iki saniye ayırır. Önbellek hazır değilse çevrimiçi akış kullanılır.
Geçici dosyalar odadan normal çıkışta temizlenir.

Odalar ve kuyruklar bellekte tutulur. Son kişi odadan ayrıldığında oda
listeden kaldırılır. Bir istemci bağlantıyı kapatmadan kaybolursa üyeliği
yaklaşık 25 saniye sonra sona erer.
`kaset-server <video-id>` ile eski tek oda ve davet bağlantısı akışı
da kullanılabilir.

## Lisans

MIT Lisansı. Ayrıntılar için [LICENSE](LICENSE) dosyasına bak.

### Schrödinger maddesi

> Hukuki bağlayıcılığı yoktur, tamamen eğlence içindir. Bu madde MIT lisansının
> yerine geçmez ve onu değiştirmez; çelişirse `LICENSE` dosyasındaki MIT metni geçerlidir.

Çalıştırmadan önce bu yazılım hem çalışıyor hem bozuk durumdadır. Onu başlattığın
an dalga fonksiyonu çöker ve durumu belirlenir. Gözlemlemediğin hata yoktur,
gözlemlediğin hata ise issue'dur. Issue'yu açmak da sana düşer.

### Schrödinger's Clause

> Not legally binding, purely for fun. This clause does not replace or modify the
> MIT License; if they conflict, the MIT text in `LICENSE` wins.

Until you run it, this software is both working and broken. Launching it
collapses the wave function and fixes its state. A bug you have not observed does
not exist; a bug you have observed is an issue, and opening it is on you.
