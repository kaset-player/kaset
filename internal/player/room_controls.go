package player

import (
	"os"
	"path/filepath"
)

const roomControlMessage = "kaset-room-control"

// RoomControlArgs configures mpv's room video controls.
func RoomControlArgs(dir string) ([]string, error) {
	path := filepath.Join(dir, "room-input.conf")
	const bindings = "SPACE script-message kaset-room-control toggle\n" +
		"p script-message kaset-room-control toggle\n" +
		"PLAYPAUSE script-message kaset-room-control toggle\n" +
		"> script-message kaset-room-control next\n" +
		"< script-message kaset-room-control previous\n" +
		"NEXT script-message kaset-room-control next\n" +
		"PREV script-message kaset-room-control previous\n"
	if err := os.WriteFile(path, []byte(bindings), 0o600); err != nil {
		return nil, err
	}
	return []string{
		"--input-conf=" + path,
		"--script-opts-append=osc-layout=bottombar",
		"--script-opts-append=osc-play_pause_mbtn_left_command=script-message kaset-room-control toggle",
		"--script-opts-append=osc-custom_button_1_content=<<",
		"--script-opts-append=osc-custom_button_1_mbtn_left_command=script-message kaset-room-control previous",
		"--script-opts-append=osc-custom_button_2_content=>>",
		"--script-opts-append=osc-custom_button_2_mbtn_left_command=script-message kaset-room-control next",
	}, nil
}

// RoomControls receives local room video control requests.
func (s *Session) RoomControls() <-chan string {
	return s.roomControls
}

func (s *Session) handleRoomControl(args []string) {
	if len(args) != 2 || args[0] != roomControlMessage {
		return
	}
	switch args[1] {
	case "toggle", "next", "previous":
		select {
		case s.roomControls <- args[1]:
		default:
		}
	}
}
