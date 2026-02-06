package styles

import (
	"github.com/charmbracelet/lipgloss"
)

// Hacker-style color palette
var (
	// Primary colors
	ColorPrimary    = lipgloss.Color("#00ff00") // Matrix green
	ColorSecondary  = lipgloss.Color("#00ffff") // Cyan
	ColorAccent     = lipgloss.Color("#ff00ff") // Magenta
	ColorWarning    = lipgloss.Color("#ffff00") // Yellow
	ColorError      = lipgloss.Color("#ff0000") // Red
	ColorDim        = lipgloss.Color("#666666") // Dim gray
	ColorBg         = lipgloss.Color("#0a0a0a") // Near black
	ColorBgAlt      = lipgloss.Color("#1a1a1a") // Slightly lighter
	ColorBorder     = lipgloss.Color("#333333") // Border gray
	ColorHighlight  = lipgloss.Color("#003300") // Dark green highlight
)

// Text styles
var (
	TextPrimary = lipgloss.NewStyle().
			Foreground(ColorPrimary)

	TextSecondary = lipgloss.NewStyle().
			Foreground(ColorSecondary)

	TextAccent = lipgloss.NewStyle().
			Foreground(ColorAccent)

	TextWarning = lipgloss.NewStyle().
			Foreground(ColorWarning)

	TextError = lipgloss.NewStyle().
			Foreground(ColorError)

	TextDim = lipgloss.NewStyle().
		Foreground(ColorDim)

	TextBold = lipgloss.NewStyle().
			Foreground(ColorPrimary).
			Bold(true)

	TextHighlight = lipgloss.NewStyle().
			Foreground(ColorPrimary).
			Background(ColorHighlight)
)

// Box styles
var (
	BoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorBorder).
			Padding(0, 1)

	BoxStyleActive = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorPrimary).
			Padding(0, 1)

	HeaderStyle = lipgloss.NewStyle().
			Foreground(ColorSecondary).
			Bold(true).
			Padding(0, 1)
)

// Status indicators
var (
	StatusOnline = lipgloss.NewStyle().
			Foreground(ColorPrimary).
			Render("●")

	StatusOffline = lipgloss.NewStyle().
			Foreground(ColorError).
			Render("●")

	StatusPending = lipgloss.NewStyle().
			Foreground(ColorWarning).
			Render("●")
)

// Progress bar styles
func ProgressBar(percent float64, width int) string {
	filled := int(float64(width) * percent)
	if filled > width {
		filled = width
	}
	if filled < 0 {
		filled = 0
	}

	bar := ""
	for i := 0; i < width; i++ {
		if i < filled {
			bar += TextPrimary.Render("█")
		} else {
			bar += TextDim.Render("░")
		}
	}
	return bar
}

// Badge styles
func Badge(text string, color lipgloss.Color) string {
	return lipgloss.NewStyle().
		Foreground(ColorBg).
		Background(color).
		Padding(0, 1).
		Render(text)
}

func BadgeSuccess(text string) string {
	return Badge(text, ColorPrimary)
}

func BadgeInfo(text string) string {
	return Badge(text, ColorSecondary)
}

func BadgeWarning(text string) string {
	return Badge(text, ColorWarning)
}

func BadgeError(text string) string {
	return Badge(text, ColorError)
}

// ASCII Art Logo
const Logo = `
 ▄▄▄       ██▓     ██▓ ███▄    █     ███▄    █ ▓█████▄▄▄█████▓
▒████▄    ▓██▒    ▓██▒ ██ ▀█   █     ██ ▀█   █ ▓█   ▀▓  ██▒ ▓▒
▒██  ▀█▄  ▒██░    ▒██▒▓██  ▀█ ██▒   ▓██  ▀█ ██▒▒███  ▒ ▓██░ ▒░
░██▄▄▄▄██ ▒██░    ░██░▓██▒  ▐▌██▒   ▓██▒  ▐▌██▒▒▓█  ▄░ ▓██▓ ░
 ▓█   ▓██▒░██████▒░██░▒██░   ▓██░   ▒██░   ▓██░░▒████▒ ▒██▒ ░
 ▒▒   ▓▒█░░ ▒░▓  ░░▓  ░ ▒░   ▒ ▒    ░ ▒░   ▒ ▒ ░░ ▒░ ░ ▒ ░░
  ▒   ▒▒ ░░ ░ ▒  ░ ▒ ░░ ░░   ░ ▒░   ░ ░░   ░ ▒░ ░ ░  ░   ░
  ░   ▒     ░ ░    ▒ ░   ░   ░ ░       ░   ░ ░    ░    ░
      ░  ░    ░  ░ ░           ░             ░    ░  ░        `

// Render logo with style
func RenderLogo() string {
	return TextPrimary.Render(Logo)
}

// Help bar at bottom
func HelpBar(keys []string) string {
	style := lipgloss.NewStyle().
		Foreground(ColorDim)

	keyStyle := lipgloss.NewStyle().
		Foreground(ColorSecondary).
		Bold(true)

	result := ""
	for i, key := range keys {
		if i > 0 {
			result += style.Render("  ")
		}
		// Parse [K]ey format
		if len(key) > 2 && key[0] == '[' {
			closeIdx := -1
			for j, c := range key {
				if c == ']' {
					closeIdx = j
					break
				}
			}
			if closeIdx > 0 {
				result += keyStyle.Render(key[1:closeIdx])
				result += style.Render(key[closeIdx+1:])
				continue
			}
		}
		result += style.Render(key)
	}
	return result
}
