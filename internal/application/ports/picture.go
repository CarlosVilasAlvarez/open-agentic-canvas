package ports

type Picture struct {
	Name string `json:"name"`
	MIME string `json:"mime"`
	Data []byte `json:"-"`
	// Path is relative to the project.
	Path string `json:"path,omitempty"`
}
