package ui

import (
	"io"
	"os"

	"github.com/atotto/clipboard"
	osc52 "github.com/aymanbagabas/go-osc52/v2"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/anlakii/spotui/internal/ui/msg"
)

// clipboardWriter is where OSC 52 sequences go; replaced in tests.
var clipboardWriter io.Writer = os.Stderr

// nativeClipboard writes to the system clipboard; replaced in tests.
var nativeClipboard = clipboard.WriteAll

// copyToClipboard copies text with the native clipboard when available
// and always emits an OSC 52 sequence, which also works over SSH and in
// tmux (when allowed by the terminal).
func copyToClipboard(text string) tea.Cmd {
	if text == "" {
		return nil
	}
	return func() tea.Msg {
		nativeErr := nativeClipboard(text)
		seq := osc52.New(text)
		if os.Getenv("TMUX") != "" {
			seq = seq.Tmux()
		} else if t := os.Getenv("TERM"); len(t) >= 6 && t[:6] == "screen" {
			seq = seq.Screen()
		}
		_, oscErr := seq.WriteTo(clipboardWriter)
		if nativeErr != nil && oscErr != nil {
			return msg.ErrMsg{Op: "copy to clipboard", Err: nativeErr}
		}
		return msg.ToastMsg{Level: msg.ToastSuccess, Text: "Copied link to clipboard"}
	}
}
