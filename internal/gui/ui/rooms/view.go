package rooms

import (
	"fmt"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kaset-player/kaset/internal/core/i18n"
)

// View renders both the Join/Create Lobby view and the active Room view (Tracks, Members, Events, Chat).
type View struct {
	vm     *ViewModel
	win    fyne.Window
	root   *fyne.Container
	status *widget.Label
	state  State

	lobbyPane fyne.CanvasObject
	roomPane  fyne.CanvasObject

	serverSel   *widget.Select
	serverEntry *widget.Entry
	userEntry   *widget.Entry
	passEntry   *widget.Entry
	keyEntry    *widget.Entry
	lobbyList   *widget.List

	roomTitle   *widget.Label
	extBanner   *fyne.Container
	trackInput  *widget.Entry
	playlistChk *widget.Check
	addTrackBtn *widget.Button
	trackList   *widget.List

	rightTabs  *container.AppTabs
	membersTab *container.TabItem
	eventsTab  *container.TabItem
	chatTab    *container.TabItem
	memberList *widget.List
	eventsList *widget.List
	chatList   *widget.List
	chatEntry  *widget.Entry

	screenActive bool
}

// NewView builds the Rooms screen widget hierarchy.
func NewView(vm *ViewModel, win fyne.Window) *View {
	v := &View{
		vm:     vm,
		win:    win,
		status: widget.NewLabel(""),
	}
	v.status.Truncation = fyne.TextTruncateEllipsis

	v.lobbyPane = v.buildLobbyPane()
	v.roomPane = v.buildActiveRoomPane()
	v.root = container.NewBorder(nil, container.NewPadded(v.status), nil, nil, container.NewStack(v.lobbyPane))

	vm.Subscribe(v.applyState)
	vm.RefreshServers()
	return v
}

// Object returns the root CanvasObject for the Rooms screen.
func (v *View) Object() fyne.CanvasObject { return v.root }

// SetScreenActive notifies the Rooms View whether Rooms is the currently visible sidebar screen.
func (v *View) SetScreenActive(active bool) {
	v.screenActive = active
	v.syncChatVisibility()
}

// ShowExternalApprovalDialog displays a modal confirmation dialog for an untrusted external media URL.
func (v *View) ShowExternalApprovalDialog(rawURL string) {
	if v.win == nil || rawURL == "" {
		return
	}
	dialog.ShowConfirm(
		i18n.T("gui.rooms_external_title"),
		i18n.T("gui.rooms_external_body", rawURL),
		func(ok bool) {
			if ok {
				v.vm.ApproveExternalSource(rawURL)
			}
		},
		v.win,
	)
}

func (v *View) syncChatVisibility() {
	chatSelected := v.rightTabs != nil && v.rightTabs.Selected() == v.chatTab
	v.vm.SetChatVisible(v.screenActive, chatSelected)
}

func (v *View) buildLobbyPane() fyne.CanvasObject {
	v.serverEntry = widget.NewEntry()
	v.serverEntry.SetPlaceHolder("https://rooms.example.com")

	v.serverSel = widget.NewSelect(nil, func(chosen string) {
		if chosen != "" {
			v.serverEntry.SetText(chosen)
			for _, s := range v.state.Servers {
				if s.URL == chosen && s.Username != "" && v.userEntry.Text == "" {
					v.userEntry.SetText(s.Username)
				}
			}
		}
	})

	v.userEntry = widget.NewEntry()
	v.userEntry.SetPlaceHolder(i18n.T("gui.rooms_username"))

	v.passEntry = widget.NewPasswordEntry()
	v.passEntry.SetPlaceHolder(i18n.T("gui.rooms_password"))

	v.keyEntry = widget.NewPasswordEntry()
	v.keyEntry.SetPlaceHolder(i18n.T("gui.rooms_creation_key"))

	saveSrvBtn := widget.NewButtonWithIcon(i18n.T("gui.rooms_server_save"), theme.DocumentSaveIcon(), func() {
		v.vm.SaveServer(v.serverEntry.Text, "", v.userEntry.Text)
	})
	loadLobbyBtn := widget.NewButtonWithIcon(i18n.T("gui.rooms_connect_lobby"), theme.ViewRefreshIcon(), func() {
		v.vm.LoadLobby(v.serverEntry.Text)
	})
	loadLobbyBtn.Importance = widget.HighImportance

	newNameEntry := widget.NewEntry()
	newNameEntry.SetPlaceHolder(i18n.T("gui.rooms_new_name"))
	allowAddChk := widget.NewCheck(i18n.T("gui.rooms_allow_everyone_add"), nil)
	allowAddChk.Checked = true
	allowCtrlChk := widget.NewCheck(i18n.T("gui.rooms_allow_everyone_control"), nil)

	createBtn := widget.NewButtonWithIcon(i18n.T("gui.rooms_create"), theme.ContentAddIcon(), func() {
		v.vm.CreateAndJoin(
			v.serverEntry.Text,
			newNameEntry.Text,
			v.userEntry.Text,
			v.passEntry.Text,
			v.keyEntry.Text,
			allowAddChk.Checked,
			allowCtrlChk.Checked,
		)
	})
	createBtn.Importance = widget.HighImportance

	inviteEntry := widget.NewEntry()
	inviteEntry.SetPlaceHolder(i18n.T("gui.rooms_invite_placeholder"))
	joinInviteBtn := widget.NewButtonWithIcon(i18n.T("gui.rooms_join_invite"), theme.LoginIcon(), func() {
		v.vm.JoinInvite(inviteEntry.Text)
	})

	leftForm := container.NewVScroll(container.NewVBox(
		widget.NewLabelWithStyle(i18n.T("gui.rooms_server"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		v.serverSel,
		v.serverEntry,
		container.NewHBox(saveSrvBtn, loadLobbyBtn),
		widget.NewSeparator(),
		v.userEntry,
		v.passEntry,
		v.keyEntry,
		widget.NewSeparator(),
		newNameEntry,
		allowAddChk,
		allowCtrlChk,
		createBtn,
		widget.NewSeparator(),
		container.NewBorder(nil, nil, nil, joinInviteBtn, inviteEntry),
	))

	v.lobbyList = widget.NewList(
		func() int { return len(v.state.Lobby) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("Room")
			lbl.Truncation = fyne.TextTruncateEllipsis
			join := widget.NewButtonWithIcon(i18n.T("gui.rooms_join"), theme.LoginIcon(), nil)
			return container.NewBorder(nil, nil, nil, join, lbl)
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx < 0 || idx >= len(v.state.Lobby) {
				return
			}
			item := v.state.Lobby[idx]
			border := obj.(*fyne.Container)
			lockTag := ""
			if item.Locked {
				lockTag = " [🔒]"
			}
			border.Objects[0].(*widget.Label).SetText(
				i18n.T("tui.room_members_count", item.Name, lockTag, item.Members),
			)
			border.Objects[1].(*widget.Button).OnTapped = func() {
				v.vm.EnterListedRoom(v.serverEntry.Text, item, v.userEntry.Text, v.passEntry.Text)
			}
		},
	)

	rightLobby := container.NewBorder(
		widget.NewLabelWithStyle(i18n.T("gui.rooms_lobby_header"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		nil, nil, nil,
		v.lobbyList,
	)
	split := container.NewHSplit(container.NewPadded(leftForm), container.NewPadded(rightLobby))
	split.Offset = 0.42
	return split
}

func (v *View) buildActiveRoomPane() fyne.CanvasObject {
	v.roomTitle = widget.NewLabelWithStyle("", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	copyInviteBtn := widget.NewButtonWithIcon(i18n.T("gui.rooms_copy_invite"), theme.ContentCopyIcon(), func() {
		if v.win != nil && v.state.Invite != "" {
			v.win.Clipboard().SetContent(v.state.Invite)
			v.vm.RecordEvent(i18n.T("gui.rooms_invite_copied"))
		}
	})
	queuePlBtn := widget.NewButtonWithIcon(i18n.T("gui.rooms_queue_playlist"), theme.FolderOpenIcon(), func() {
		v.promptQueueSavedPlaylist()
	})
	leaveBtn := widget.NewButtonWithIcon(i18n.T("gui.btn_leave"), theme.LogoutIcon(), func() {
		v.vm.Leave()
	})

	approveExtBtn := widget.NewButtonWithIcon(i18n.T("gui.btn_approve"), theme.ConfirmIcon(), func() {
		v.ShowExternalApprovalDialog(v.state.PendingExternal)
	})
	v.extBanner = container.NewBorder(nil, nil, nil, approveExtBtn,
		widget.NewLabel(i18n.T("app.room_external_waiting")))
	v.extBanner.Hide()

	v.trackInput = widget.NewEntry()
	v.trackInput.SetPlaceHolder(i18n.T("gui.rooms_track_input"))
	v.playlistChk = widget.NewCheck(i18n.T("gui.rooms_add_playlist"), nil)
	v.addTrackBtn = widget.NewButtonWithIcon(i18n.T("gui.btn_room_add"), theme.ContentAddIcon(), func() {
		v.vm.QueueInput(v.trackInput.Text, v.playlistChk.Checked)
		v.trackInput.SetText("")
	})

	v.trackList = widget.NewList(
		func() int { return len(v.state.TrackRows) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("Track")
			lbl.Truncation = fyne.TextTruncateEllipsis
			approveBtn := widget.NewButton(i18n.T("gui.rooms_local_match_approve"), nil)
			rmBtn := widget.NewButtonWithIcon("", theme.DeleteIcon(), nil)
			return container.NewBorder(nil, nil, nil, container.NewHBox(approveBtn, rmBtn), lbl)
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx < 0 || idx >= len(v.state.TrackRows) {
				return
			}
			row := v.state.TrackRows[idx]
			border := obj.(*fyne.Container)
			lbl := border.Objects[0].(*widget.Label)
			btns := border.Objects[1].(*fyne.Container)
			approveBtn := btns.Objects[0].(*widget.Button)
			rmBtn := btns.Objects[1].(*widget.Button)

			prefix := ""
			if row.Active {
				prefix = "▶ "
			}
			text := prefix + row.Title
			if row.Artist != "" {
				text += " — " + row.Artist
			}
			if row.LocalMatched {
				text += " · [" + i18n.T("gui.badge_local") + "]"
			} else if row.ProbableMatch {
				text += " · [" + i18n.T("gui.badge_probable") + ": " + row.CandidateTitle + "]"
			}
			lbl.SetText(text)

			if row.ProbableMatch && row.Descriptor != nil && row.CandidateID != "" {
				desc := row.Descriptor
				candID := row.CandidateID
				approveBtn.Show()
				approveBtn.OnTapped = func() { v.vm.ApproveProbableLocalMatch(desc, candID) }
			} else {
				approveBtn.Hide()
			}

			canEdit := v.state.RoomState.Owner || v.state.RoomState.CanControl
			if row.Active || !canEdit || row.EntryID == "" {
				rmBtn.Disable()
			} else {
				entryID := row.EntryID
				rmBtn.Enable()
				rmBtn.OnTapped = func() { v.vm.EditQueue(entryID) }
			}
		},
	)

	leftTracks := container.NewBorder(
		container.NewVBox(
			container.NewBorder(nil, nil, nil, container.NewHBox(copyInviteBtn, queuePlBtn, leaveBtn), v.roomTitle),
			v.extBanner,
			container.NewBorder(nil, nil, nil, container.NewHBox(v.playlistChk, v.addTrackBtn), v.trackInput),
			widget.NewSeparator(),
		),
		nil, nil, nil,
		v.trackList,
	)

	// Right tabs: Members, Events, Chat (virtualized lists!).
	v.memberList = widget.NewList(
		func() int { return len(v.state.Members) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("Member")
			lbl.Truncation = fyne.TextTruncateEllipsis
			kick := widget.NewButtonWithIcon(i18n.T("gui.btn_kick"), theme.CancelIcon(), nil)
			return container.NewBorder(nil, nil, nil, kick, lbl)
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx < 0 || idx >= len(v.state.Members) {
				return
			}
			m := v.state.Members[idx]
			border := obj.(*fyne.Container)
			role := i18n.T("tui.room_member_role")
			if m.Owner {
				role = i18n.T("gui.badge_host")
			}
			var perms []string
			if m.CanAdd {
				perms = append(perms, "+Queue")
			}
			if m.CanControl {
				perms = append(perms, "+Control")
			}
			border.Objects[0].(*widget.Label).SetText(
				fmt.Sprintf("%s [%s] (%s)", m.Username, role, strings.Join(perms, ", ")),
			)
			kickBtn := border.Objects[1].(*widget.Button)
			if m.CanKick {
				memberID := m.ID
				kickBtn.Show()
				kickBtn.OnTapped = func() { v.vm.KickMember(memberID) }
			} else {
				kickBtn.Hide()
			}
		},
	)

	v.eventsList = widget.NewList(
		func() int { return len(v.state.Events) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("Event")
			lbl.Wrapping = fyne.TextWrapWord
			return lbl
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx >= 0 && idx < len(v.state.Events) {
				obj.(*widget.Label).SetText(v.state.Events[idx])
			}
		},
	)

	v.chatList = widget.NewList(
		func() int { return len(v.state.Chat) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("Chat message")
			lbl.Wrapping = fyne.TextWrapWord
			return lbl
		},
		func(idx widget.ListItemID, obj fyne.CanvasObject) {
			if idx < 0 || idx >= len(v.state.Chat) {
				return
			}
			msg := v.state.Chat[idx]
			if msg.System {
				obj.(*widget.Label).SetText("* " + msg.Text)
			} else {
				obj.(*widget.Label).SetText(fmt.Sprintf("%s: %s", msg.Username, msg.Text))
			}
		},
	)

	v.chatEntry = widget.NewEntry()
	v.chatEntry.SetPlaceHolder(i18n.T("gui.rooms_chat_placeholder"))
	sendChat := func() {
		v.vm.SendChat(v.chatEntry.Text)
		v.chatEntry.SetText("")
	}
	v.chatEntry.OnSubmitted = func(string) { sendChat() }
	sendBtn := widget.NewButtonWithIcon(i18n.T("gui.rooms_chat_send"), theme.MailSendIcon(), sendChat)

	chatBody := container.NewBorder(
		nil,
		container.NewBorder(nil, nil, nil, sendBtn, v.chatEntry),
		nil, nil,
		v.chatList,
	)

	v.membersTab = container.NewTabItem(i18n.T("gui.rooms_members_tab", 0), v.memberList)
	v.eventsTab = container.NewTabItem(i18n.T("gui.rooms_events_tab"), v.eventsList)
	v.chatTab = container.NewTabItem(i18n.T("gui.rooms_chat_tab"), chatBody)
	v.rightTabs = container.NewAppTabs(v.chatTab, v.membersTab, v.eventsTab)
	v.rightTabs.OnSelected = func(*container.TabItem) {
		v.syncChatVisibility()
	}

	split := container.NewHSplit(container.NewPadded(leftTracks), container.NewPadded(v.rightTabs))
	split.Offset = 0.54
	return split
}

func (v *View) applyState(st State) {
	v.state = st
	v.status.SetText(st.Status)

	opts := make([]string, 0, len(st.Servers))
	for _, s := range st.Servers {
		opts = append(opts, s.URL)
	}
	v.serverSel.Options = opts
	v.serverSel.Refresh()
	if v.serverEntry.Text == "" && st.SelectedServer != "" {
		v.serverEntry.SetText(st.SelectedServer)
	}
	if v.userEntry.Text == "" && st.Username != "" {
		v.userEntry.SetText(st.Username)
	}

	stack := v.root.Objects[0].(*fyne.Container)
	if st.Connected {
		stack.Objects = []fyne.CanvasObject{v.roomPane}
		v.roomTitle.SetText(fmt.Sprintf("%s (%d)", st.RoomName, len(st.Members)))
		if st.PendingExternal != "" {
			v.extBanner.Show()
		} else {
			v.extBanner.Hide()
		}
		if st.RoomState.Owner || st.RoomState.CanAppend {
			v.addTrackBtn.Enable()
		} else {
			v.addTrackBtn.Disable()
		}
		v.membersTab.Text = i18n.T("gui.rooms_members_tab", len(st.Members))
		if st.UnreadChat > 0 {
			v.chatTab.Text = i18n.T("gui.rooms_chat_tab_unread", st.UnreadChat)
		} else {
			v.chatTab.Text = i18n.T("gui.rooms_chat_tab")
		}
		v.rightTabs.Refresh()
		v.trackList.Refresh()
		v.memberList.Refresh()
		v.eventsList.Refresh()
		v.chatList.Refresh()
	} else {
		stack.Objects = []fyne.CanvasObject{v.lobbyPane}
		v.lobbyList.Refresh()
	}
	stack.Refresh()
}

func (v *View) promptQueueSavedPlaylist() {
	if v.win == nil {
		return
	}
	v.vm.SavedPlaylistNames(func(names []string) {
		if len(names) == 0 {
			v.vm.RecordEvent(i18n.T("gui.rooms_no_playlists"))
			return
		}
		sel := widget.NewSelect(names, nil)
		sel.SetSelectedIndex(0)
		dialog.ShowCustomConfirm(
			i18n.T("gui.rooms_queue_playlist"),
			i18n.T("gui.btn_room_add"),
			i18n.T("gui.btn_cancel"),
			sel,
			func(ok bool) {
				if ok && sel.Selected != "" {
					v.vm.QueueLocalPlaylist(sel.Selected)
				}
			},
			v.win,
		)
	})
}
