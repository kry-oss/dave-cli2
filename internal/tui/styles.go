package tui

import "github.com/charmbracelet/lipgloss"

// Raw ANSI escape sequences used in modal rendering.
// Foreground-only resets (\033[39m) are preferred over full resets (\033[0m)
// so that lipgloss-managed background colours survive across the whole line.
const (
	fgMuted = "\033[38;2;136;136;136m" // colorMuted  #888888
	fgWhite = "\033[38;2;224;224;224m" // colorWhite  #E0E0E0
	fgBlue  = "\033[38;2;0;102;204m"   // colorBlue   #0066CC
	fgCyan  = "\033[38;2;0;191;255m"   // colorCyan   #00BFFF
	fgGreen = "\033[38;2;68;204;68m"   // colorGreen  #44CC44
	fgRed   = "\033[38;2;255;68;68m"   // colorRed    #FF4444
	fgReset = "\033[39m"               // reset foreground only
	bgDark  = "\033[48;2;26;26;46m"    // colorDark   #1A1A2E
	bgBlue  = "\033[48;2;0;102;204m"   // colorBlue   #0066CC
	bgBar   = "\033[48;2;22;33;62m"    // colorBar    #16213E
	bgRed   = "\033[48;2;153;0;0m"     // dark red (delete modal title)
)

var (
	colorBlack  = lipgloss.Color("#000000")
	colorBlue   = lipgloss.Color("#0066CC")
	colorDark   = lipgloss.Color("#1A1A2E")
	colorTabBg  = lipgloss.Color("#1F3B72") // inactive tab / tab bar background
	colorBar    = lipgloss.Color("#16213E")
	colorMuted  = lipgloss.Color("#888888")
	colorWhite  = lipgloss.Color("#E0E0E0")
	colorYellow = lipgloss.Color("#FFB300")
	colorCyan   = lipgloss.Color("#00BFFF")
	colorRed    = lipgloss.Color("#FF4444")
	colorGreen  = lipgloss.Color("#44CC44")

	styleHeader = lipgloss.NewStyle().
			Background(colorTabBg).
			Foreground(colorWhite).
			Bold(true).
			Padding(0, 2)

	styleStatusBar = lipgloss.NewStyle().
			Background(colorBar).
			Foreground(colorMuted).
			Padding(0, 2)

	styleSelectedRow = lipgloss.NewStyle().
				Background(colorBlue).
				Foreground(colorWhite).
				Bold(true).
				Padding(0, 2)

	styleRow = lipgloss.NewStyle().
			Foreground(colorWhite).
			Padding(0, 2)

	styleDimRow = lipgloss.NewStyle().
			Foreground(colorMuted).
			Padding(0, 2)

	styleSearchLabel = lipgloss.NewStyle().
				Foreground(colorMuted).
				Padding(0, 2)

	styleSearchBorder = lipgloss.NewStyle().
				Border(lipgloss.NormalBorder(), false, false, true, false).
				BorderForeground(colorBar).
				Padding(0, 0, 0, 0)

	styleLoginBox = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorBlue).
			Padding(2, 4).
			Width(56)

	styleTitle = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorBlue).
			Width(48).
			Align(lipgloss.Center)

	styleURL = lipgloss.NewStyle().
			Foreground(colorCyan).
			Underline(true)

	styleCode = lipgloss.NewStyle().
			Bold(true).
			Foreground(colorYellow).
			Background(colorDark).
			Padding(0, 1)

	styleError = lipgloss.NewStyle().
			Foreground(colorRed)

	styleInfo = lipgloss.NewStyle().
			Foreground(colorMuted)

	styleTabBar = lipgloss.NewStyle().
			Background(colorTabBg).
			Padding(0, 0)

	styleTab = lipgloss.NewStyle().
			Background(colorTabBg).
			Foreground(colorMuted).
			Padding(0, 1)

	styleTabActive = lipgloss.NewStyle().
			Background(colorBlack).
			Foreground(colorWhite).
			Bold(true).
			Padding(0, 1)

	styleUpdateBar = lipgloss.NewStyle().
			Background(colorYellow).
			Foreground(colorBlack).
			Bold(true).
			Padding(0, 2)
)
