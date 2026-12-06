package tui

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const (
	saveCursor    = "\x1b7"
	restoreCursor = "\x1b8"
	imageOrigin   = "\x1b[4;1H"
	eraseBelow    = "\x1b[J"
	deleteKitty   = "\x1b_Ga=d,d=I,i=1,q=2;\x1b\\"
	exitAltScreen = "\x1b[?1049l"
)

var overlayMarker = regexp.MustCompile("\x1b\\[0;0;0;([0-9]+)m")

// previewScreen strips an invisible frame marker and appends the graphics
// escape sequences after Bubble Tea has written the corresponding text frame.
type previewScreen struct {
	*os.File
	mu       sync.Mutex
	revision int
	overlay  string
	mode     string
	drawn    string
	probe    bool
}

func (s *previewScreen) setOverlay(revision int, mode, overlay string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.revision, s.mode, s.overlay = revision, mode, overlay
}

func (s *previewScreen) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	frame := string(p)
	match := overlayMarker.FindStringSubmatchIndex(frame)
	if match != nil {
		revision, _ := strconv.Atoi(frame[match[2]:match[3]])
		frame = frame[:match[0]] + frame[match[1]:]
		if revision == s.revision {
			if s.drawn == "kitty" {
				frame += deleteKitty
			}
			if s.overlay != "" || s.drawn != "" {
				frame += saveCursor + imageOrigin + eraseBelow + s.overlay + restoreCursor
			}
			s.drawn = ""
			if s.overlay != "" {
				s.drawn = s.mode
			}
		}
		if s.probe {
			frame += "\x1b[c"
			s.probe = false
		}
	} else if s.drawn != "" && strings.Contains(frame, exitAltScreen) {
		if s.drawn == "kitty" {
			frame = deleteKitty + frame
		}
		s.drawn = ""
	}
	if _, err := s.File.Write([]byte(frame)); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s *previewScreen) WriteString(frame string) (int, error) {
	return s.Write([]byte(frame))
}

var primaryDA = regexp.MustCompile("\x1b\\[\\?([0-9;]+)c")

type previewInput struct {
	*os.File
	tail    string
	onSixel func()
}

func (i *previewInput) Read(p []byte) (int, error) {
	n, err := i.File.Read(p)
	if n > 0 && i.onSixel != nil {
		input := i.tail + string(p[:n])
		for _, match := range primaryDA.FindAllStringSubmatch(input, -1) {
			for _, attribute := range strings.Split(match[1], ";") {
				if attribute == "4" {
					i.onSixel()
					i.onSixel = nil
					return n, err
				}
			}
		}
		i.tail = input[max(0, len(input)-64):]
	}
	return n, err
}
