// Package rendering looks at designs in a real browser: pictures, measured layout, problems a person
// would notice, and thumbnails for the viewer.
package rendering

import (
	"sync"
	"sync/atomic"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
)

const (
	thumbBytes   = 64 << 20
	measuresKept = 200
	checksKept   = 1000
	heightsKept  = 5000
	// preparedWidth is the smallest width that the viewer asks for.
	preparedWidth = 640
)

type Deps struct {
	Workspace Workspace
	Browser   ports.Browser
	BaseURL   func() string
	// Scripts is the inspect bundle that measures a page.
	Scripts    string
	Shots      Shots
	Files      Files
	Thumbnails Thumbnails
	// Report receives the errors of background work, which has no caller.
	Report func(error)
}

type Service struct {
	deps                   Deps
	measures               *cache[*Measurement]
	checks                 *cache[[]Finding]
	trials                 *cache[[]Finding]
	thumbs                 *cache[[]byte]
	heights                *cache[int]
	prepared               *cache[struct{}]
	watched                atomic.Bool
	unmeasured, unprepared *pending
	demand                 demand

	mutex    sync.Mutex
	onHeight []func(frameID string, height int)
}

func New(deps Deps) *Service {
	one := func(int) int { return 1 }
	return &Service{
		deps:       deps,
		measures:   newCache(measuresKept, func(*Measurement) int { return 1 }),
		checks:     newCache(checksKept, func([]Finding) int { return 1 }),
		trials:     newCache(checksKept, func([]Finding) int { return 1 }),
		thumbs:     newCache(thumbBytes, func(picture []byte) int { return len(picture) }),
		heights:    newCache(heightsKept, one),
		prepared:   newCache(heightsKept, func(struct{}) int { return 1 }),
		unmeasured: newPending(),
		unprepared: newPending(),
	}
}
