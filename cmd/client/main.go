package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/alin-project/alin/internal/crypto"
	"github.com/alin-project/alin/internal/protocol"
)

func main() {
	directoryURL := flag.String("directory", "http://localhost:8080", "Directory server URL")
	hops := flag.Int("hops", 3, "Number of hops (min 1)")
	verbose := flag.Bool("v", false, "Verbose output")
	flag.Parse()

	// Allow environment variable override
	if envDir := os.Getenv("DIRECTORY_URL"); envDir != "" && *directoryURL == "http://localhost:8080" {
		*directoryURL = envDir
	}

	args := flag.Args()
	if len(args) < 1 {
		fmt.Println("Usage: alin-client [options] <prompt>")
		fmt.Println()
		fmt.Println("Options:")
		flag.PrintDefaults()
		fmt.Println()
		fmt.Println("Example:")
		fmt.Println("  alin-client \"What is the capital of France?\"")
		os.Exit(1)
	}

	prompt := args[0]

	if *verbose {
		log.SetFlags(log.Ltime | log.Lmicroseconds)
	} else {
		log.SetOutput(io.Discard)
	}

	// Fetch nodes from directory
	log.Printf("Fetching nodes from directory...")
	nodes, err := fetchNodes(*directoryURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to fetch nodes: %v\n", err)
		os.Exit(1)
	}

	if len(nodes) == 0 {
		fmt.Fprintln(os.Stderr, "No nodes available")
		os.Exit(1)
	}

	log.Printf("Found %d nodes", len(nodes))

	// Build route
	route, err := buildRoute(nodes, *hops)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to build route: %v\n", err)
		os.Exit(1)
	}

	log.Printf("Route: %s", routeString(route))

	// Send query
	response, err := sendQuery(prompt, route, *verbose)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Query failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Println(response)
}

func fetchNodes(directoryURL string) ([]*crypto.NodeInfo, error) {
	resp, err := http.Get(directoryURL + "/nodes")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var nodesData []map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&nodesData); err != nil {
		return nil, err
	}

	nodes := make([]*crypto.NodeInfo, len(nodesData))
	for i, data := range nodesData {
		nodes[i] = &crypto.NodeInfo{
			ID:        data["id"],
			Address:   data["address"],
			PubKeyHex: data["public_key"],
			NodeType:  data["node_type"],
		}
		if err := nodes[i].LoadPublicKey(); err != nil {
			return nil, fmt.Errorf("invalid public key for node %s: %w", data["id"], err)
		}
	}

	return nodes, nil
}

func buildRoute(nodes []*crypto.NodeInfo, numHops int) ([]*crypto.NodeInfo, error) {
	if numHops < 1 {
		numHops = 1
	}

	// Categorize nodes by type
	var entries, relays, exits []*crypto.NodeInfo
	for _, n := range nodes {
		switch n.NodeType {
		case "entry":
			entries = append(entries, n)
		case "relay":
			relays = append(relays, n)
		case "exit":
			exits = append(exits, n)
		}
	}

	// Validate we have required node types
	if len(exits) == 0 {
		return nil, fmt.Errorf("no exit nodes available")
	}
	if numHops >= 2 && len(entries) == 0 {
		return nil, fmt.Errorf("no entry nodes available")
	}

	// Calculate required number of relays (middle hops)
	requiredRelays := 0
	if numHops >= 3 {
		requiredRelays = numHops - 2 // exclude entry and exit
	}
	if requiredRelays > len(relays) {
		return nil, fmt.Errorf("not enough relay nodes: need %d, have %d", requiredRelays, len(relays))
	}

	r := rand.New(rand.NewSource(time.Now().UnixNano()))

	route := make([]*crypto.NodeInfo, 0, numHops)

	if numHops == 1 {
		// Single hop: exit only
		route = append(route, exits[r.Intn(len(exits))])
	} else if numHops == 2 {
		// Two hops: entry -> exit
		route = append(route, entries[r.Intn(len(entries))])
		route = append(route, exits[r.Intn(len(exits))])
	} else {
		// Three+ hops: entry -> relay(s) -> exit
		// First hop: entry only
		route = append(route, entries[r.Intn(len(entries))])

		// Middle hops: relay only (no duplicates)
		// Shuffle relays and pick first N
		shuffledRelays := make([]*crypto.NodeInfo, len(relays))
		copy(shuffledRelays, relays)
		r.Shuffle(len(shuffledRelays), func(i, j int) {
			shuffledRelays[i], shuffledRelays[j] = shuffledRelays[j], shuffledRelays[i]
		})
		for i := 0; i < requiredRelays; i++ {
			route = append(route, shuffledRelays[i])
		}

		// Last hop: exit only
		route = append(route, exits[r.Intn(len(exits))])
	}

	return route, nil
}

func routeString(route []*crypto.NodeInfo) string {
	s := ""
	for i, n := range route {
		if i > 0 {
			s += " → "
		}
		s += n.ID
	}
	return s
}

func sendQuery(prompt string, route []*crypto.NodeInfo, verbose bool) (string, error) {
	// Generate circuit ID
	circuitID := protocol.NewCircuitID()
	log.Printf("Circuit ID: %s", circuitID.Short())

	// Wrap the prompt in onion encryption
	log.Printf("Creating onion encryption (%d layers)...", len(route))
	wrapResult, err := crypto.WrapOnionWithKeys([]byte(prompt), route, nil)
	if err != nil {
		return "", fmt.Errorf("failed to wrap onion: %w", err)
	}
	log.Printf("Onion size: %d bytes", len(wrapResult.Onion))

	// Connect to entry node
	entryAddr := route[0].Address
	log.Printf("Connecting to entry node: %s", entryAddr)

	conn, err := net.DialTimeout("tcp", entryAddr, 10*time.Second)
	if err != nil {
		return "", fmt.Errorf("failed to connect to entry: %w", err)
	}
	defer conn.Close()

	// Send CREATE cell
	cell := protocol.NewCell(protocol.CellCreate, circuitID, wrapResult.Onion)
	data, err := cell.Marshal()
	if err != nil {
		return "", err
	}

	log.Printf("Sending CREATE cell (%d bytes)...", len(data))
	if _, err := conn.Write(data); err != nil {
		return "", fmt.Errorf("failed to send cell: %w", err)
	}

	// Read response
	log.Printf("Waiting for response...")
	header := make([]byte, protocol.CellHeaderSize)
	if _, err := io.ReadFull(conn, header); err != nil {
		return "", fmt.Errorf("failed to read response header: %w", err)
	}

	payloadLen := uint32(header[17])<<24 | uint32(header[18])<<16 | uint32(header[19])<<8 | uint32(header[20])
	payload := make([]byte, payloadLen)
	if payloadLen > 0 {
		if _, err := io.ReadFull(conn, payload); err != nil {
			return "", fmt.Errorf("failed to read response payload: %w", err)
		}
	}

	responseCell, err := protocol.Unmarshal(append(header, payload...))
	if err != nil {
		return "", fmt.Errorf("failed to unmarshal response: %w", err)
	}

	log.Printf("Received %s cell (%d bytes)", responseCell.Type, len(responseCell.Payload))

	// Decrypt the response using session keys
	decryptedPayload, err := crypto.DecryptResponse(responseCell.Payload, wrapResult.SessionKeys)
	if err != nil {
		log.Printf("Warning: Failed to decrypt response: %v", err)
		// Return raw payload if decryption fails
		return string(responseCell.Payload), nil
	}

	log.Printf("Decrypted response (%d bytes)", len(decryptedPayload))
	return string(decryptedPayload), nil
}
