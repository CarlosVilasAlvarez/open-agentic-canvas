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

const (
	minSide = 40
	maxSide = 40000
)

var presets = []struct {
	name          string
	width, height int // height 0 grows with the content
}{
	{"phone", 390, 844}, {"phone-small", 360, 640}, {"tablet", 820, 1180}, {"laptop", 1280, 800},
	{"desktop", 1440, 900}, {"wide", 1920, 1080}, {"page", 1280, 0}, {"a4", 794, 1123}, {"a4-flow", 794, 0},
	{"letter", 816, 1056}, {"letter-flow", 816, 0}, {"square", 1080, 1080}, {"story", 1080, 1920},
	{"social", 1200, 630},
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

func side(digits string) (int, bool) {
	n, err := strconv.Atoi(digits)
	return n, err == nil && n >= minSide && n <= maxSide
}
