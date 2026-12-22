package tui

import "github.com/kaset-player/kaset/internal/core/i18n"

func (m *dashboard) helpRows() []string {
	if m.tab == roomTab && m.room.cancel != nil {
		rows := []string{
			i18n.T("tui.room_help_navigation"),
			i18n.T("tui.video_help"),
			i18n.T("tui.room_help_external"),
		}
		if m.room.state.SupportsChat() {
			rows = append(rows, i18n.T("tui.room_chat_help"), i18n.T("tui.room_help_chat_history"))
		}
		if m.canControlRoom() {
			rows = append(rows, i18n.T("tui.room_help_playback"), i18n.T("tui.room_help_tracks"), i18n.T("tui.room_help_queue_edit"))
		}
		if m.room.state.Owner || m.room.state.CanAppend {
			rows = append(rows, i18n.T("tui.room_help_add"), i18n.T("tui.room_help_insert"))
		}
		if m.room.state.Owner {
			rows = append(rows, i18n.T("tui.room_help_kick"))
		}
		return rows
	}
	if m.tab == settingsTab {
		return []string{
			i18n.T("tui.help_settings_title"),
			i18n.T("tui.help_settings_keys"),
			i18n.T("tui.help_settings_nav"),
		}
	}
	return []string{
		i18n.T("tui.video_help"),
		i18n.T("tui.help_nav"),
		i18n.T("tui.help_play"),
		i18n.T("tui.help_seek"),
		i18n.T("tui.help_modes"),
		i18n.T("tui.local_library_help"),
		i18n.T("tui.help_playlist"),
		i18n.T("tui.help_room_add"),
		i18n.T("tui.help_room_playlist"),
		i18n.T("tui.help_room_insert"),
		i18n.T("tui.help_room_members"),
		i18n.T("tui.help_room_clear"),
		i18n.T("tui.room_chat_help"),
		i18n.T("tui.help_mouse"),
		i18n.T("tui.help_close"),
	}
}
