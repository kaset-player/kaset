package tui

func (m *dashboard) helpRows() []string {
	if m.tab == roomTab && m.room.cancel != nil {
		rows := []string{roomHelpNavigation, videoHelp, roomHelpExternal}
		if m.room.state.SupportsChat() {
			rows = append(rows, roomChatHelp, roomHelpChatHistory)
		}
		if m.canControlRoom() {
			rows = append(rows, roomHelpPlayback, roomHelpTracks, roomHelpQueueEdit)
		}
		if m.room.state.Owner || m.room.state.CanAppend {
			rows = append(rows, roomHelpAdd, roomHelpInsert)
		}
		if m.room.state.Owner {
			rows = append(rows, roomHelpKick)
		}
		return rows
	}
	if m.tab == settingsTab {
		return []string{
			"Ayarlar sekmesi",
			"↑/↓ veya j/k  Ayar seç   Enter  Temayı değiştir",
			"1–7  Sekmeler   ? veya Esc  Yardımı kapat   q  Çık",
		}
	}
	return []string{
		videoHelp,
		"1–7  Sekmeler      /  Ara        j/k veya ↑/↓  Gezin",
		"Enter  Çal         Space  Duraklat / devam",
		"n/p  Sonraki / önceki   ←/→  Sar   +/−  Ses",
		"s  Karıştır   r  Tekrar   d  İndir",
		localLibraryHelp,
		"a  Playlist’e ekle   x  Çıkar   o  Offline yap",
		"c  Playlist oluştur   e  Seçili şarkıyı odaya ekle",
		"E  Açık playlist’i odaya ekle",
		"a  Oda kuyruğuna araya ekle   i  Ekleme yerini işaretle",
		"u  Oda üyeleri   x  Seçili üyeyi veya şarkıyı çıkar",
		"z  Oda kuyruğunu temizle",
		roomChatHelp,
		"Fare: tıklayarak seç, tekerlekle kaydır, çubuğa tıkla sar",
		"Esc veya ?  Yardımı kapat   q  Çık",
	}
}
