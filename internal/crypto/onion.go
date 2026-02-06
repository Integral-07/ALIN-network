package crypto

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"io"
)

const (
	// NonceSize for AES-GCM
	NonceSize = 12
	// KeySize for AES-256
	KeySize = 32
	// AddressSize is the maximum size of a node address
	AddressSize = 64
)

// OnionLayer represents a decrypted layer of the onion
type OnionLayer struct {
	NextHop    string // Address of the next node
	Payload    []byte // Encrypted payload for next layer (or final data)
	SessionKey []byte // Shared secret with this layer
	IsExit     bool   // True if this is the final destination
}

// EncryptPayload encrypts data using AES-256-GCM with the given key
func EncryptPayload(plaintext, key []byte) ([]byte, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("key must be %d bytes", KeySize)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM: %w", err)
	}

	nonce := make([]byte, NonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("failed to generate nonce: %w", err)
	}

	// Prepend nonce to ciphertext
	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)
	return ciphertext, nil
}

// DecryptPayload decrypts data using AES-256-GCM with the given key
func DecryptPayload(ciphertext, key []byte) ([]byte, error) {
	if len(key) != KeySize {
		return nil, fmt.Errorf("key must be %d bytes", KeySize)
	}

	if len(ciphertext) < NonceSize {
		return nil, fmt.Errorf("ciphertext too short")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("failed to create cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM: %w", err)
	}

	nonce := ciphertext[:NonceSize]
	ciphertext = ciphertext[NonceSize:]

	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("decryption failed: %w", err)
	}

	return plaintext, nil
}

// WrapOnionResult contains the result of onion wrapping
type WrapOnionResult struct {
	Onion         []byte           // The encrypted onion packet
	EphemeralKeys []*ecdh.PublicKey // Ephemeral public keys for each hop
	SessionKeys   [][]byte         // Session keys for decrypting the response
}

// WrapOnion creates an onion-encrypted packet for the given route
// The route should be ordered from entry to exit node
// Returns the encrypted onion and ephemeral public keys for each hop
func WrapOnion(payload []byte, route []*NodeInfo, ephemeralKey *KeyPair) ([]byte, []*ecdh.PublicKey, error) {
	result, err := WrapOnionWithKeys(payload, route, ephemeralKey)
	if err != nil {
		return nil, nil, err
	}
	return result.Onion, result.EphemeralKeys, nil
}

// WrapOnionWithKeys creates an onion-encrypted packet and returns session keys for response decryption
func WrapOnionWithKeys(payload []byte, route []*NodeInfo, ephemeralKey *KeyPair) (*WrapOnionResult, error) {
	if len(route) < 1 {
		return nil, fmt.Errorf("route must have at least 1 node")
	}
	if ephemeralKey == nil {
		var err error
		ephemeralKey, err = GenerateKeyPair()
		if err != nil {
			return nil, err
		}
	}

	// Work backwards: encrypt from exit to entry
	currentPayload := payload
	ephemeralKeys := make([]*ecdh.PublicKey, len(route))
	sessionKeys := make([][]byte, len(route))

	for i := len(route) - 1; i >= 0; i-- {
		node := route[i]

		// Generate ephemeral key for this hop
		hopKey, err := GenerateKeyPair()
		if err != nil {
			return nil, fmt.Errorf("failed to generate hop key: %w", err)
		}
		ephemeralKeys[i] = hopKey.Public

		// Compute shared secret with this node
		sharedSecret, err := ComputeSharedSecret(hopKey.Private, node.PublicKey)
		if err != nil {
			return nil, fmt.Errorf("failed to compute shared secret: %w", err)
		}
		sessionKeys[i] = sharedSecret

		// Build the layer data:
		// [1 byte: isExit][64 bytes: nextHop address][4 bytes: payload length][payload]
		var layerBuf bytes.Buffer

		// Is this the exit node?
		if i == len(route)-1 {
			layerBuf.WriteByte(1) // isExit = true
		} else {
			layerBuf.WriteByte(0) // isExit = false
		}

		// Next hop address (padded to fixed size)
		nextHop := ""
		if i < len(route)-1 {
			nextHop = route[i+1].Address
		}
		addrBytes := make([]byte, AddressSize)
		copy(addrBytes, []byte(nextHop))
		layerBuf.Write(addrBytes)

		// Payload length and payload
		payloadLen := make([]byte, 4)
		binary.BigEndian.PutUint32(payloadLen, uint32(len(currentPayload)))
		layerBuf.Write(payloadLen)
		layerBuf.Write(currentPayload)

		// Encrypt this layer
		encryptedLayer, err := EncryptPayload(layerBuf.Bytes(), sharedSecret)
		if err != nil {
			return nil, fmt.Errorf("failed to encrypt layer %d: %w", i, err)
		}

		// Prepend ephemeral public key to encrypted layer
		// [32 bytes: ephemeral pubkey][encrypted layer]
		currentPayload = append(hopKey.Public.Bytes(), encryptedLayer...)
	}

	return &WrapOnionResult{
		Onion:         currentPayload,
		EphemeralKeys: ephemeralKeys,
		SessionKeys:   sessionKeys,
	}, nil
}

// UnwrapOnion removes one layer of onion encryption
// Returns the unwrapped layer containing next hop info and remaining payload
func UnwrapOnion(data []byte, privateKey *ecdh.PrivateKey) (*OnionLayer, error) {
	if len(data) < 32+NonceSize+1+AddressSize+4 {
		return nil, fmt.Errorf("data too short")
	}

	// Extract ephemeral public key
	ephemeralPubBytes := data[:32]
	encryptedLayer := data[32:]

	ephemeralPub, err := PublicKeyFromBytes(ephemeralPubBytes)
	if err != nil {
		return nil, fmt.Errorf("invalid ephemeral public key: %w", err)
	}

	// Compute shared secret
	sharedSecret, err := ComputeSharedSecret(privateKey, ephemeralPub)
	if err != nil {
		return nil, fmt.Errorf("failed to compute shared secret: %w", err)
	}

	// Decrypt the layer
	decrypted, err := DecryptPayload(encryptedLayer, sharedSecret)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt layer: %w", err)
	}

	if len(decrypted) < 1+AddressSize+4 {
		return nil, fmt.Errorf("decrypted layer too short")
	}

	// Parse the layer
	isExit := decrypted[0] == 1
	nextHopBytes := decrypted[1 : 1+AddressSize]
	nextHop := string(bytes.TrimRight(nextHopBytes, "\x00"))
	payloadLen := binary.BigEndian.Uint32(decrypted[1+AddressSize : 1+AddressSize+4])
	payload := decrypted[1+AddressSize+4:]

	if uint32(len(payload)) < payloadLen {
		return nil, fmt.Errorf("payload length mismatch")
	}

	return &OnionLayer{
		NextHop:    nextHop,
		Payload:    payload[:payloadLen],
		SessionKey: sharedSecret,
		IsExit:     isExit,
	}, nil
}

// EncryptResponse encrypts a response to be sent back through the circuit
// Uses the session keys in reverse order
func EncryptResponse(response []byte, sessionKeys [][]byte) ([]byte, error) {
	currentPayload := response

	// Encrypt from exit to entry (forward through circuit)
	for i := len(sessionKeys) - 1; i >= 0; i-- {
		encrypted, err := EncryptPayload(currentPayload, sessionKeys[i])
		if err != nil {
			return nil, fmt.Errorf("failed to encrypt response at layer %d: %w", i, err)
		}
		currentPayload = encrypted
	}

	return currentPayload, nil
}

// DecryptResponse decrypts a response received from the circuit
// Uses the session keys in forward order
func DecryptResponse(response []byte, sessionKeys [][]byte) ([]byte, error) {
	currentPayload := response

	// Decrypt from entry to exit (reverse through circuit)
	for i := 0; i < len(sessionKeys); i++ {
		decrypted, err := DecryptPayload(currentPayload, sessionKeys[i])
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt response at layer %d: %w", i, err)
		}
		currentPayload = decrypted
	}

	return currentPayload, nil
}
