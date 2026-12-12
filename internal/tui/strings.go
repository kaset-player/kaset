package tui

const (
	previewTitle   = "kaset · Küçük resim"
	previewHelp    = "q Çık"
	previewLoading = "Yükleniyor…"
)

const (
	roomTabLabel           = "Birlikte"
	roomServerPrompt       = "Sunucu adresi (https://…)"
	roomTrackPrompt        = "Medya bağlantısı veya YouTube kimliği"
	roomExternalPrompt     = "IP adresin siteye görünür · Güveniyorsan aç yaz · "
	roomExternalApproveKey = "o Bağlantıyı aç"
	roomExternalApproved   = "Harici bağlantı onaylandı ve kaydedildi."
	roomGateWaiting        = "Başlamak için bekleniyor · %d/%d hazır · %d sn"
	roomPlaylistPrompt     = "Yerel playlist adı veya YouTube playlist bağlantısı"
	roomConnecting         = "Odaya bağlanılıyor…"
	roomLeft               = "Odadan ayrıldın."
	roomAdded              = "Oda kuyruğuna eklendi."
	roomLocalBlocked       = "Yerel çalma için önce odadan ayrıl."
	roomUpgrade            = "Kuyruk için kaset-server güncellenmeli."
	roomOwnerRequired      = "Bu odada oynatmayı yalnızca yönetici kontrol edebilir."
	roomGuestShortcuts     = "? Yardım · u Üyeler · l Ayrıl"
	roomPlaybackKeys       = "Space Çal/Dur · n Sonraki · b Önceki"
	roomQueueEditKeys      = "s Karıştır · x Çıkar · z Temizle"
	playlistNamePrompt     = "Yeni playlist adı"
)

const (
	roomLoading             = "Odalar yükleniyor…"
	roomPasswordPrompt      = "Oda şifresi"
	roomNamePrompt          = "Yeni oda adı"
	roomOptionalPassword    = "Oda şifresi (açık oda için boş bırak)"
	roomShuffled            = "Oda kuyruğu karıştırıldı."
	roomControlPolicyPrompt = "Oynatma kontrolü (y: yönetici, h: herkes)"
	roomPolicyPrompt        = "Şarkı ekleme (y: yönetici, h: herkes)"
	roomBadPolicy           = "Ekleme yetkisi için y veya h gir."
	roomLobbyShortcuts      = "Enter Katıl · c Oda oluştur · i Kullanıcı adı · r Yenile · l Sunucular"
	roomAddKeys             = "e Şarkı · p Playlist · a Araya · i İşaretle"
	roomAddRestricted       = "Bu odada şarkıları yalnızca yönetici ekleyebilir."
	roomEmptyQueue          = "Oda kuyruğu boş."
	roomEmptyLobby          = "Henüz oda yok. c ile oda oluştur."
	roomMemberRole          = "Üye"
	roomOwnerRole           = "Yönetici"
)

const (
	roomPublicQueueLabel   = " · Ekleme: herkes"
	roomPublicControlLabel = " · Kontrol: herkes"
)

const roomCreationKeyPrompt = "Bu sunucunun oda oluşturma anahtarı"

const (
	roomUsernamePrompt      = "Kullanıcı adı"
	roomMembersLabel        = "Üyeler"
	roomManageMembers       = "? Yardım · u Kuyruk · x Üyeyi çıkar · l Ayrıl"
	roomMemberListShortcuts = "? Yardım · u Kuyruk · l Ayrıl"
	roomCannotKickOwner     = "Yönetici kendisini çıkaramaz. l ile odadan ayrılabilirsin."
	roomKickPrompt          = "%s odadan çıkarılsın mı? e yazıp Enter’a bas"
	roomKicked              = "Kullanıcı odadan çıkarıldı."
)

const (
	roomNoSavedServers   = "Henüz kayıtlı sunucu yok. a ile ekle."
	roomServerShortcuts  = "Enter Bağlan · a Sunucu ekle · r Yenile"
	roomServerNamePrompt = "Sunucu adı (isteğe bağlı)"
)

const (
	roomRemoveQueuePrompt = "%s sıradan çıkarılsın mı? e yazıp Enter’a bas"
	roomClearQueuePrompt  = "Bekleyen kuyruk temizlensin mi? e yazıp Enter’a bas"
	roomQueueRemoved      = "Şarkı kuyruktan çıkarıldı."
	roomQueueCleared      = "Bekleyen kuyruk temizlendi."
)

const roomSessionClosing = "Önceki Kaset oda oturumu kapanıyor. Biraz sonra tekrar dene."

const (
	roomInsertPrompt          = "Seçimden sonra eklenecek medya veya YouTube playlist bağlantısı"
	roomInsertMarked          = "Ekleme yeri işaretlendi. Arama veya Playlistler’den e ya da E kullan."
	roomInsertCleared         = "Ekleme işareti kaldırıldı."
	roomInsertIndicator       = " · ↳ Ekleme yeri"
	roomOpenPlaylistShortcuts = "e Seçili şarkıyı odaya ekle · E Playlist’in tamamını ekle · Esc Geri"
	roomBrowseShortcuts       = "e Seçimi odaya ekle · a Yerel playlist’e ekle · 6 Birlikte · ? Yardım"
	playlistListShortcuts     = "c İndirmesiz playlist oluştur · Enter Aç · o Çevrimdışı yap"
	playlistStreamingLabel    = "  ·  Akış"
	playlistEmptyLabel        = "Henüz playlist yok. c ile indirmesiz playlist oluştur."
)

const (
	roomEventsLabel = "Olaylar"
	roomChatLabel   = "Sohbet"
	roomChatInput   = "Mesaj › "
	roomChatPrompt  = "Mesaj (en fazla 500 karakter)"
	roomChatUpgrade = "Sohbet için uyumlu bir kaset-server sürümü gerekiyor."

	roomChatOpen  = " · t Aç"
	roomChatClose = " · t Kapat"
	roomChatKeys  = "Enter Mesaj yaz · PgUp/PgDn Geçmiş"

	roomChatComposeKeys = "Enter Gönder · Esc İptal"
	roomChatHelp        = "t  Sohbeti aç / kapat   m  Mesaj yaz (Sohbet’te Enter)"
	roomChatEmpty       = "  Henüz mesaj yok."
)

const (
	accountPlaylistSection     = "YouTube hesabım"
	accountPlaylistLoading     = "YouTube listesi yükleniyor…"
	accountPlaylistRefresh     = "R ile yükle / yenile"
	accountPlaylistUnavailable = "YouTube listesi açılamadı. Tarayıcı oturumunu kontrol edip R ile yeniden dene."
	accountPlaylistListKeys    = "R YouTube listelerini yenile · "
	accountPlaylistTrackKeys   = "Enter Çal · s Karıştır · d Şarkıyı indir · D Tüm listeyi indir · Esc Dön"
)

const (
	roomPrivatePlaylistSubmitting = "Liste tarayıcı oturumuyla açıldı. Parça bilgileri odaya gönderiliyor…"
	roomPrivatePlaylistAdded      = "Liste tarayıcı oturumuyla açıldı ve parça bilgileri odayla paylaşıldı."
	roomPlaylistResolving         = "Playlist çözümleniyor… · Esc İptal"
	roomPlaylistSubmitting        = "Parçalar oda kuyruğuna gönderiliyor…"
	roomPlaylistCanceling         = "Playlist işlemi iptal ediliyor…"
	roomPlaylistCanceled          = "Playlist işlemi iptal edildi."
)

const (
	roomHelpNavigation  = "↑/↓  Gezin   u  Üyeler / kuyruk   l  Ayrıl"
	roomHelpPlayback    = "Space  Oynat / duraklat   ←/→  Sar   +/−  Ses"
	roomHelpTracks      = "n  Sonraki   b  Önceki   s  Karıştır"
	roomHelpQueueEdit   = "x  Seçili şarkıyı çıkar   z  Kuyruğu temizle"
	roomHelpAdd         = "/  Ara   e  Şarkı ekle   p  Playlist ekle"
	roomHelpInsert      = "a  Araya ekle   i  Ekleme yerini işaretle"
	roomHelpExternal    = "o  Harici bağlantıyı incele ve aç"
	roomHelpKick        = "Üyeler ekranında x  Seçili üyeyi çıkar"
	roomHelpChatHistory = "PgUp/PgDn  Sohbet geçmişi"
)

const (
	videoEnabled  = "Video açık."
	videoDisabled = "Video kapalı."
	videoShortcut = "v Video"
	videoHelp     = "v  Videoyu aç / kapat"
)

const (
	localFolderPrompt   = "Yerel müzik klasörü yolu"
	localScanningStatus = "Yerel müzik klasörleri taranıyor…"
	localLibraryHelp    = "F  Yerel klasör ekle   S  Yerel klasörleri tara (Kütüphane)"
)
