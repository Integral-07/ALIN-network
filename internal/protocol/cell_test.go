package protocol

import (
	"bytes"
	"testing"
)

func TestCircuitID(t *testing.T) {
	id := NewCircuitID()
	t.Logf("Circuit ID: %s", id.String())
	t.Logf("Circuit ID (short): %s", id.Short())

	if len(id.String()) != 32 {
		t.Errorf("Expected 32 hex chars, got %d", len(id.String()))
	}
	if len(id.Short()) != 8 {
		t.Errorf("Expected 8 hex chars for short, got %d", len(id.Short()))
	}
}

func TestCellMarshalUnmarshal(t *testing.T) {
	tests := []struct {
		name    string
		cell    *Cell
	}{
		{
			name: "CREATE cell",
			cell: NewCell(CellCreate, NewCircuitID(), []byte("handshake data")),
		},
		{
			name: "RELAY cell",
			cell: NewCell(CellRelay, NewCircuitID(), []byte("encrypted relay payload")),
		},
		{
			name: "DESTROY cell",
			cell: NewCell(CellDestroy, NewCircuitID(), nil),
		},
		{
			name: "empty payload",
			cell: NewCell(CellPing, NewCircuitID(), []byte{}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := tt.cell.Marshal()
			if err != nil {
				t.Fatalf("Marshal failed: %v", err)
			}

			t.Logf("Cell type: %s, size: %d bytes", tt.cell.Type, len(data))

			unmarshaled, err := Unmarshal(data)
			if err != nil {
				t.Fatalf("Unmarshal failed: %v", err)
			}

			if unmarshaled.Type != tt.cell.Type {
				t.Errorf("Type mismatch: got %v, want %v", unmarshaled.Type, tt.cell.Type)
			}
			if unmarshaled.CircuitID != tt.cell.CircuitID {
				t.Errorf("CircuitID mismatch")
			}
			if !bytes.Equal(unmarshaled.Payload, tt.cell.Payload) {
				t.Errorf("Payload mismatch")
			}
		})
	}
}

func TestRelayCellMarshalUnmarshal(t *testing.T) {
	relay := &RelayCell{
		Command:  RelayData,
		StreamID: 42,
		Data:     []byte("Hello, this is a test message!"),
	}

	data, err := MarshalRelay(relay)
	if err != nil {
		t.Fatalf("MarshalRelay failed: %v", err)
	}

	t.Logf("Relay command: %s, size: %d bytes", relay.Command, len(data))

	unmarshaled, err := UnmarshalRelay(data)
	if err != nil {
		t.Fatalf("UnmarshalRelay failed: %v", err)
	}

	if unmarshaled.Command != relay.Command {
		t.Errorf("Command mismatch: got %v, want %v", unmarshaled.Command, relay.Command)
	}
	if unmarshaled.StreamID != relay.StreamID {
		t.Errorf("StreamID mismatch: got %v, want %v", unmarshaled.StreamID, relay.StreamID)
	}
	if !bytes.Equal(unmarshaled.Data, relay.Data) {
		t.Errorf("Data mismatch")
	}
}

func TestCellTypeString(t *testing.T) {
	tests := []struct {
		cellType CellType
		expected string
	}{
		{CellCreate, "CREATE"},
		{CellCreated, "CREATED"},
		{CellRelay, "RELAY"},
		{CellDestroy, "DESTROY"},
		{CellPing, "PING"},
		{CellPong, "PONG"},
	}

	for _, tt := range tests {
		if got := tt.cellType.String(); got != tt.expected {
			t.Errorf("CellType(%d).String() = %s, want %s", tt.cellType, got, tt.expected)
		}
	}
}

func TestCircuitManager(t *testing.T) {
	manager := NewCircuitManager(0) // No auto-cleanup

	// Create circuits
	id1 := NewCircuitID()
	id2 := NewCircuitID()

	circuit1 := manager.Create(id1)
	circuit2 := manager.Create(id2)

	if manager.Count() != 2 {
		t.Errorf("Expected 2 circuits, got %d", manager.Count())
	}

	// Get circuit
	got := manager.Get(id1)
	if got != circuit1 {
		t.Error("Get returned wrong circuit")
	}

	// Update state
	circuit1.SetState(CircuitActive)
	circuit2.SetState(CircuitPending)

	stats := manager.Stats()
	t.Logf("Stats: Total=%d, Active=%d, Pending=%d", stats.Total, stats.Active, stats.Pending)

	if stats.Active != 1 {
		t.Errorf("Expected 1 active, got %d", stats.Active)
	}
	if stats.Pending != 1 {
		t.Errorf("Expected 1 pending, got %d", stats.Pending)
	}

	// Remove circuit
	manager.Remove(id1)
	if manager.Count() != 1 {
		t.Errorf("Expected 1 circuit after remove, got %d", manager.Count())
	}

	// List
	ids := manager.List()
	if len(ids) != 1 || ids[0] != id2 {
		t.Error("List returned unexpected results")
	}
}
