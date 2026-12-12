package localmedia

import (
	"math"
	"strings"
	"unicode"
)

// MatchKind classifies how a remote local-media descriptor matched a local track.
type MatchKind int

const (
	// MatchNone means no suitable local track was found.
	MatchNone MatchKind = iota
	// MatchExact means the SHA-256 content digest matched identically.
	MatchExact
	// MatchProbable means normalized metadata, duration, and size matched closely.
	MatchProbable
)

// Descriptor is the path-free metadata shared for local track matching.
type Descriptor struct {
	Title      string
	Artist     string
	Album      string
	DurationMS int64
	Size       int64
	SHA256     string
}

// Candidate represents one local library track considered for matching.
type Candidate struct {
	ID         string
	Title      string
	Artist     string
	Album      string
	DurationMS int64
	Size       int64
	SHA256     string
}

// MatchResult describes the best match found in the local library.
type MatchResult struct {
	Kind      MatchKind
	Candidate Candidate
}

// NormalizeText lowercases, trims, strips punctuation, and collapses whitespace
// for cross-platform metadata comparison.
func NormalizeText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	lastSpace := true
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
			lastSpace = false
			continue
		}
		if !lastSpace {
			b.WriteByte(' ')
			lastSpace = true
		}
	}
	return strings.TrimSpace(b.String())
}

// MatchDescriptor finds the best local candidate for a remote Descriptor.
// Exact SHA-256 matches take priority over probable metadata matches.
func MatchDescriptor(desc Descriptor, candidates []Candidate) MatchResult {
	wantHash := strings.ToLower(strings.TrimSpace(desc.SHA256))
	if wantHash != "" {
		for _, c := range candidates {
			if strings.ToLower(strings.TrimSpace(c.SHA256)) == wantHash {
				return MatchResult{Kind: MatchExact, Candidate: c}
			}
		}
	}

	wantTitle := NormalizeText(desc.Title)
	if wantTitle == "" {
		return MatchResult{Kind: MatchNone}
	}
	wantArtist := NormalizeText(desc.Artist)
	wantAlbum := NormalizeText(desc.Album)

	for _, c := range candidates {
		if NormalizeText(c.Title) != wantTitle {
			continue
		}
		if wantArtist != "" && NormalizeText(c.Artist) != wantArtist {
			continue
		}
		if wantAlbum != "" && NormalizeText(c.Album) != "" && NormalizeText(c.Album) != wantAlbum {
			continue
		}
		if desc.DurationMS > 0 && c.DurationMS > 0 {
			diff := math.Abs(float64(desc.DurationMS - c.DurationMS))
			if diff > 1000 {
				continue
			}
		}
		if desc.Size > 0 && c.Size > 0 {
			diff := math.Abs(float64(desc.Size - c.Size))
			// Allow up to 10% or 512 KiB size difference for tag/cover variance.
			limit := math.Max(float64(desc.Size)*0.10, 512*1024)
			if diff > limit {
				continue
			}
		}
		return MatchResult{Kind: MatchProbable, Candidate: c}
	}
	return MatchResult{Kind: MatchNone}
}
