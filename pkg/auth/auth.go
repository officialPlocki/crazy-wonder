// Package auth provides public-private key authentication for the VPN.
package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"time"

	"github.com/officialPlocki/crazy-wonder/pkg/logging"
)

// KeyPair represents a public-private key pair.
type KeyPair struct {
	PublicKey  ed25519.PublicKey
	PrivateKey ed25519.PrivateKey
}

// Challenge represents an authentication challenge.
type Challenge struct {
	Nonce     []byte
	Timestamp int64
}

// AuthResponse represents a client's response to an authentication challenge.
type AuthResponse struct {
	ClientID  string
	Nonce     []byte
	Signature []byte
	PublicKey ed25519.PublicKey
}

// Authenticator manages authentication for clients and servers.
type Authenticator struct {
	keys          *KeyPair
	authorizedKeys map[string]ed25519.PublicKey // clientID -> public key
	logger        *logging.Logger
}

// NewAuthenticator creates a new authenticator.
func NewAuthenticator(privateKeyPath, authorizedKeysPath string) (*Authenticator, error) {
	logger := logging.New("auth")

	// Load private key
	keys, err := LoadKeyPair(privateKeyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load private key: %w", err)
	}

	// Load authorized keys (for server)
	authorizedKeys := make(map[string]ed25519.PublicKey)
	if authorizedKeysPath != "" {
		var err error
		authorizedKeys, err = LoadAuthorizedKeys(authorizedKeysPath)
		if err != nil {
			logger.Warn("Failed to load authorized keys: %v (continuing without)", err)
		} else {
			logger.Info("Loaded %d authorized client keys", len(authorizedKeys))
		}
	}

	return &Authenticator{
		keys:          keys,
		authorizedKeys: authorizedKeys,
		logger:        logger,
	}, nil
}

// GenerateChallenge generates a new authentication challenge.
func (a *Authenticator) GenerateChallenge() (*Challenge, error) {
	nonce := make([]byte, 32)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("failed to generate nonce: %w", err)
	}

	return &Challenge{
		Nonce:     nonce,
		Timestamp: time.Now().Unix(),
	}, nil
}

// SignChallenge signs a challenge with the private key.
func (a *Authenticator) SignChallenge(challenge *Challenge, clientID string) ([]byte, error) {
	// Create message to sign: clientID + nonce + timestamp
	message := a.buildChallengeMessage(clientID, challenge.Nonce, challenge.Timestamp)
	
	// Sign with private key
	signature := ed25519.Sign(a.keys.PrivateKey, message)
	
	return signature, nil
}

// VerifyResponse verifies an authentication response.
func (a *Authenticator) VerifyResponse(response *AuthResponse, challenge *Challenge) error {
	// Check if client is authorized
	authorizedKey, exists := a.authorizedKeys[response.ClientID]
	if !exists {
		return fmt.Errorf("client %s not authorized", response.ClientID)
	}

	// Verify the public key matches
	if !ed25519.PublicKey(authorizedKey).Equal(response.PublicKey) {
		return fmt.Errorf("public key mismatch for client %s", response.ClientID)
	}

	// Verify timestamp (must be within 5 minutes)
	now := time.Now().Unix()
	if now-challenge.Timestamp > 300 || now-challenge.Timestamp < -300 {
		return fmt.Errorf("challenge expired")
	}

	// Verify nonce matches
	if len(response.Nonce) != len(challenge.Nonce) {
		return fmt.Errorf("nonce length mismatch")
	}
	for i := range challenge.Nonce {
		if response.Nonce[i] != challenge.Nonce[i] {
			return fmt.Errorf("nonce mismatch")
		}
	}

	// Verify signature
	message := a.buildChallengeMessage(response.ClientID, challenge.Nonce, challenge.Timestamp)
	if !ed25519.Verify(response.PublicKey, message, response.Signature) {
		return fmt.Errorf("invalid signature")
	}

	a.logger.Info("Client %s authenticated successfully", response.ClientID)
	return nil
}

// buildChallengeMessage builds the message to sign/verify.
func (a *Authenticator) buildChallengeMessage(clientID string, nonce []byte, timestamp int64) []byte {
	message := make([]byte, 0, len(clientID)+len(nonce)+8)
	message = append(message, []byte(clientID)...)
	message = append(message, nonce...)
	
	// Add timestamp as 8 bytes
	timestampBytes := make([]byte, 8)
	for i := 0; i < 8; i++ {
		timestampBytes[i] = byte(timestamp >> (56 - i*8))
	}
	message = append(message, timestampBytes...)
	
	// Hash the message for additional security
	hash := sha256.Sum256(message)
	return hash[:]
}

// GetPublicKey returns the public key for this authenticator.
func (a *Authenticator) GetPublicKey() ed25519.PublicKey {
	return a.keys.PublicKey
}

// AddAuthorizedKey adds an authorized client key.
func (a *Authenticator) AddAuthorizedKey(clientID string, publicKey ed25519.PublicKey) {
	a.authorizedKeys[clientID] = publicKey
	a.logger.Info("Added authorized key for client %s", clientID)
}

// RemoveAuthorizedKey removes an authorized client key.
func (a *Authenticator) RemoveAuthorizedKey(clientID string) {
	delete(a.authorizedKeys, clientID)
	a.logger.Info("Removed authorized key for client %s", clientID)
}

// Key management functions

// GenerateKeyPair generates a new Ed25519 key pair.
func GenerateKeyPair() (*KeyPair, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate key pair: %w", err)
	}

	return &KeyPair{
		PublicKey:  pub,
		PrivateKey: priv,
	}, nil
}

// SaveKeyPair saves a key pair to files.
func SaveKeyPair(keys *KeyPair, privateKeyPath, publicKeyPath string) error {
	// Save private key
	privData := base64.StdEncoding.EncodeToString(keys.PrivateKey)
	if err := os.WriteFile(privateKeyPath, []byte(privData), 0600); err != nil {
		return fmt.Errorf("failed to save private key: %w", err)
	}

	// Save public key
	pubData := base64.StdEncoding.EncodeToString(keys.PublicKey)
	if err := os.WriteFile(publicKeyPath, []byte(pubData), 0644); err != nil {
		return fmt.Errorf("failed to save public key: %w", err)
	}

	return nil
}

// LoadKeyPair loads a key pair from a private key file.
func LoadKeyPair(privateKeyPath string) (*KeyPair, error) {
	data, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read private key: %w", err)
	}

	privKey, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		return nil, fmt.Errorf("failed to decode private key: %w", err)
	}

	if len(privKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid private key size: %d", len(privKey))
	}

	// Derive public key from private key
	pubKey := privKey[32:]

	return &KeyPair{
		PublicKey:  ed25519.PublicKey(pubKey),
		PrivateKey: ed25519.PrivateKey(privKey),
	}, nil
}

// LoadPublicKey loads a public key from a file.
func LoadPublicKey(publicKeyPath string) (ed25519.PublicKey, error) {
	data, err := os.ReadFile(publicKeyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read public key: %w", err)
	}

	pubKey, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		return nil, fmt.Errorf("failed to decode public key: %w", err)
	}

	if len(pubKey) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid public key size: %d", len(pubKey))
	}

	return ed25519.PublicKey(pubKey), nil
}

// LoadAuthorizedKeys loads authorized client keys from a file.
// Format: clientID:base64-encoded-public-key (one per line)
func LoadAuthorizedKeys(path string) (map[string]ed25519.PublicKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read authorized keys: %w", err)
	}

	keys := make(map[string]ed25519.PublicKey)
	lines := splitLines(string(data))

	for i, line := range lines {
		line = trimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}

		// Parse line: clientID:publicKey
		parts := splitColon(line)
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid format on line %d: expected clientID:publicKey", i+1)
		}

		clientID := trimSpace(parts[0])
		pubKeyStr := trimSpace(parts[1])

		pubKey, err := base64.StdEncoding.DecodeString(pubKeyStr)
		if err != nil {
			return nil, fmt.Errorf("invalid public key on line %d: %w", i+1, err)
		}

		if len(pubKey) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("invalid public key size on line %d: %d", i+1, len(pubKey))
		}

		keys[clientID] = ed25519.PublicKey(pubKey)
	}

	return keys, nil
}

// SaveAuthorizedKeys saves authorized keys to a file.
func SaveAuthorizedKeys(keys map[string]ed25519.PublicKey, path string) error {
	content := "# Authorized client keys for VPN server\n"
	content += "# Format: clientID:base64-encoded-public-key\n\n"

	for clientID, pubKey := range keys {
		pubKeyStr := base64.StdEncoding.EncodeToString(pubKey)
		content += fmt.Sprintf("%s:%s\n", clientID, pubKeyStr)
	}

	return os.WriteFile(path, []byte(content), 0644)
}

// Helper functions for string manipulation (avoiding external dependencies)

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

func splitColon(s string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			parts = append(parts, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		parts = append(parts, s[start:])
	}
	return parts
}

func trimSpace(s string) string {
	start := 0
	end := len(s)
	
	for start < end && (s[start] == ' ' || s[start] == '\t' || s[start] == '\r' || s[start] == '\n') {
		start++
	}
	
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\r' || s[end-1] == '\n') {
		end--
	}
	
	return s[start:end]
}
