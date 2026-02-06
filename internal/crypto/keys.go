package crypto

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// KeyPair represents an X25519 key pair for encryption
type KeyPair struct {
	Private *ecdh.PrivateKey
	Public  *ecdh.PublicKey
}

// GenerateKeyPair creates a new X25519 key pair
func GenerateKeyPair() (*KeyPair, error) {
	curve := ecdh.X25519()
	privateKey, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate key pair: %w", err)
	}
	return &KeyPair{
		Private: privateKey,
		Public:  privateKey.PublicKey(),
	}, nil
}

// PublicKeyFromBytes reconstructs a public key from bytes
func PublicKeyFromBytes(data []byte) (*ecdh.PublicKey, error) {
	curve := ecdh.X25519()
	return curve.NewPublicKey(data)
}

// Fingerprint returns the SHA256 fingerprint of a public key (first 8 bytes as hex)
func Fingerprint(pub *ecdh.PublicKey) string {
	hash := sha256.Sum256(pub.Bytes())
	return hex.EncodeToString(hash[:8])
}

// ComputeSharedSecret performs X25519 key exchange
func ComputeSharedSecret(privateKey *ecdh.PrivateKey, peerPublicKey *ecdh.PublicKey) ([]byte, error) {
	shared, err := privateKey.ECDH(peerPublicKey)
	if err != nil {
		return nil, fmt.Errorf("failed to compute shared secret: %w", err)
	}
	// Derive a 32-byte key using SHA256
	hash := sha256.Sum256(shared)
	return hash[:], nil
}

// NodeInfo represents a node's public identity
type NodeInfo struct {
	ID        string          `json:"id"`
	Address   string          `json:"address"`
	PublicKey *ecdh.PublicKey `json:"-"`
	PubKeyHex string          `json:"public_key"`
	NodeType  string          `json:"node_type"` // "entry", "relay", "exit"
}

// NewNodeInfo creates a NodeInfo from a public key
func NewNodeInfo(id, address, nodeType string, pubKey *ecdh.PublicKey) *NodeInfo {
	return &NodeInfo{
		ID:        id,
		Address:   address,
		PublicKey: pubKey,
		PubKeyHex: hex.EncodeToString(pubKey.Bytes()),
		NodeType:  nodeType,
	}
}

// LoadPublicKey loads the public key from hex string
func (n *NodeInfo) LoadPublicKey() error {
	if n.PublicKey != nil {
		return nil
	}
	data, err := hex.DecodeString(n.PubKeyHex)
	if err != nil {
		return fmt.Errorf("invalid public key hex: %w", err)
	}
	pubKey, err := PublicKeyFromBytes(data)
	if err != nil {
		return fmt.Errorf("invalid public key: %w", err)
	}
	n.PublicKey = pubKey
	return nil
}
