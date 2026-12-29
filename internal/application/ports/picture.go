package ports

// Picture is an image that an operation returns.
type Picture struct {
	Name string `json:"name"`
	MIME string `json:"mime"`
	Data []byte `json:"-"`
	// Path is where it was saved, relative to the project.
	Path string `json:"path,omitempty"`
}
