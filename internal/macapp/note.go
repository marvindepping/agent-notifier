package macapp

// Note is one notification as Agent Notifier.app posts it.
type Note struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Sound string `json:"sound"` // file name in the bundle or ~/Library/Sounds, "default", or ""
	Click string `json:"click"`
}
