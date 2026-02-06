package views

import (
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/alin-project/alin/internal/dashboard/styles"
)

// LogEntry represents a log entry
type LogEntry struct {
	Timestamp time.Time
	NodeID    string
	Action    string
	Details   string
	Status    string
	Duration  time.Duration
	CircuitID string
	Payload   []byte // Raw payload bytes for hex dump
}

// NodeStatus represents a node's status
type NodeStatus struct {
	ID           string
	Type         string
	Address      string
	Online       bool
	CPU          float64
	Memory       float64
	Circuits     int
	PubKeyShort  string // First 16 chars of public key
	SessionKey   string // Current session key (if any)
	CurrentStage string // Current processing stage
	CellsIn      uint64
	CellsOut     uint64
	LastLatency  time.Duration
}

// CircuitInfo represents active circuit info
type CircuitInfo struct {
	ID        string
	ShortID   string
	Status    string
	Layers    int
	MaxLayers int
	Hops      []string
	Created   time.Time
	Payload   []byte
	Direction string
}

// Metrics represents dashboard metrics
type Metrics struct {
	Latency    time.Duration
	Throughput float64 // req/s
	EncryptMs  float64
	InferenceS float64
}

// Model represents the dashboard model
type Model struct {
	width         int
	height        int
	logs          []LogEntry
	nodes         map[string]*NodeStatus // Node ID -> Status
	nodeOrder     []string               // Order of nodes for display
	circuit       *CircuitInfo
	metrics       Metrics
	logViewport   viewport.Model
	activePanel   int
	ready         bool
	pipelineStage int
	queueDepth    int
}

// Panel constants
const (
	PanelNetwork = iota
	PanelCircuit
	PanelLog
)

// Log panel fixed height
const LogPanelHeight = 12

// NewModel creates a new dashboard model
func NewModel() Model {
	return Model{
		logs:        make([]LogEntry, 0),
		nodes:       make(map[string]*NodeStatus),
		nodeOrder:   make([]string, 0),
		activePanel: PanelLog,
	}
}

// Init initializes the model
func (m Model) Init() tea.Cmd {
	return tea.Batch(
		tea.EnterAltScreen,
		tickCmd(),
	)
}

// TickMsg is sent periodically
type TickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg {
		return TickMsg(t)
	})
}

// Update handles messages
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "tab":
			m.activePanel = (m.activePanel + 1) % 3
		case "up", "k":
			m.logViewport.LineUp(1)
		case "down", "j":
			m.logViewport.LineDown(1)
		case "pgup":
			m.logViewport.HalfViewUp()
		case "pgdown":
			m.logViewport.HalfViewDown()
		case "home", "g":
			m.logViewport.GotoTop()
		case "end", "G":
			m.logViewport.GotoBottom()
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

		if !m.ready {
			m.logViewport = viewport.New(msg.Width-6, LogPanelHeight)
			m.logViewport.SetContent(m.renderLogContent())
			m.logViewport.YPosition = 0
			m.ready = true
		} else {
			m.logViewport.Width = msg.Width - 6
			m.logViewport.Height = LogPanelHeight
		}

	case TickMsg:
		cmds = append(cmds, tickCmd())
	}

	m.logViewport, cmd = m.logViewport.Update(msg)
	cmds = append(cmds, cmd)

	return m, tea.Batch(cmds...)
}

// View renders the dashboard
func (m Model) View() string {
	if !m.ready || m.width == 0 {
		return "Loading..."
	}

	var sections []string

	// Logo
	sections = append(sections, styles.RenderLogo())

	// Main content width
	contentWidth := m.width - 2

	// Packet Log Panel (top, full width)
	logPanel := m.renderPacketLog(contentWidth)
	sections = append(sections, logPanel)

	// Node Panels (horizontally arranged)
	nodePanel := m.renderNodePanels(contentWidth)
	sections = append(sections, nodePanel)

	// Help bar
	helpKeys := []string{"[Q]uit", "[↑↓]Scroll", "[G]Top", "[Shift+G]Bottom"}
	sections = append(sections, styles.HelpBar(helpKeys))

	return lipgloss.JoinVertical(lipgloss.Left, sections...)
}

func (m Model) renderPacketLog(width int) string {
	title := styles.HeaderStyle.Render("[PACKET LOG]")

	// Scroll info
	scrollPct := 0
	if m.logViewport.TotalLineCount() > 0 {
		scrollPct = int(m.logViewport.ScrollPercent() * 100)
	}
	scrollInfo := styles.TextDim.Render(fmt.Sprintf("[%d%%]", scrollPct))

	headerPadding := width - lipgloss.Width(title) - lipgloss.Width(scrollInfo) - 6
	if headerPadding < 0 {
		headerPadding = 0
	}
	header := lipgloss.JoinHorizontal(lipgloss.Top,
		title,
		strings.Repeat(" ", headerPadding),
		scrollInfo)

	// Viewport content
	viewportStyle := lipgloss.NewStyle().
		Width(width - 4).
		Height(LogPanelHeight)

	content := viewportStyle.Render(m.logViewport.View())

	box := styles.BoxStyle.Width(width - 2).Render(header + "\n" + content)
	return box
}

func (m Model) renderLogContent() string {
	if len(m.logs) == 0 {
		return styles.TextDim.Render("Waiting for packets...")
	}

	var lines []string
	for _, entry := range m.logs {
		// Timestamp
		ts := styles.TextDim.Render(entry.Timestamp.Format("15:04:05.000"))

		// Action with color
		actionStyle := styles.TextPrimary
		switch entry.Action {
		case "RECV":
			actionStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#00ff00"))
		case "DECRYPT":
			actionStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#00ffff"))
		case "ROUTE":
			actionStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#ffff00"))
		case "FORWARD":
			actionStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff9900"))
		case "SEND":
			actionStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff00ff"))
		case "INFER":
			actionStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff6600")).Bold(true)
		case "ERROR":
			actionStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0000"))
		}
		action := actionStyle.Render(fmt.Sprintf("%-8s", entry.Action))

		// Node ID
		nodeID := styles.TextSecondary.Render(fmt.Sprintf("%-10s", entry.NodeID))

		// Circuit ID (if available)
		circuitStr := ""
		if entry.CircuitID != "" {
			circuitStr = styles.TextDim.Render(fmt.Sprintf("[%s]", entry.CircuitID))
		}

		// Details
		details := entry.Details

		// Duration
		durationStr := ""
		if entry.Duration > 0 {
			durationStr = styles.TextPrimary.Render(fmt.Sprintf("(%v)", entry.Duration))
		}

		// Main log line
		line := fmt.Sprintf("%s %s %s %s %s %s", ts, action, nodeID, circuitStr, details, durationStr)
		lines = append(lines, line)

		// Hex dump of payload if available
		if len(entry.Payload) > 0 {
			hexStr := hex.EncodeToString(entry.Payload[:minInt(48, len(entry.Payload))])
			hexFormatted := formatHexLine(hexStr)
			lines = append(lines, styles.TextDim.Render("         "+hexFormatted))
		}
	}

	return strings.Join(lines, "\n")
}

func (m Model) renderNodePanels(width int) string {
	if len(m.nodeOrder) == 0 {
		box := styles.BoxStyle.Width(width - 2).Render(
			styles.HeaderStyle.Render("[NODES]") + "\n" +
				styles.TextDim.Render("No nodes connected"))
		return box
	}

	// Calculate width for each node panel
	numNodes := len(m.nodeOrder)
	if numNodes > 6 {
		numNodes = 6 // Max 6 nodes displayed
	}
	nodeWidth := (width - 4 - (numNodes-1)*2) / numNodes
	if nodeWidth < 25 {
		nodeWidth = 25
	}

	var nodePanels []string
	displayedNodes := m.nodeOrder
	if len(displayedNodes) > 6 {
		displayedNodes = displayedNodes[:6]
	}

	for _, nodeID := range displayedNodes {
		node, exists := m.nodes[nodeID]
		if !exists {
			continue
		}
		panel := m.renderSingleNodePanel(node, nodeWidth)
		nodePanels = append(nodePanels, panel)
	}

	// Join horizontally with spacing
	return lipgloss.JoinHorizontal(lipgloss.Top, nodePanels...)
}

func (m Model) renderSingleNodePanel(node *NodeStatus, width int) string {
	// Node type color
	typeColor := lipgloss.Color("#888888")
	switch node.Type {
	case "entry":
		typeColor = lipgloss.Color("#00ff00")
	case "relay":
		typeColor = lipgloss.Color("#ffff00")
	case "exit":
		typeColor = lipgloss.Color("#ff6600")
	}

	// Title with node type color
	title := lipgloss.NewStyle().
		Foreground(typeColor).
		Bold(true).
		Render(fmt.Sprintf("[%s]", strings.ToUpper(node.ID)))

	// Status indicator
	status := styles.StatusOnline
	statusText := "ACTIVE"
	if !node.Online {
		status = styles.StatusOffline
		statusText = "OFFLINE"
	}

	// Current processing stage
	stageStr := styles.TextDim.Render("IDLE")
	if node.CurrentStage != "" {
		stageStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("#00ffff"))
		stageStr = stageStyle.Render(fmt.Sprintf("[%s]", node.CurrentStage))
	}

	// Build content
	lines := []string{
		fmt.Sprintf("Status:  %s %s", status, statusText),
		fmt.Sprintf("Type:    %s", lipgloss.NewStyle().Foreground(typeColor).Render(node.Type)),
		fmt.Sprintf("Address: %s", styles.TextDim.Render(truncate(node.Address, width-12))),
		fmt.Sprintf("Stage:   %s", stageStr),
		"",
		styles.TextDim.Render("─ Keys ─"),
		fmt.Sprintf("PubKey:  %s", styles.TextSecondary.Render(truncate(node.PubKeyShort, 12)+"...")),
	}

	// Session key (if available)
	if node.SessionKey != "" {
		lines = append(lines, fmt.Sprintf("Session: %s", styles.TextAccent.Render(truncate(node.SessionKey, 12)+"...")))
	} else {
		lines = append(lines, fmt.Sprintf("Session: %s", styles.TextDim.Render("(none)")))
	}

	lines = append(lines, "")
	lines = append(lines, styles.TextDim.Render("─ Stats ─"))
	lines = append(lines, fmt.Sprintf("Cells:   ↓%d ↑%d", node.CellsIn, node.CellsOut))

	if node.LastLatency > 0 {
		lines = append(lines, fmt.Sprintf("Latency: %v", node.LastLatency))
	}

	content := strings.Join(lines, "\n")

	box := styles.BoxStyle.Width(width - 1).Render(title + "\n" + content)
	return box + " "
}

// Helper functions

func formatHexLine(hex string) string {
	var formatted string
	for i := 0; i < len(hex); i += 2 {
		if i > 0 {
			formatted += " "
		}
		end := i + 2
		if end > len(hex) {
			end = len(hex)
		}
		formatted += hex[i:end]
	}
	if len(hex) > 96 {
		formatted += "..."
	}
	return formatted
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Methods to update model state

// AddLog adds a log entry
func (m *Model) AddLog(entry LogEntry) {
	m.logs = append(m.logs, entry)
	// Keep last 200 entries
	if len(m.logs) > 200 {
		m.logs = m.logs[len(m.logs)-200:]
	}
	if m.ready {
		m.logViewport.SetContent(m.renderLogContent())
		m.logViewport.GotoBottom()
	}

	// Update node's current stage
	if entry.NodeID != "" {
		nodeID := strings.ToLower(entry.NodeID)
		if node, exists := m.nodes[nodeID]; exists {
			node.CurrentStage = entry.Action
			if entry.Duration > 0 {
				node.LastLatency = entry.Duration
			}
		}
	}
}

// SetNodes updates node status
func (m *Model) SetNodes(nodes []NodeStatus) {
	// Clear and rebuild
	m.nodes = make(map[string]*NodeStatus)
	m.nodeOrder = make([]string, 0)

	for i := range nodes {
		node := &nodes[i]
		nodeID := strings.ToLower(node.ID)
		m.nodes[nodeID] = node
		m.nodeOrder = append(m.nodeOrder, nodeID)
	}
}

// UpdateNode updates a single node's status
func (m *Model) UpdateNode(nodeID string, update func(*NodeStatus)) {
	nodeID = strings.ToLower(nodeID)
	if node, exists := m.nodes[nodeID]; exists {
		update(node)
	}
}

// SetCircuit updates active circuit
func (m *Model) SetCircuit(circuit *CircuitInfo) {
	m.circuit = circuit
}

// SetMetrics updates metrics
func (m *Model) SetMetrics(metrics Metrics) {
	m.metrics = metrics
}

// SetPipelineStage updates the active pipeline stage
func (m *Model) SetPipelineStage(stage int, queueDepth int) {
	if stage < 0 {
		stage = 0
	}
	if stage > 4 {
		stage = 4
	}
	m.pipelineStage = stage
	m.queueDepth = queueDepth
}
