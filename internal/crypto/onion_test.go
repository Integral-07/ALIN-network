package crypto

import (
	"bytes"
	"testing"
)

func TestKeyGeneration(t *testing.T) {
	kp, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("Failed to generate key pair: %v", err)
	}
	if kp.Private == nil || kp.Public == nil {
		t.Fatal("Key pair contains nil keys")
	}
	t.Logf("Generated key fingerprint: %s", Fingerprint(kp.Public))
}

func TestEncryptDecrypt(t *testing.T) {
	key := make([]byte, KeySize)
	for i := range key {
		key[i] = byte(i)
	}

	plaintext := []byte("Hello, ALIN! This is a secret message.")

	ciphertext, err := EncryptPayload(plaintext, key)
	if err != nil {
		t.Fatalf("Failed to encrypt: %v", err)
	}

	decrypted, err := DecryptPayload(ciphertext, key)
	if err != nil {
		t.Fatalf("Failed to decrypt: %v", err)
	}

	if !bytes.Equal(plaintext, decrypted) {
		t.Fatalf("Decrypted text doesn't match original.\nExpected: %s\nGot: %s", plaintext, decrypted)
	}
}

func TestOnionWrapUnwrap(t *testing.T) {
	// Create 3 nodes (entry, relay, exit)
	nodes := make([]*NodeInfo, 3)
	nodeKeys := make([]*KeyPair, 3)

	for i := 0; i < 3; i++ {
		kp, err := GenerateKeyPair()
		if err != nil {
			t.Fatalf("Failed to generate key pair for node %d: %v", i, err)
		}
		nodeKeys[i] = kp

		nodeType := "relay"
		if i == 0 {
			nodeType = "entry"
		} else if i == 2 {
			nodeType = "exit"
		}

		nodes[i] = NewNodeInfo(
			"node-"+string(rune('A'+i)),
			"127.0.0.1:"+string(rune('1'+i))+"000",
			nodeType,
			kp.Public,
		)
	}

	// Original payload
	originalPayload := []byte("What is the capital of France?")

	// Wrap the onion
	onion, _, err := WrapOnion(originalPayload, nodes, nil)
	if err != nil {
		t.Fatalf("Failed to wrap onion: %v", err)
	}

	t.Logf("Onion size: %d bytes", len(onion))
	t.Logf("Onion (first 64 bytes hex): %x", onion[:min(64, len(onion))])

	// Unwrap at each node
	currentData := onion
	var sessionKeys [][]byte

	for i, node := range nodes {
		layer, err := UnwrapOnion(currentData, nodeKeys[i].Private)
		if err != nil {
			t.Fatalf("Failed to unwrap at node %d (%s): %v", i, node.ID, err)
		}

		sessionKeys = append(sessionKeys, layer.SessionKey)

		t.Logf("Node %d (%s):", i, node.ID)
		t.Logf("  NextHop: %q", layer.NextHop)
		t.Logf("  IsExit: %v", layer.IsExit)
		t.Logf("  Payload size: %d bytes", len(layer.Payload))

		if i == len(nodes)-1 {
			// Exit node - check payload
			if !layer.IsExit {
				t.Error("Exit node should have IsExit=true")
			}
			if !bytes.Equal(layer.Payload, originalPayload) {
				t.Fatalf("Final payload doesn't match.\nExpected: %s\nGot: %s", originalPayload, layer.Payload)
			}
			t.Logf("  Decrypted prompt: %s", string(layer.Payload))
		} else {
			// Not exit - check next hop
			if layer.IsExit {
				t.Errorf("Node %d should not have IsExit=true", i)
			}
			expectedNextHop := nodes[i+1].Address
			if layer.NextHop != expectedNextHop {
				t.Errorf("NextHop mismatch. Expected: %s, Got: %s", expectedNextHop, layer.NextHop)
			}
			currentData = layer.Payload
		}
	}

	// Test response encryption/decryption
	response := []byte("The capital of France is Paris.")

	// Encrypt response (exit -> entry)
	encryptedResponse, err := EncryptResponse(response, sessionKeys)
	if err != nil {
		t.Fatalf("Failed to encrypt response: %v", err)
	}

	// Decrypt response (entry -> exit)
	decryptedResponse, err := DecryptResponse(encryptedResponse, sessionKeys)
	if err != nil {
		t.Fatalf("Failed to decrypt response: %v", err)
	}

	if !bytes.Equal(response, decryptedResponse) {
		t.Fatalf("Response doesn't match.\nExpected: %s\nGot: %s", response, decryptedResponse)
	}

	t.Logf("Response round-trip successful: %s", string(decryptedResponse))
}

func TestNodeInfo(t *testing.T) {
	kp, _ := GenerateKeyPair()
	node := NewNodeInfo("test-node", "127.0.0.1:8000", "relay", kp.Public)

	// Simulate JSON serialization/deserialization
	node2 := &NodeInfo{
		ID:        node.ID,
		Address:   node.Address,
		PubKeyHex: node.PubKeyHex,
		NodeType:  node.NodeType,
	}

	if err := node2.LoadPublicKey(); err != nil {
		t.Fatalf("Failed to load public key: %v", err)
	}

	if !bytes.Equal(node.PublicKey.Bytes(), node2.PublicKey.Bytes()) {
		t.Fatal("Public keys don't match after round-trip")
	}

	t.Logf("Node fingerprint: %s", Fingerprint(node.PublicKey))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
