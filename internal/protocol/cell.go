package protocol

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"time"
)

// CellType represents the type of a protocol cell
type CellType uint8

const (
	// CellCreate initiates a new circuit
	CellCreate CellType = iota
	// CellCreated confirms circuit creation
	CellCreated
	// CellRelay carries data through the circuit
	CellRelay
	// CellDestroy tears down a circuit
	CellDestroy
	// CellPing for keepalive
	CellPing
	// CellPong response to ping
	CellPong
)

func (t CellType) String() string {
	switch t {
	case CellCreate:
		return "CREATE"
	case CellCreated:
		return "CREATED"
	case CellRelay:
		return "RELAY"
	case CellDestroy:
		return "DESTROY"
	case CellPing:
		return "PING"
	case CellPong:
		return "PONG"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", t)
	}
}

// CircuitID is a unique identifier for a circuit (16 bytes)
type CircuitID [16]byte

// NewCircuitID generates a new random circuit ID
func NewCircuitID() CircuitID {
	var id CircuitID
	io.ReadFull(rand.Reader, id[:])
	return id
}

// String returns the hex representation of the circuit ID
func (id CircuitID) String() string {
	return hex.EncodeToString(id[:])
}

// Short returns the first 8 characters of the hex representation
func (id CircuitID) Short() string {
	return hex.EncodeToString(id[:4])
}

// Cell represents a protocol cell transmitted between nodes
type Cell struct {
	Type      CellType
	CircuitID CircuitID
	Payload   []byte
	Timestamp time.Time
}

// Cell wire format:
// [1 byte: type][16 bytes: circuit ID][4 bytes: payload length][payload]

const (
	// CellHeaderSize is the size of the cell header (type + circuit ID + length)
	CellHeaderSize = 1 + 16 + 4
	// MaxPayloadSize is the maximum payload size
	MaxPayloadSize = 65536
)

// NewCell creates a new cell
func NewCell(cellType CellType, circuitID CircuitID, payload []byte) *Cell {
	return &Cell{
		Type:      cellType,
		CircuitID: circuitID,
		Payload:   payload,
		Timestamp: time.Now(),
	}
}

// Marshal serializes the cell to bytes
func (c *Cell) Marshal() ([]byte, error) {
	if len(c.Payload) > MaxPayloadSize {
		return nil, fmt.Errorf("payload too large: %d > %d", len(c.Payload), MaxPayloadSize)
	}

	buf := bytes.NewBuffer(make([]byte, 0, CellHeaderSize+len(c.Payload)))

	// Write type
	buf.WriteByte(byte(c.Type))

	// Write circuit ID
	buf.Write(c.CircuitID[:])

	// Write payload length
	lenBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(lenBytes, uint32(len(c.Payload)))
	buf.Write(lenBytes)

	// Write payload
	buf.Write(c.Payload)

	return buf.Bytes(), nil
}

// Unmarshal deserializes a cell from bytes
func Unmarshal(data []byte) (*Cell, error) {
	if len(data) < CellHeaderSize {
		return nil, fmt.Errorf("data too short: %d < %d", len(data), CellHeaderSize)
	}

	cell := &Cell{
		Timestamp: time.Now(),
	}

	// Read type
	cell.Type = CellType(data[0])

	// Read circuit ID
	copy(cell.CircuitID[:], data[1:17])

	// Read payload length
	payloadLen := binary.BigEndian.Uint32(data[17:21])
	if payloadLen > MaxPayloadSize {
		return nil, fmt.Errorf("payload length too large: %d > %d", payloadLen, MaxPayloadSize)
	}

	if len(data) < CellHeaderSize+int(payloadLen) {
		return nil, fmt.Errorf("data too short for payload: %d < %d", len(data), CellHeaderSize+int(payloadLen))
	}

	// Read payload
	cell.Payload = make([]byte, payloadLen)
	copy(cell.Payload, data[CellHeaderSize:CellHeaderSize+int(payloadLen)])

	return cell, nil
}

// Size returns the total size of the cell when marshaled
func (c *Cell) Size() int {
	return CellHeaderSize + len(c.Payload)
}

// RelayCommand represents the command type within a relay cell
type RelayCommand uint8

const (
	// RelayData carries user data
	RelayData RelayCommand = iota
	// RelayBegin opens a stream
	RelayBegin
	// RelayEnd closes a stream
	RelayEnd
	// RelayConnected confirms connection
	RelayConnected
	// RelayExtend extends the circuit
	RelayExtend
	// RelayExtended confirms circuit extension
	RelayExtended
)

func (r RelayCommand) String() string {
	switch r {
	case RelayData:
		return "DATA"
	case RelayBegin:
		return "BEGIN"
	case RelayEnd:
		return "END"
	case RelayConnected:
		return "CONNECTED"
	case RelayExtend:
		return "EXTEND"
	case RelayExtended:
		return "EXTENDED"
	default:
		return fmt.Sprintf("UNKNOWN(%d)", r)
	}
}

// RelayCell is the payload structure for RELAY cells
type RelayCell struct {
	Command RelayCommand
	StreamID uint16
	Data    []byte
}

// Relay cell payload format:
// [1 byte: command][2 bytes: stream ID][4 bytes: data length][data]

const RelayHeaderSize = 1 + 2 + 4

// MarshalRelay serializes a relay cell payload
func MarshalRelay(r *RelayCell) ([]byte, error) {
	buf := bytes.NewBuffer(make([]byte, 0, RelayHeaderSize+len(r.Data)))

	buf.WriteByte(byte(r.Command))

	streamID := make([]byte, 2)
	binary.BigEndian.PutUint16(streamID, r.StreamID)
	buf.Write(streamID)

	dataLen := make([]byte, 4)
	binary.BigEndian.PutUint32(dataLen, uint32(len(r.Data)))
	buf.Write(dataLen)

	buf.Write(r.Data)

	return buf.Bytes(), nil
}

// UnmarshalRelay deserializes a relay cell payload
func UnmarshalRelay(data []byte) (*RelayCell, error) {
	if len(data) < RelayHeaderSize {
		return nil, fmt.Errorf("relay data too short: %d < %d", len(data), RelayHeaderSize)
	}

	r := &RelayCell{
		Command:  RelayCommand(data[0]),
		StreamID: binary.BigEndian.Uint16(data[1:3]),
	}

	dataLen := binary.BigEndian.Uint32(data[3:7])
	if len(data) < RelayHeaderSize+int(dataLen) {
		return nil, fmt.Errorf("relay data too short for content: %d < %d", len(data), RelayHeaderSize+int(dataLen))
	}

	r.Data = make([]byte, dataLen)
	copy(r.Data, data[RelayHeaderSize:RelayHeaderSize+int(dataLen)])

	return r, nil
}
