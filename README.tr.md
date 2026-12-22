[English](README.md) | Türkçe

# kaset

`kaset version` veya `kaset --version` ile kurulu sürümü görebilirsin.

Terminal için YouTube ve yerel müzik tabanlı kişisel müzik oynatıcı ve indirici.

## İstemci kurulumu

Paketleri [Releases](https://github.com/kaset-player/kaset/releases) sayfasındaki **Assets** bölümünden indir.

**Linux** arşivini mimarine göre seç ve ayrı bir klasöre aç. Arşivin içindeki `make install` komutu hazır ikiliyi `/usr/local/bin/kaset` yoluna kurar. Yönetici izni olmadan kurmak için `make install PREFIX="$HOME/.local"` kullan. Başlangıçta Kaset `mpv`, `yt-dlp`, `ffmpeg` ve `ffprobe` için `PATH`’i kontrol eder. Bu araçları dağıtımının paket yöneticisinden kur. Sürümler ve ayrıntılar için `kaset doctor` komutunu kullan.

**Windows x64** için sürümün `Kaset-Setup-*-x64.exe` kurucusunu çalıştır. İlk kurulumda internet gerekir. Kurucu önce sistemde mevcut `mpv`, `yt-dlp` ve `FFmpeg`/`ffprobe` kurulumlarını denetler; yalnızca eksik olan araçları (gerektiğinde `Deno` ve Vulkan yükleyicisiyle birlikte) proje yayınlarından indirip SHA-256 ile doğrular. Kaset Başlat menüsünden açılır ve **Ayarlar → Uygulamalar** listesinden kaldırılabilir. Araçlar Kaset’in kendi kurulum dizinine konur; WinGet veya Microsoft Store kurulumu gerekmez.

## Ön yüzler (`kaset` ve `kaset-gui`)

`kaset` (TUI/CLI) ve `kaset-gui` (masaüstü arayüzü; şu anda hazırlık aşamasında iskelet paket) aynı Go çekirdeğini (`internal/core`) ve aynı yapılandırma/veri dizinini paylaşan iki ayrı pakettir; yan yana kurulabilirler ve aynı anda yalnızca biri oynatma/oda ön yüzü olarak çalışır (`kaset version`, `kaset doctor`, `kaset update` gibi oynatmaya dokunmayan CLI alt komutları her zaman çalışmaya devam eder). Paketlerden herhangi birini kaldırmak ortak yapılandırma, playlist ve indirilen müzik dosyalarını silmez.

## Derleme ve kullanım

Go 1.26 veya üzeri ile `make build` çalıştır. Arama ve YouTube oynatma için `yt-dlp`, oynatma için `mpv`, indirme ve yerel etiket okuma için `ffmpeg` ve `ffprobe` gerekir. Opus dosyalarına kapak gömmek için `yt-dlp`’nin kullandığı Python ortamında `mutagen` bulunmalıdır.

```sh
./bin/kaset doctor
./bin/kaset                          # Terminal arayüzü
./bin/kaset search 'lofi hip hop'
./bin/kaset play 'https://music.youtube.com/watch?v=-JdkeI1xDJk'
./bin/kaset download --format m4a -- -JdkeI1xDJk
./bin/kaset library add-folder ~/Müzik
./bin/kaset library scan
./bin/kaset library search 'ambient'
./bin/kaset playlist create 'Akşam'
./bin/kaset playlist add 'Akşam' -- -JdkeI1xDJk
./bin/kaset playlist export 'Akşam' > aksam.m3u
./bin/kaset clean                    # Silinebilir sahipsiz dosyaları listeler
```

Küçük resim prototipini `./bin/kaset thumbnail -- -JdkeI1xDJk` ile açabilirsin. Ana ekran küçük resmi sağ üstte 16 × 8 hücreyle sınırlar. `?` tuşu bağlama duyarlı kısayolları gösterir. Masaüstü oturumunda `playerctl --player=kaset play-pause` kullanılabilir.

## Yapılandırma

`$XDG_CONFIG_HOME/kaset/config.toml` dosyasını oluştur (tanımlı değilse varsayılan yol `~/.config/kaset/config.toml` olur):

```toml
music_dir = "~/Music/kaset"
audio_format = "opus"
max_parallel_downloads = 2
search_limit = 20

[ui]
language = "auto" # auto, en, tr
theme = "default" # default, dark, light, high-contrast

[local_media]
share_hash = true # Oda tanıtıcılarında kesin eşleşme için SHA-256 gönder

[thumbnails]
protocol = "auto" # Ana ekranda renkli bloklar veya off

[player]
volume = 70
equalizer = "flat" # flat, bass, vocal, treble
mpv_extra_args = []
```

`doctor` etkin XDG yollarını listeler. `clean --yes` listelenen sahipsiz indirmeleri kaldırır (yerel müzik klasörlerine asla dokunulmaz). Playlist’ten şarkı çıkarmak dosyayı diskte korur. **7 → Ayarlar** sekmesinde `Enter` ile tema ve dili anlık olarak değiştirebilirsin.

### İndirmede isteğe bağlı YouTube oturumu

Kendi bilgisayarındaki tarayıcıyla YouTube’a giriş yaptıktan sonra `config.toml` dosyasına aşağıdaki ayarı ekleyebilirsin:

```toml
[youtube]
cookies_from_browser = "firefox"
```

Normal indirme önce anonim denenir. YouTube giriş veya yaş doğrulaması gerektiğini bildirirse Kaset, `yt-dlp`’ye seçtiğin tarayıcı profilini kullanarak bir kez daha denemesini söyler (örneğin `firefox:Varsayılan`). Kaset oturum çerezlerini ayrı bir dosyaya yazmaz ve oda sunucusuna göndermez. Ayarı kaldırarak veya boş bırakarak özelliği kapatabilirsin.

### YouTube hesap playlist’leri

Aynı tarayıcı ayarıyla **Playlistler → YouTube hesabım** bölümünü kullanabilirsin. İlk yükleme ve elle yenileme için `R` tuşuna bas. Kaset liste adlarını ve kimliklerini 24 saat yerel önbellekte tutar. Listeyi açtığında parçalar YouTube’dan alınır. `d` seçili parçayı, `D` açık hesap listesinin tamamını indirme kuyruğuna ekler. Odadayken `e` ile seçili parçayı, `E` ile listede görünen parçaların tamamını oda kuyruğuna ekleyebilirsin.

Zen veya Firefox profilinde YouTube kapsayıcısız bir sekmede açıksa ve Kaset yalnızca Beğenilenler ile Daha Sonra İzle’yi gösteriyorsa, `cookies_from_browser` değerinin sonuna `::none` ekle ve `R` ile yenile. YouTube bir kapsayıcıda açıksa `::KapsayıcıAdı` kullan.

### Odaya özel ve liste dışı playlist ekleme

**Birlikte** ekranında `p` ile YouTube playlist bağlantısını gir. Kaset önce anonim olarak dener; liste giriş gerektiriyorsa kendi tarayıcı profilinle yerelde çözümlemeyi dener. Çözümlemeyi `Esc` ile iptal edebilirsin.

Odaya sıralı video kimlikleri ve parça bilgileri gönderilir (oda kuyruğu en fazla 200 parça tutar). Özel bir listedeki parçayı bir üye açamazsa yalnızca o cihazda bir uyarı gösterilir ve istemci odadan ayrılmadan sıradaki parçayı bekler.

Birlikte modunda video açıkken `mpv`, yeni sohbet mesajının en fazla 100 karakterini 3 saniye gösterir. Bildirimi kapatmak için `config.toml` dosyasında `[player]` bölümüne `room_chat_overlay = false` ekle.

## Şarkı sözleri ve ekolayzer

Yerel ses dosyasının yanına aynı temel ada sahip bir `.lrc` veya `.txt` yerleştir. `kaset lyrics /yol/şarkı.opus` içeriği gösterir (indirilmiş kayıtlar için video kimliği de kullanılabilir). Ekolayzer önayarı `player.equalizer` ayarından seçilir.

## Arch paketi

`bash packaging/source.sh` ile yerel kaynak arşivini ve SHA-256 değerini üret. Ardından `cd packaging && makepkg` komutuyla paket oluştur. Paket Bash, Zsh ve Fish tamamlama dosyalarını içerir.

## İnternet dinleme odaları

Oda açmak ve katılıma izin vermek için bir [kaset-server](https://github.com/kaset-player/kaset-server) kurulumu gerekir.

### Arayüz

1. Arama alanından **Esc** ile çık ve **6 → Birlikte** sekmesini aç. **a** ile sunucu adresini ve isteğe bağlı görünen adını kaydet.
2. Kayıtlı sunucuyu seçip **Enter**’a bas. Bağlantı kurulduğunda kullanıcı adını onayla, ardından bir oda seçip **Enter**’a bas (şifreli odalarda şifre sorulur). **c** oda oluşturur, **r** listeyi yeniler.
3. Şifreyi boş bırakırsan oda herkese açık olur. Şarkı ekleme ve oynatma kontrolü için ayrı ayrı **1** (yönetici) veya **2** (herkes) seç.
4. Odadayken **/** ile şarkı ara. Arama veya Kütüphane ekranında **e** seçili şarkıyı oda kuyruğuna ekler. **3 → Playlistler** içinde açık bir playlist’te **e** tek parçayı, **E** (`Shift+e`) tüm playlist’i ekler. Playlist listesindeyken **e** seçili tüm playlist’i ekler.
5. Oynatma izni olanlar **Space** ile oynatır/duraklatır, **n** ile sıradaki, **b** ile önceki parçaya geçer, **s** ile bekleyen kuyruğu karıştırır. QuickShell ve `playerctl`, parça adı, sanatçı ve albüm bilgisiyle aynı kontrolleri sunar. **l** odadan ayrılır; yönetici ayrıldığında yetki en uzun süredir odada bulunan üyeye geçer (bağlantı koparsa ~25 saniye içinde).

Oda listesinden kayıtlı sunuculara dönmek için **l**, kullanıcı adını değiştirmek için **i** kullan. Sunucu adresi, görünen adı ve son kullanıcı adı XDG yapılandırma dizinindeki `kaset/servers.json` dosyasına yazılır. Oda şifreleri ve oluşturma anahtarları yalnızca oturum boyunca bellekte tutulur.

Odanın **Üyeler** görünümünü **u** ile aç. Yönetici bir üyeyi seçip **x** tuşuna basıp **y → Enter** ile onaylayarak çıkarabilir (oda açık kaldığı sürece aynı istemci kimliği veya kullanıcı adıyla yeniden katılım engellenir). Kaset her sunucu için farklı bir istemci kimliği türetir ve Linux’ta aynı makinede tek etkin oda oturumuna izin verir.

Oda kuyruğunda bir şarkıyı seçip **a** ile arkasına YouTube şarkı veya playlist bağlantısı ekle, ya da **i** ile ekleme yerini işaretleyip Arama veya Playlistler ekranından **e** / **E** kullan.

**3 → Playlistler → c** indirmesiz bir **Akış** playlist’i oluşturur.

Oda kuyruğunda bekleyen bir şarkıyı seçip **x** ile çıkar, **z** ile tüm bekleyen sırayı temizle (oynatma kontrolü yetkisi gerekir; **y → Enter** ile onayla).

Oda oynatırken istemci sıradaki ve önceki parçayı geçici disk önbelleğine hazırlamayı dener (parça başına 32 MiB sınırı) ve normal çıkışta geçici dosyaları temizler.

Odalar ve kuyruklar bellekte tutulur; son kişi ayrıldığında oda listeden kaldırılır.

## Lisans

MIT Lisansı. Ayrıntılar için [LICENSE](LICENSE) dosyasına bak.

### Schrödinger maddesi

> Hukuki bağlayıcılığı yoktur, tamamen eğlence içindir. Bu madde MIT lisansının
> yerine geçmez ve onu değiştirmez; çelişirse `LICENSE` dosyasındaki MIT metni geçerlidir.

Çalıştırmadan önce bu yazılım hem çalışıyor hem bozuk durumdadır. Onu başlattığın
an dalga fonksiyonu çöker ve durumu belirlenir. Gözlemlemediğin hata yoktur,
gözlemlediğin hata ise issue’dur. Issue’yu açmak da sana düşer.
