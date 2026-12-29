package canvas

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// Size is a frame size in pixels. An automatic height is 0 and Auto is set.
type Size struct {
	Width, Height int
	Auto          bool
}

// Medium is where a design is meant to be seen.
type Medium int

// The media. A Picture has a set shape, such as a poster or a cover, and is shown whole.
const (
	Screen Medium = iota
	Paper
	Picture
)

// widestPhone is the width of the largest phones.
const widestPhone = 480

const (
	minSide = 40
	maxSide = 40000
)

var presets = []struct {
	name          string
	width, height int // height 0 grows with the content
	medium        Medium
}{
	{"phone", 390, 844, Screen}, {"phone-small", 360, 640, Screen}, {"tablet", 820, 1180, Screen},
	{"laptop", 1280, 800, Screen}, {"desktop", 1440, 900, Screen}, {"wide", 1920, 1080, Picture},
	{"page", 1280, 0, Screen}, {"a4", 794, 1123, Paper}, {"a4-flow", 794, 0, Paper},
	{"letter", 816, 1056, Paper}, {"letter-flow", 816, 0, Paper}, {"square", 1080, 1080, Picture},
	{"story", 1080, 1920, Picture}, {"social", 1200, 630, Picture},
}

var custom = regexp.MustCompile(`^(\d+)x(\d+|auto)$`)

// Presets returns the names of the preset sizes.
func Presets() []string {
	names := make([]string, len(presets))
	for i, p := range presets {
		names[i] = p.name
	}
	return names
}

// ParseSize reads a preset name, "<width>x<height>" or "<width>xauto".
func ParseSize(size string) (Size, error) {
	for _, p := range presets {
		if p.name == size {
			return Size{Width: p.width, Height: p.height, Auto: p.height == 0}, nil
		}
	}
	if m := custom.FindStringSubmatch(size); m != nil {
		width, okWidth := side(m[1])
		if m[2] == "auto" && okWidth {
			return Size{Width: width, Auto: true}, nil
		}
		height, okHeight := side(m[2])
		if okWidth && okHeight {
			return Size{Width: width, Height: height}, nil
		}
	}
	message := fmt.Sprintf("%q is not a size", size)
	fix := fmt.Sprintf("Use %s, or <width>x<height> or <width>xauto from %d to %d", strings.Join(Presets(), ", "), minSide, maxSide)
	return Size{}, fault.New(fault.Invalid, codeSize, message, fix)
}

// At is a window of another width onto the same design, with a usual height for it.
func (s Size) At(width int) Size {
	if width == s.Width {
		return s
	}
	switch at := (Size{Width: width, Height: 900}); {
	case width <= widestPhone:
		at.Height = 844
		return at
	case width > 1440:
		at.Height = width * 9 / 16
		return at
	default:
		return at
	}
}

// Medium says where a design of this size is meant to be seen. A size of its own is a screen when it
// grows with its content or has the shape of a phone.
func (s Size) Medium() Medium {
	for _, p := range presets {
		if p.width == s.Width && p.height == s.Height {
			return p.medium
		}
	}
	isPhone := s.Width >= 320 && s.Width <= widestPhone && 2*s.Height >= 3*s.Width
	if s.Auto || isPhone {
		return Screen
	}
	return Picture
}

func side(digits string) (int, bool) {
	n, err := strconv.Atoi(digits)
	return n, err == nil && n >= minSide && n <= maxSide
}
