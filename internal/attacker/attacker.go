package attacker

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/alin-project/alin/internal/crypto"
	"github.com/alin-project/alin/internal/protocol"
)

// AttackType represents different attack types
type AttackType int

const (
	AttackTrafficAnalysis AttackType = iota
	AttackTiming
	AttackReplay
	AttackSybil
	AttackBruteForce
	AttackCorrelation
)

func (a AttackType) String() string {
	return []string{
		"Traffic Analysis",
		"Timing Attack",
		"Replay Attack",
		"Sybil Attack",
		"Brute Force",
		"Correlation Attack",
	}[a]
}

// CapturedPacket represents an intercepted packet
type CapturedPacket struct {
	Timestamp   time.Time
	Source      string
	Destination string
	Size        int
	Data        []byte
	CircuitID   string
	CellType    string
	Latency     time.Duration
}

// TimingMeasurement for timing attacks
type TimingMeasurement struct {
	NodeID    string
	Timestamp time.Time
	Latency   time.Duration
	Direction string // "in" or "out"
}

// AttackResult holds the result of an attack
type AttackResult struct {
	Success       bool
	Confidence    float64
	Description   string
	DataLeaked    []string
	Correlations  []Correlation
	Mitigation    string
	StartTime     time.Time
	EndTime       time.Time
}

// Correlation represents a detected correlation
type Correlation struct {
	Source     string
	Target     string
	Confidence float64
	Evidence   string
}

// Attacker performs attacks against the ALIN network
type Attacker struct {
	directoryURL string
	nodes        []*crypto.NodeInfo

	// Captured data
	packets      []CapturedPacket
	timings      []TimingMeasurement
	packetsMu    sync.RWMutex

	// Listeners for traffic analysis
	listeners    map[string]net.Listener
	listenersMu  sync.RWMutex

	// Callbacks
	OnPacket     func(CapturedPacket)
	OnTiming     func(TimingMeasurement)
	OnLog        func(level, message string)

	// State
	running      bool
	stopCh       chan struct{}
}

// NewAttacker creates a new attacker instance
func NewAttacker(directoryURL string) *Attacker {
	return &Attacker{
		directoryURL: directoryURL,
		packets:      make([]CapturedPacket, 0),
		timings:      make([]TimingMeasurement, 0),
		listeners:    make(map[string]net.Listener),
		stopCh:       make(chan struct{}),
	}
}

// Docker to localhost address mapping (used when running on host)
var dockerToLocalhost = map[string]string{
	"entry-1:9000": "localhost:9001",
	"entry-2:9000": "localhost:9002",
	"relay-1:9000": "localhost:9011",
	"relay-2:9000": "localhost:9012",
	"exit-1:9000":  "localhost:9021",
	"exit-2:9000":  "localhost:9022",
}

// isRunningInDocker checks if we're running inside a Docker container
func isRunningInDocker() bool {
	// Check for /.dockerenv file or DOCKER_CONTAINER env var
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}
	return os.Getenv("DOCKER_CONTAINER") != ""
}

// normalizeAddress converts Docker internal addresses to localhost when running locally
func normalizeAddress(addr string) string {
	// If running inside Docker, don't translate addresses
	if isRunningInDocker() {
		return addr
	}
	// Check if it's a Docker internal address
	if mapped, ok := dockerToLocalhost[addr]; ok {
		return mapped
	}
	// Add localhost if address starts with ':'
	if len(addr) > 0 && addr[0] == ':' {
		return "localhost" + addr
	}
	return addr
}

// FetchNodes gets node information from the directory
func (a *Attacker) FetchNodes() error {
	if a.OnLog != nil {
		a.OnLog("INFO", fmt.Sprintf("Fetching nodes from %s", a.directoryURL))
	}

	resp, err := http.Get(a.directoryURL + "/nodes")
	if err != nil {
		return fmt.Errorf("failed to fetch nodes: %w", err)
	}
	defer resp.Body.Close()

	var nodesData []map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&nodesData); err != nil {
		return fmt.Errorf("failed to decode nodes: %w", err)
	}

	a.nodes = make([]*crypto.NodeInfo, 0, len(nodesData))
	for _, data := range nodesData {
		node := &crypto.NodeInfo{
			ID:        data["id"],
			Address:   data["address"],
			PubKeyHex: data["public_key"],
			NodeType:  data["node_type"],
		}
		if err := node.LoadPublicKey(); err != nil {
			continue
		}
		a.nodes = append(a.nodes, node)
	}

	if a.OnLog != nil {
		a.OnLog("INFO", fmt.Sprintf("Found %d nodes", len(a.nodes)))
	}

	return nil
}

// GetNodes returns discovered nodes
func (a *Attacker) GetNodes() []*crypto.NodeInfo {
	return a.nodes
}

// GetPackets returns captured packets
func (a *Attacker) GetPackets() []CapturedPacket {
	a.packetsMu.RLock()
	defer a.packetsMu.RUnlock()
	return append([]CapturedPacket{}, a.packets...)
}

// GetTimings returns timing measurements
func (a *Attacker) GetTimings() []TimingMeasurement {
	a.packetsMu.RLock()
	defer a.packetsMu.RUnlock()
	return append([]TimingMeasurement{}, a.timings...)
}

// ExecuteTrafficAnalysis performs traffic analysis attack
func (a *Attacker) ExecuteTrafficAnalysis(duration time.Duration) (*AttackResult, error) {
	result := &AttackResult{
		StartTime: time.Now(),
	}

	if a.OnLog != nil {
		a.OnLog("ATTACK", "Starting traffic analysis attack")
	}

	// Connect to each node and monitor traffic
	var wg sync.WaitGroup
	for _, node := range a.nodes {
		wg.Add(1)
		go func(n *crypto.NodeInfo) {
			defer wg.Done()
			a.monitorNode(n, duration)
		}(node)
	}

	// Wait for duration or stop signal
	select {
	case <-time.After(duration):
	case <-a.stopCh:
	}

	wg.Wait()

	// Analyze captured traffic
	result.EndTime = time.Now()
	result.Correlations = a.analyzeTrafficPatterns()

	if len(result.Correlations) > 0 {
		result.Success = true
		result.Confidence = result.Correlations[0].Confidence
		result.Description = "Traffic patterns detected between nodes"
		for _, c := range result.Correlations {
			result.DataLeaked = append(result.DataLeaked,
				fmt.Sprintf("%s <-> %s (%.0f%%)", c.Source, c.Target, c.Confidence*100))
		}
	} else {
		result.Success = false
		result.Description = "No significant traffic patterns detected"
	}
	result.Mitigation = "Add cover traffic and random delays"

	return result, nil
}

// ExecuteTimingAttack performs timing correlation attack
func (a *Attacker) ExecuteTimingAttack(duration time.Duration) (*AttackResult, error) {
	result := &AttackResult{
		StartTime: time.Now(),
	}

	if a.OnLog != nil {
		a.OnLog("ATTACK", "Starting timing attack")
	}

	// Send probe packets and measure response times
	probeCount := 0
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	timeout := time.After(duration)

	for {
		select {
		case <-timeout:
			goto analyze
		case <-a.stopCh:
			goto analyze
		case <-ticker.C:
			for _, node := range a.nodes {
				go a.measureTiming(node)
				probeCount++
			}
		}
	}

analyze:
	result.EndTime = time.Now()

	if a.OnLog != nil {
		a.OnLog("INFO", fmt.Sprintf("Sent %d probe packets", probeCount))
	}

	// Analyze timing correlations
	result.Correlations = a.analyzeTimingCorrelations()

	if len(result.Correlations) > 0 {
		result.Success = true
		result.Confidence = result.Correlations[0].Confidence
		result.Description = "Timing correlations detected"
		for _, c := range result.Correlations {
			result.DataLeaked = append(result.DataLeaked, c.Evidence)
		}
	} else {
		result.Success = false
		result.Description = "No timing correlations detected"
	}
	result.Mitigation = "Implement constant-time operations and random delays"

	return result, nil
}

// ExecuteReplayAttack performs packet replay attack
func (a *Attacker) ExecuteReplayAttack(duration time.Duration) (*AttackResult, error) {
	result := &AttackResult{
		StartTime: time.Now(),
	}

	if a.OnLog != nil {
		a.OnLog("ATTACK", "Starting replay attack")
	}

	// First, capture some packets
	captureDuration := duration / 3
	if a.OnLog != nil {
		a.OnLog("INFO", fmt.Sprintf("Capturing packets for %v", captureDuration))
	}

	var wg sync.WaitGroup
	for _, node := range a.nodes {
		wg.Add(1)
		go func(n *crypto.NodeInfo) {
			defer wg.Done()
			a.monitorNode(n, captureDuration)
		}(node)
	}

	time.Sleep(captureDuration)
	wg.Wait()

	// Now replay captured packets
	a.packetsMu.RLock()
	packetsToReplay := append([]CapturedPacket{}, a.packets...)
	a.packetsMu.RUnlock()

	if a.OnLog != nil {
		a.OnLog("ATTACK", fmt.Sprintf("Replaying %d captured packets", len(packetsToReplay)))
	}

	acceptedCount := 0
	rejectedCount := 0

	for _, pkt := range packetsToReplay {
		if a.replayPacket(pkt) {
			acceptedCount++
			if a.OnLog != nil {
				a.OnLog("WARN", fmt.Sprintf("Replay ACCEPTED: %s", pkt.CircuitID))
			}
		} else {
			rejectedCount++
			if a.OnLog != nil {
				a.OnLog("INFO", fmt.Sprintf("Replay rejected: %s", pkt.CircuitID))
			}
		}
	}

	result.EndTime = time.Now()

	if acceptedCount > 0 {
		result.Success = true
		result.Confidence = float64(acceptedCount) / float64(acceptedCount+rejectedCount)
		result.Description = fmt.Sprintf("%d/%d replays accepted - VULNERABLE", acceptedCount, acceptedCount+rejectedCount)
		result.DataLeaked = append(result.DataLeaked, "Circuit can be replayed")
	} else {
		result.Success = false
		result.Confidence = 0
		result.Description = "All replays rejected - System is secure"
	}
	result.Mitigation = "Implement nonce validation (already working if all rejected)"

	return result, nil
}

// ExecuteBruteForce attempts to brute force encryption
func (a *Attacker) ExecuteBruteForce(duration time.Duration, onProgress func(attempts int64)) (*AttackResult, error) {
	result := &AttackResult{
		StartTime: time.Now(),
	}

	if a.OnLog != nil {
		a.OnLog("ATTACK", "Starting brute force attack on AES-256-GCM")
	}

	// Get a sample encrypted packet
	a.packetsMu.RLock()
	var sampleData []byte
	if len(a.packets) > 0 {
		sampleData = a.packets[0].Data
	}
	a.packetsMu.RUnlock()

	if sampleData == nil {
		// Capture a packet first
		if len(a.nodes) > 0 {
			a.monitorNode(a.nodes[0], 2*time.Second)
		}
		a.packetsMu.RLock()
		if len(a.packets) > 0 {
			sampleData = a.packets[0].Data
		}
		a.packetsMu.RUnlock()
	}

	if sampleData == nil {
		sampleData = make([]byte, 64)
		rand.Read(sampleData)
	}

	// Attempt brute force (obviously won't succeed with 256-bit keys)
	var attempts int64
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	timeout := time.After(duration)

	for {
		select {
		case <-timeout:
			goto done
		case <-a.stopCh:
			goto done
		case <-ticker.C:
			// Try random keys (simulate brute force)
			for i := 0; i < 10000; i++ {
				key := make([]byte, 32)
				rand.Read(key)

				// Try to decrypt (will fail)
				_, err := crypto.DecryptPayload(sampleData, key)
				attempts++

				if err == nil {
					// Extremely unlikely with random data
					result.Success = true
					goto done
				}
			}

			if onProgress != nil {
				onProgress(attempts)
			}

			if attempts%1000000 == 0 && a.OnLog != nil {
				a.OnLog("ATTACK", fmt.Sprintf("Tried %d keys...", attempts))
			}
		}
	}

done:
	result.EndTime = time.Now()
	result.Confidence = 0
	result.Success = false
	result.Description = fmt.Sprintf("Tried %d keys - AES-256 remains unbroken", attempts)
	result.Mitigation = "256-bit keys provide sufficient security"

	// Calculate time to crack at current rate
	rate := float64(attempts) / result.EndTime.Sub(result.StartTime).Seconds()
	keyspace := 1.0
	for i := 0; i < 256; i++ {
		keyspace *= 2
	}
	yearsToExhaust := keyspace / rate / 60 / 60 / 24 / 365

	if a.OnLog != nil {
		a.OnLog("INFO", fmt.Sprintf("Rate: %.0f keys/sec", rate))
		a.OnLog("INFO", fmt.Sprintf("Time to exhaust keyspace: %.2e years", yearsToExhaust))
	}

	return result, nil
}

// Stop stops all attack operations
func (a *Attacker) Stop() {
	close(a.stopCh)
	a.running = false

	a.listenersMu.Lock()
	for _, l := range a.listeners {
		l.Close()
	}
	a.listenersMu.Unlock()
}

// monitorNode connects to a node and captures traffic
func (a *Attacker) monitorNode(node *crypto.NodeInfo, duration time.Duration) {
	addr := normalizeAddress(node.Address)
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		if a.OnLog != nil {
			a.OnLog("WARN", fmt.Sprintf("Cannot connect to %s: %v", node.ID, err))
		}
		return
	}
	defer conn.Close()

	if a.OnLog != nil {
		a.OnLog("INFO", fmt.Sprintf("Monitoring %s at %s", node.ID, addr))
	}

	// Set read deadline
	conn.SetReadDeadline(time.Now().Add(duration))

	// Send a probe packet to trigger some response
	probeCircuit := protocol.NewCircuitID()
	probePayload := make([]byte, 64)
	rand.Read(probePayload)

	cell := protocol.NewCell(protocol.CellCreate, probeCircuit, probePayload)
	data, _ := cell.Marshal()

	start := time.Now()
	conn.Write(data)

	// Try to read response
	header := make([]byte, protocol.CellHeaderSize)
	for {
		n, err := conn.Read(header)
		if err != nil {
			break
		}

		latency := time.Since(start)

		// Parse what we can
		pkt := CapturedPacket{
			Timestamp:   time.Now(),
			Source:      node.Address,
			Destination: conn.LocalAddr().String(),
			Size:        n,
			Data:        append([]byte{}, header[:n]...),
			Latency:     latency,
		}

		if n >= protocol.CellHeaderSize {
			pkt.CellType = protocol.CellType(header[0]).String()
			pkt.CircuitID = hex.EncodeToString(header[1:9])
		}

		a.packetsMu.Lock()
		a.packets = append(a.packets, pkt)
		a.packetsMu.Unlock()

		if a.OnPacket != nil {
			a.OnPacket(pkt)
		}

		// Record timing
		timing := TimingMeasurement{
			NodeID:    node.ID,
			Timestamp: time.Now(),
			Latency:   latency,
			Direction: "in",
		}

		a.packetsMu.Lock()
		a.timings = append(a.timings, timing)
		a.packetsMu.Unlock()

		if a.OnTiming != nil {
			a.OnTiming(timing)
		}

		start = time.Now()
	}
}

// measureTiming sends a probe and measures response time
func (a *Attacker) measureTiming(node *crypto.NodeInfo) {
	start := time.Now()

	addr := normalizeAddress(node.Address)
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return
	}
	defer conn.Close()

	// Send minimal probe
	probe := []byte{byte(protocol.CellPing)}
	conn.Write(probe)

	// Measure response time
	conn.SetReadDeadline(time.Now().Add(1 * time.Second))
	buf := make([]byte, 1)
	conn.Read(buf)

	latency := time.Since(start)

	timing := TimingMeasurement{
		NodeID:    node.ID,
		Timestamp: time.Now(),
		Latency:   latency,
		Direction: "roundtrip",
	}

	a.packetsMu.Lock()
	a.timings = append(a.timings, timing)
	a.packetsMu.Unlock()

	if a.OnTiming != nil {
		a.OnTiming(timing)
	}
}

// replayPacket attempts to replay a captured packet
func (a *Attacker) replayPacket(pkt CapturedPacket) bool {
	addr := normalizeAddress(pkt.Source)
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return false
	}
	defer conn.Close()

	// Replay the exact same data
	_, err = conn.Write(pkt.Data)
	if err != nil {
		return false
	}

	// Check for valid response
	conn.SetReadDeadline(time.Now().Add(1 * time.Second))
	buf := make([]byte, protocol.CellHeaderSize)
	n, err := conn.Read(buf)

	// If we get a valid response, replay was accepted
	return err == nil && n > 0
}

// analyzeTrafficPatterns looks for patterns in captured traffic
func (a *Attacker) analyzeTrafficPatterns() []Correlation {
	a.packetsMu.RLock()
	defer a.packetsMu.RUnlock()

	var correlations []Correlation

	// Group packets by time windows
	windowSize := 100 * time.Millisecond
	windows := make(map[int64][]CapturedPacket)

	for _, pkt := range a.packets {
		windowID := pkt.Timestamp.UnixNano() / int64(windowSize)
		windows[windowID] = append(windows[windowID], pkt)
	}

	// Look for packets in same time windows from different sources
	for _, pkts := range windows {
		if len(pkts) >= 2 {
			// Found packets in same time window
			for i := 0; i < len(pkts)-1; i++ {
				for j := i + 1; j < len(pkts); j++ {
					if pkts[i].Source != pkts[j].Source {
						// Potential correlation
						confidence := 0.5 + float64(len(pkts))*0.1
						if confidence > 0.95 {
							confidence = 0.95
						}

						correlations = append(correlations, Correlation{
							Source:     pkts[i].Source,
							Target:     pkts[j].Source,
							Confidence: confidence,
							Evidence:   fmt.Sprintf("Concurrent traffic within %v", windowSize),
						})
					}
				}
			}
		}
	}

	return correlations
}

// analyzeTimingCorrelations looks for timing-based correlations
func (a *Attacker) analyzeTimingCorrelations() []Correlation {
	a.packetsMu.RLock()
	defer a.packetsMu.RUnlock()

	var correlations []Correlation

	// Group by node and calculate stats
	nodeTimings := make(map[string][]time.Duration)
	for _, t := range a.timings {
		nodeTimings[t.NodeID] = append(nodeTimings[t.NodeID], t.Latency)
	}

	// Compare timing patterns between nodes
	nodes := make([]string, 0, len(nodeTimings))
	for n := range nodeTimings {
		nodes = append(nodes, n)
	}

	for i := 0; i < len(nodes)-1; i++ {
		for j := i + 1; j < len(nodes); j++ {
			// Calculate correlation coefficient (simplified)
			corr := a.calculateTimingCorrelation(nodeTimings[nodes[i]], nodeTimings[nodes[j]])

			if corr > 0.6 {
				correlations = append(correlations, Correlation{
					Source:     nodes[i],
					Target:     nodes[j],
					Confidence: corr,
					Evidence:   fmt.Sprintf("Timing correlation: %.2f", corr),
				})
			}
		}
	}

	return correlations
}

func (a *Attacker) calculateTimingCorrelation(t1, t2 []time.Duration) float64 {
	if len(t1) == 0 || len(t2) == 0 {
		return 0
	}

	// Use shorter length
	n := len(t1)
	if len(t2) < n {
		n = len(t2)
	}

	// Simple correlation based on similar latency patterns
	matches := 0
	threshold := 10 * time.Millisecond

	for i := 0; i < n; i++ {
		diff := t1[i] - t2[i]
		if diff < 0 {
			diff = -diff
		}
		if diff < threshold {
			matches++
		}
	}

	return float64(matches) / float64(n)
}

// SendProbePacket sends a probe to a specific node and returns timing
func (a *Attacker) SendProbePacket(node *crypto.NodeInfo) (*CapturedPacket, error) {
	start := time.Now()

	addr := normalizeAddress(node.Address)
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	// Create and send probe
	circuitID := protocol.NewCircuitID()
	payload := make([]byte, 32)
	rand.Read(payload)

	cell := protocol.NewCell(protocol.CellPing, circuitID, payload)
	data, _ := cell.Marshal()

	if _, err := conn.Write(data); err != nil {
		return nil, err
	}

	// Read response
	conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	resp := make([]byte, 512)
	n, _ := conn.Read(resp)

	latency := time.Since(start)

	pkt := &CapturedPacket{
		Timestamp:   time.Now(),
		Source:      conn.LocalAddr().String(),
		Destination: node.Address,
		Size:        n,
		Data:        resp[:n],
		CircuitID:   circuitID.Short(),
		Latency:     latency,
	}

	a.packetsMu.Lock()
	a.packets = append(a.packets, *pkt)
	a.packetsMu.Unlock()

	return pkt, nil
}

// InjectSybilNode simulates injecting a malicious node (returns fake node info)
func (a *Attacker) InjectSybilNode(id string, addr string) *crypto.NodeInfo {
	kp, _ := crypto.GenerateKeyPair()

	node := crypto.NewNodeInfo(id, addr, "relay", kp.Public)

	// Try to register with directory
	reqBody, _ := json.Marshal(map[string]string{
		"id":         node.ID,
		"address":    node.Address,
		"public_key": node.PubKeyHex,
		"node_type":  node.NodeType,
	})

	resp, err := http.Post(a.directoryURL+"/register", "application/json", bytes.NewReader(reqBody))
	if err == nil {
		resp.Body.Close()
		if a.OnLog != nil {
			a.OnLog("ATTACK", fmt.Sprintf("Sybil node %s registered!", id))
		}
	}

	return node
}
