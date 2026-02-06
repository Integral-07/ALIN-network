package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/alin-project/alin/internal/attacker"
)

// Attack types
type AttackType int

const (
	AttackTrafficAnalysis AttackType = iota
	AttackTiming
	AttackReplay
	AttackSybil
	AttackBruteForce
)

func (a AttackType) String() string {
	return []string{
		"Traffic Analysis",
		"Timing Attack",
		"Replay Attack",
		"Sybil Attack",
		"Brute Force",
	}[a]
}

func (a AttackType) Description() string {
	return []string{
		"Monitor network traffic patterns to identify communication relationships",
		"Measure timing differences to correlate entry and exit traffic",
		"Capture and replay encrypted packets to test circuit integrity",
		"Inject malicious nodes to control parts of the network",
		"Attempt to break encryption through exhaustive key search",
	}[a]
}

// Attack phases
type AttackPhase int

const (
	PhaseIdle AttackPhase = iota
	PhaseConnecting
	PhaseRecon
	PhaseExecute
	PhaseAnalyze
	PhaseComplete
)

func (p AttackPhase) String() string {
	return []string{"IDLE", "CONNECTING", "RECON", "EXECUTE", "ANALYZE", "COMPLETE"}[p]
}

// Colors
var (
	colorRed     = lipgloss.Color("#ff0000")
	colorGreen   = lipgloss.Color("#00ff00")
	colorYellow  = lipgloss.Color("#ffff00")
	colorCyan    = lipgloss.Color("#00ffff")
	colorDim     = lipgloss.Color("#666666")

	titleStyle = lipgloss.NewStyle().
			Foreground(colorRed).
			Bold(true)

	selectedStyle = lipgloss.NewStyle().
			Foreground(colorRed).
			Background(lipgloss.Color("#330000")).
			Bold(true)

	normalStyle = lipgloss.NewStyle().
			Foreground(colorDim)

	successStyle = lipgloss.NewStyle().
			Foreground(colorGreen)

	warningStyle = lipgloss.NewStyle().
			Foreground(colorYellow)

	dangerStyle = lipgloss.NewStyle().
			Foreground(colorRed)

	cyanStyle = lipgloss.NewStyle().
			Foreground(colorCyan)

	boxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("#ff3333")).
			Padding(0, 1)
)

// LogEntry for display
type LogEntry struct {
	Time    time.Time
	Level   string
	Message string
}

// Model for the attacker dashboard
type Model struct {
	width        int
	height       int
	ready        bool
	directoryURL string
	duration     time.Duration

	// Attacker instance
	attacker *attacker.Attacker

	// Menu state
	menuMode     bool
	selectedType AttackType

	// Attack state
	phase       AttackPhase
	spinner     spinner.Model
	progressBar progress.Model

	// Data (thread-safe)
	logsMu  sync.RWMutex
	logs    []LogEntry
	packets []attacker.CapturedPacket
	result  *attacker.AttackResult

	// Metrics
	packetsCapt int
	bytesCapt   int
	nodesFound  int
	keysAttempt int64
	sybilNodes  int
}

func NewModel(directoryURL string, duration time.Duration) *Model {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(colorRed)

	p := progress.New(progress.WithDefaultGradient())

	atk := attacker.NewAttacker(directoryURL)

	return &Model{
		directoryURL: directoryURL,
		duration:     duration,
		attacker:     atk,
		menuMode:     true,
		spinner:      s,
		progressBar:  p,
		logs:         make([]LogEntry, 0),
		packets:      make([]attacker.CapturedPacket, 0),
	}
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		tea.EnterAltScreen,
		m.spinner.Tick,
	)
}

// Messages
type tickMsg struct{}
type attackLogMsg LogEntry
type attackPacketMsg attacker.CapturedPacket
type attackCompleteMsg struct {
	result *attacker.AttackResult
}
type keysAttemptedMsg int64
type nodesFoundMsg int
type phaseChangeMsg AttackPhase

func tick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(t time.Time) tea.Msg {
		return tickMsg{}
	})
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			if m.attacker != nil {
				m.attacker.Stop()
			}
			return m, tea.Quit
		case "up", "k":
			if m.menuMode && m.selectedType > 0 {
				m.selectedType--
			}
		case "down", "j":
			if m.menuMode && m.selectedType < AttackBruteForce {
				m.selectedType++
			}
		case "enter":
			if m.menuMode {
				m.menuMode = false
				m.phase = PhaseConnecting
				m.logs = nil
				m.packets = nil
				m.result = nil
				m.packetsCapt = 0
				m.bytesCapt = 0
				m.keysAttempt = 0
				m.sybilNodes = 0
				m.nodesFound = 0
				cmds = append(cmds, m.startAttack(), tick())
			}
		case "esc":
			if !m.menuMode && m.phase != PhaseComplete {
				if m.attacker != nil {
					m.attacker.Stop()
				}
				m.menuMode = true
				m.phase = PhaseIdle
			}
		case "r":
			if m.phase == PhaseComplete {
				m.menuMode = true
				m.phase = PhaseIdle
				m.attacker = attacker.NewAttacker(m.directoryURL)
			}
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.progressBar.Width = msg.Width - 20
		m.ready = true

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		cmds = append(cmds, cmd)

	case tickMsg:
		if m.phase != PhaseIdle && m.phase != PhaseComplete {
			cmds = append(cmds, tick())
		}

	case attackLogMsg:
		m.logsMu.Lock()
		m.logs = append(m.logs, LogEntry(msg))
		if len(m.logs) > 50 {
			m.logs = m.logs[len(m.logs)-50:]
		}
		m.logsMu.Unlock()

	case attackPacketMsg:
		m.packets = append(m.packets, attacker.CapturedPacket(msg))
		m.packetsCapt++
		m.bytesCapt += msg.Size

	case keysAttemptedMsg:
		m.keysAttempt = int64(msg)

	case nodesFoundMsg:
		m.nodesFound = int(msg)

	case phaseChangeMsg:
		m.phase = AttackPhase(msg)

	case attackCompleteMsg:
		m.result = msg.result
		m.phase = PhaseComplete
	}

	return m, tea.Batch(cmds...)
}

func (m *Model) startAttack() tea.Cmd {
	return func() tea.Msg {
		// Collect logs and add them to model directly (thread-safe)
		var collectedLogs []LogEntry
		addLog := func(level, message string) {
			collectedLogs = append(collectedLogs, LogEntry{
				Time:    time.Now(),
				Level:   level,
				Message: message,
			})
		}

		addLog("INFO", "Connecting to directory server...")

		// Fetch nodes
		if err := m.attacker.FetchNodes(); err != nil {
			addLog("ERROR", fmt.Sprintf("Failed to connect: %v", err))
			// Copy logs to model
			m.logsMu.Lock()
			m.logs = append(m.logs, collectedLogs...)
			m.logsMu.Unlock()
			return attackCompleteMsg{result: &attacker.AttackResult{
				Success:     false,
				Description: fmt.Sprintf("Failed to connect to network: %v", err),
			}}
		}

		nodes := m.attacker.GetNodes()
		m.nodesFound = len(nodes)
		addLog("INFO", fmt.Sprintf("Found %d nodes in network", len(nodes)))

		if len(nodes) == 0 {
			m.logsMu.Lock()
			m.logs = append(m.logs, collectedLogs...)
			m.logsMu.Unlock()
			return attackCompleteMsg{result: &attacker.AttackResult{
				Success:     false,
				Description: "No nodes found in network. Is the network running?",
				Mitigation:  "Start the ALIN network with: make docker-up",
			}}
		}

		// Set up callbacks for real-time updates
		m.attacker.OnLog = func(level, message string) {
			m.logsMu.Lock()
			m.logs = append(m.logs, LogEntry{
				Time:    time.Now(),
				Level:   level,
				Message: message,
			})
			m.logsMu.Unlock()
		}

		m.attacker.OnPacket = func(pkt attacker.CapturedPacket) {
			m.packets = append(m.packets, pkt)
			m.packetsCapt++
			m.bytesCapt += pkt.Size
		}

		addLog("ATTACK", fmt.Sprintf("Executing %s attack...", m.selectedType))

		// Copy initial logs
		m.logsMu.Lock()
		m.logs = append(m.logs, collectedLogs...)
		m.logsMu.Unlock()

		var result *attacker.AttackResult
		var err error

		switch m.selectedType {
		case AttackTrafficAnalysis:
			result, err = m.attacker.ExecuteTrafficAnalysis(m.duration)

		case AttackTiming:
			result, err = m.attacker.ExecuteTimingAttack(m.duration)

		case AttackReplay:
			result, err = m.attacker.ExecuteReplayAttack(m.duration)

		case AttackSybil:
			m.attacker.OnLog("ATTACK", "Injecting Sybil nodes...")
			for i := 1; i <= 5; i++ {
				nodeID := fmt.Sprintf("SYBIL-%d", i)
				addr := fmt.Sprintf("127.0.0.1:%d", 19000+i)
				m.attacker.InjectSybilNode(nodeID, addr)
				m.sybilNodes++
			}
			result, err = m.attacker.ExecuteTrafficAnalysis(m.duration)
			if result != nil {
				result.Description = fmt.Sprintf("Injected %d Sybil nodes. %s", m.sybilNodes, result.Description)
				result.Mitigation = "Implement node reputation system and rate limiting"
			}

		case AttackBruteForce:
			result, err = m.attacker.ExecuteBruteForce(m.duration, func(attempts int64) {
				m.keysAttempt = attempts
			})
		}

		if err != nil {
			m.attacker.OnLog("ERROR", err.Error())
			return attackCompleteMsg{result: &attacker.AttackResult{
				Success:     false,
				Description: fmt.Sprintf("Attack failed: %v", err),
			}}
		}

		return attackCompleteMsg{result: result}
	}
}

func (m *Model) View() string {
	if !m.ready {
		return "Loading..."
	}

	var sections []string

	// Header
	header := renderHeader()
	sections = append(sections, header)

	// Connection info
	connInfo := normalStyle.Render(fmt.Sprintf("Target: %s | Duration: %v", m.directoryURL, m.duration))
	sections = append(sections, connInfo)

	if m.menuMode {
		sections = append(sections, m.renderMenu())
	} else {
		sections = append(sections, m.renderAttackView())
	}

	// Help
	var help string
	if m.menuMode {
		help = normalStyle.Render("[↑↓] Select  [Enter] Start Attack  [Q] Quit")
	} else if m.phase == PhaseComplete {
		help = normalStyle.Render("[R] Return to Menu  [Q] Quit")
	} else {
		help = normalStyle.Render("[ESC] Abort Attack  [Q] Quit")
	}
	sections = append(sections, help)

	return lipgloss.JoinVertical(lipgloss.Left, sections...)
}

func renderHeader() string {
	logo := `
   ▄▀█ ▀█▀ ▀█▀ ▄▀█ █▀▀ █▄▀   █▀ █ █▀▄▀█ █░█ █░░ ▄▀█ ▀█▀ █▀█ █▀█
   █▀█ ░█░ ░█░ █▀█ █▄▄ █░█   ▄█ █ █░▀░█ █▄█ █▄▄ █▀█ ░█░ █▄█ █▀▄`
	return dangerStyle.Render(logo) + "\n"
}

func (m *Model) renderMenu() string {
	title := titleStyle.Render("SELECT ATTACK TYPE")

	var items []string
	for i := AttackTrafficAnalysis; i <= AttackBruteForce; i++ {
		style := normalStyle
		prefix := "  "
		if i == m.selectedType {
			style = selectedStyle
			prefix = "▶ "
		}

		item := fmt.Sprintf("%s[%d] %s", prefix, i+1, i.String())
		desc := fmt.Sprintf("     %s", i.Description())
		items = append(items, style.Render(item))
		items = append(items, normalStyle.Render(desc))
		items = append(items, "")
	}

	content := title + "\n\n" + strings.Join(items, "\n")
	return boxStyle.Width(m.width - 4).Render(content)
}

func (m *Model) renderAttackView() string {
	contentWidth := m.width - 4

	// Status bar
	status := m.renderStatus(contentWidth)

	// Split view: Logs on left, Stats on right
	leftWidth := contentWidth * 60 / 100
	rightWidth := contentWidth - leftWidth - 3

	logs := m.renderLogs(leftWidth)
	stats := m.renderStats(rightWidth)
	mainView := lipgloss.JoinHorizontal(lipgloss.Top, logs, "  ", stats)

	// Captured packets
	packets := m.renderPackets(contentWidth)

	// Result (if complete)
	var result string
	if m.result != nil {
		result = m.renderResult(contentWidth)
	}

	sections := []string{status, mainView, packets}
	if result != "" {
		sections = append(sections, result)
	}

	return lipgloss.JoinVertical(lipgloss.Left, sections...)
}

func (m *Model) renderStatus(width int) string {
	attackName := dangerStyle.Render(m.selectedType.String())

	phaseStyle := warningStyle
	if m.phase == PhaseComplete {
		if m.result != nil && m.result.Success {
			phaseStyle = dangerStyle
		} else {
			phaseStyle = successStyle
		}
	}
	phase := phaseStyle.Render(fmt.Sprintf("[%s]", m.phase))

	var progressStr string
	if m.phase != PhaseIdle && m.phase != PhaseComplete {
		progressStr = m.spinner.View() + " Running..."
	}

	line1 := fmt.Sprintf("Attack: %s  Phase: %s  Nodes: %d", attackName, phase, m.nodesFound)
	line2 := progressStr

	content := line1 + "\n" + line2
	return boxStyle.Width(width).Render(content)
}

func (m *Model) renderLogs(width int) string {
	title := titleStyle.Render("[ATTACK LOG]")

	m.logsMu.RLock()
	logs := append([]LogEntry{}, m.logs...)
	m.logsMu.RUnlock()

	var lines []string
	start := 0
	if len(logs) > 10 {
		start = len(logs) - 10
	}

	for _, log := range logs[start:] {
		ts := normalStyle.Render(log.Time.Format("15:04:05"))

		var levelStyle lipgloss.Style
		switch log.Level {
		case "INFO":
			levelStyle = cyanStyle
		case "WARN":
			levelStyle = warningStyle
		case "ATTACK":
			levelStyle = dangerStyle
		case "SUCCESS":
			levelStyle = successStyle
		case "ERROR":
			levelStyle = dangerStyle
		default:
			levelStyle = normalStyle
		}

		level := levelStyle.Render(fmt.Sprintf("%-7s", log.Level))
		msg := normalStyle.Render(truncate(log.Message, width-25))
		lines = append(lines, fmt.Sprintf("%s %s %s", ts, level, msg))
	}

	if len(lines) == 0 {
		lines = append(lines, normalStyle.Render("Waiting..."))
	}

	content := strings.Join(lines, "\n")
	return boxStyle.Width(width).Height(12).Render(title + "\n" + content)
}

func (m *Model) renderStats(width int) string {
	title := titleStyle.Render("[STATISTICS]")

	lines := []string{
		fmt.Sprintf("Packets Captured: %s", warningStyle.Render(fmt.Sprintf("%d", m.packetsCapt))),
		fmt.Sprintf("Bytes Captured:   %s", warningStyle.Render(formatBytes(m.bytesCapt))),
		fmt.Sprintf("Nodes Found:      %s", cyanStyle.Render(fmt.Sprintf("%d", m.nodesFound))),
		"",
	}

	switch m.selectedType {
	case AttackBruteForce:
		lines = append(lines, fmt.Sprintf("Keys Attempted:   %s", dangerStyle.Render(formatNumber(m.keysAttempt))))
	case AttackSybil:
		lines = append(lines, fmt.Sprintf("Sybil Nodes:      %s", dangerStyle.Render(fmt.Sprintf("%d", m.sybilNodes))))
	}

	content := strings.Join(lines, "\n")
	return boxStyle.Width(width).Height(12).Render(title + "\n" + content)
}

func (m *Model) renderPackets(width int) string {
	title := titleStyle.Render("[CAPTURED PACKETS]")

	var lines []string
	start := 0
	if len(m.packets) > 5 {
		start = len(m.packets) - 5
	}

	for _, pkt := range m.packets[start:] {
		hexData := ""
		if len(pkt.Data) >= 8 {
			hexData = fmt.Sprintf("%x", pkt.Data[:8])
		}
		line := fmt.Sprintf("%s  %s  %4dB  %v  %s",
			normalStyle.Render(pkt.Timestamp.Format("15:04:05.000")),
			warningStyle.Render(fmt.Sprintf("%-15s", pkt.Destination)),
			pkt.Size,
			pkt.Latency.Round(time.Millisecond),
			normalStyle.Render(hexData))
		lines = append(lines, line)
	}

	if len(lines) == 0 {
		lines = append(lines, normalStyle.Render("No packets captured yet..."))
	}

	content := strings.Join(lines, "\n")
	return boxStyle.Width(width).Render(title + "\n" + content)
}

func (m *Model) renderResult(width int) string {
	var title string
	var borderColor lipgloss.Color

	if m.result.Success {
		title = dangerStyle.Render("⚠ VULNERABILITY FOUND ⚠")
		borderColor = colorRed
	} else {
		title = successStyle.Render("✓ ATTACK DEFENDED ✓")
		borderColor = colorGreen
	}

	lines := []string{
		title,
		"",
		normalStyle.Render(m.result.Description),
		"",
	}

	if m.result.Confidence > 0 {
		lines = append(lines, fmt.Sprintf("Confidence: %s", renderConfidenceBar(m.result.Confidence)))
	}

	if len(m.result.DataLeaked) > 0 {
		lines = append(lines, warningStyle.Render("Data Leaked:"))
		for _, d := range m.result.DataLeaked {
			lines = append(lines, fmt.Sprintf("  • %s", d))
		}
	}

	if m.result.Mitigation != "" {
		lines = append(lines, "")
		lines = append(lines, fmt.Sprintf("Mitigation: %s", successStyle.Render(m.result.Mitigation)))
	}

	if !m.result.StartTime.IsZero() {
		duration := m.result.EndTime.Sub(m.result.StartTime)
		lines = append(lines, fmt.Sprintf("Duration: %v", duration.Round(time.Millisecond)))
	}

	content := strings.Join(lines, "\n")
	resultBox := lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(borderColor).
		Padding(1, 2).
		Width(width).
		Render(content)

	return resultBox
}

func renderConfidenceBar(conf float64) string {
	width := 20
	filled := int(conf * float64(width))
	bar := ""
	for i := 0; i < width; i++ {
		if i < filled {
			bar += dangerStyle.Render("█")
		} else {
			bar += normalStyle.Render("░")
		}
	}
	return fmt.Sprintf("%s %.0f%%", bar, conf*100)
}

func formatBytes(b int) string {
	if b < 1024 {
		return fmt.Sprintf("%dB", b)
	} else if b < 1024*1024 {
		return fmt.Sprintf("%.1fKB", float64(b)/1024)
	}
	return fmt.Sprintf("%.1fMB", float64(b)/(1024*1024))
}

func formatNumber(n int64) string {
	if n < 1000 {
		return fmt.Sprintf("%d", n)
	} else if n < 1000000 {
		return fmt.Sprintf("%.1fK", float64(n)/1000)
	} else if n < 1000000000 {
		return fmt.Sprintf("%.1fM", float64(n)/1000000)
	}
	return fmt.Sprintf("%.1fB", float64(n)/1000000000)
}

func truncate(s string, maxLen int) string {
	if maxLen <= 3 {
		return s
	}
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}

func main() {
	directoryURL := flag.String("directory", "http://localhost:8080", "Directory server URL")
	duration := flag.Duration("duration", 10*time.Second, "Attack duration")
	headless := flag.Bool("headless", false, "Run in headless mode (no TUI)")
	attackType := flag.Int("attack", -1, "Attack type (0=Traffic, 1=Timing, 2=Replay, 3=Sybil, 4=BruteForce)")
	flag.Parse()

	// Allow environment variable override
	if envDir := os.Getenv("DIRECTORY_URL"); envDir != "" && *directoryURL == "http://localhost:8080" {
		*directoryURL = envDir
	}

	if *headless {
		runHeadless(*directoryURL, *duration, *attackType)
		return
	}

	model := NewModel(*directoryURL, *duration)
	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runHeadless(directoryURL string, duration time.Duration, attackType int) {
	fmt.Println("╔═══════════════════════════════════════════════╗")
	fmt.Println("║  ALIN ATTACK SIMULATOR - HEADLESS MODE        ║")
	fmt.Println("╚═══════════════════════════════════════════════╝")
	fmt.Println()

	att := attacker.NewAttacker(directoryURL)

	// Set up logging
	att.OnLog = func(level, message string) {
		timestamp := time.Now().Format("15:04:05")
		fmt.Printf("[%s] %-6s %s\n", timestamp, level, message)
	}

	// Fetch nodes
	if err := att.FetchNodes(); err != nil {
		fmt.Printf("ERROR: Failed to fetch nodes: %v\n", err)
		os.Exit(1)
	}

	nodes := att.GetNodes()
	fmt.Printf("\nDiscovered %d nodes:\n", len(nodes))
	for _, n := range nodes {
		fmt.Printf("  - %s (%s) at %s\n", n.ID, n.NodeType, n.Address)
	}
	fmt.Println()

	// Run attacks
	attacks := []struct {
		name string
		run  func() (*attacker.AttackResult, error)
	}{
		{"Traffic Analysis", func() (*attacker.AttackResult, error) { return att.ExecuteTrafficAnalysis(duration) }},
		{"Timing Attack", func() (*attacker.AttackResult, error) { return att.ExecuteTimingAttack(duration) }},
		{"Replay Attack", func() (*attacker.AttackResult, error) { return att.ExecuteReplayAttack(duration) }},
	}

	// If specific attack type requested
	if attackType >= 0 && attackType < len(attacks) {
		attacks = attacks[attackType : attackType+1]
	}

	for _, a := range attacks {
		fmt.Printf("═══════════════════════════════════════════════\n")
		fmt.Printf("EXECUTING: %s\n", a.name)
		fmt.Printf("Duration: %v\n", duration)
		fmt.Printf("═══════════════════════════════════════════════\n")

		result, err := a.run()
		if err != nil {
			fmt.Printf("ERROR: %v\n", err)
			continue
		}

		fmt.Printf("\nRESULTS:\n")
		fmt.Printf("  Success: %v\n", result.Success)
		fmt.Printf("  Confidence: %.2f%%\n", result.Confidence*100)
		fmt.Printf("  Description: %s\n", result.Description)
		if len(result.DataLeaked) > 0 {
			fmt.Printf("  Data Leaked:\n")
			for _, d := range result.DataLeaked {
				fmt.Printf("    - %s\n", d)
			}
		}
		fmt.Printf("  Mitigation: %s\n", result.Mitigation)
		fmt.Println()
	}

	fmt.Println("Attack simulation complete.")
}
