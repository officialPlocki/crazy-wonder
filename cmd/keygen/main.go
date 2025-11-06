// Key generation tool for multi-WAN bonding VPN authentication.
package main

import (
	"crypto/ed25519"
	"flag"
	"fmt"
	"os"

	"github.com/officialPlocki/crazy-wonder/pkg/auth"
)

var (
	outputDir    = flag.String("output", ".", "Output directory for keys")
	clientID     = flag.String("client-id", "", "Client ID (for client keys)")
	serverMode   = flag.Bool("server", false, "Generate server keys")
	addToAuth    = flag.String("add-to-auth", "", "Add client public key to server's authorized_keys file")
	clientPubKey = flag.String("client-pubkey", "", "Client public key file to add")
)

func main() {
	flag.Parse()

	if *addToAuth != "" {
		// Add client key to authorized keys
		if *clientID == "" || *clientPubKey == "" {
			fmt.Fprintf(os.Stderr, "Error: -client-id and -client-pubkey are required when using -add-to-auth\n")
			os.Exit(1)
		}

		if err := addClientKey(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("Successfully added client %s to %s\n", *clientID, *addToAuth)
		return
	}

	// Generate new keys
	if *serverMode {
		if err := generateServerKeys(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	} else {
		if *clientID == "" {
			fmt.Fprintf(os.Stderr, "Error: -client-id is required for client keys\n")
			flag.Usage()
			os.Exit(1)
		}

		if err := generateClientKeys(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	}
}

func generateServerKeys() error {
	fmt.Println("Generating server keys...")

	keys, err := auth.GenerateKeyPair()
	if err != nil {
		return fmt.Errorf("failed to generate key pair: %w", err)
	}

	privateKeyPath := fmt.Sprintf("%s/server_private.key", *outputDir)
	publicKeyPath := fmt.Sprintf("%s/server_public.key", *outputDir)

	if err := auth.SaveKeyPair(keys, privateKeyPath, publicKeyPath); err != nil {
		return fmt.Errorf("failed to save keys: %w", err)
	}

	// Create empty authorized_keys file
	authKeysPath := fmt.Sprintf("%s/authorized_keys", *outputDir)
	if _, err := os.Stat(authKeysPath); os.IsNotExist(err) {
		emptyKeys := make(map[string]ed25519.PublicKey)
		if err := auth.SaveAuthorizedKeys(emptyKeys, authKeysPath); err != nil {
			return fmt.Errorf("failed to create authorized_keys: %w", err)
		}
	}

	fmt.Printf("\nServer keys generated successfully:\n")
	fmt.Printf("  Private key: %s (keep this secret!)\n", privateKeyPath)
	fmt.Printf("  Public key:  %s\n", publicKeyPath)
	fmt.Printf("  Authorized keys: %s (add client public keys here)\n", authKeysPath)
	fmt.Printf("\nServer configuration:\n")
	fmt.Printf("  auth:\n")
	fmt.Printf("    enabled: true\n")
	fmt.Printf("    private_key: %s\n", privateKeyPath)
	fmt.Printf("    authorized_keys: %s\n", authKeysPath)

	return nil
}

func generateClientKeys() error {
	fmt.Printf("Generating client keys for: %s\n", *clientID)

	keys, err := auth.GenerateKeyPair()
	if err != nil {
		return fmt.Errorf("failed to generate key pair: %w", err)
	}

	privateKeyPath := fmt.Sprintf("%s/%s_private.key", *outputDir, *clientID)
	publicKeyPath := fmt.Sprintf("%s/%s_public.key", *outputDir, *clientID)

	if err := auth.SaveKeyPair(keys, privateKeyPath, publicKeyPath); err != nil {
		return fmt.Errorf("failed to save keys: %w", err)
	}

	fmt.Printf("\nClient keys generated successfully:\n")
	fmt.Printf("  Private key: %s (keep this secret!)\n", privateKeyPath)
	fmt.Printf("  Public key:  %s (share with server admin)\n", publicKeyPath)
	fmt.Printf("\nClient configuration:\n")
	fmt.Printf("  client_id: %s\n", *clientID)
	fmt.Printf("  auth:\n")
	fmt.Printf("    enabled: true\n")
	fmt.Printf("    private_key: %s\n", privateKeyPath)
	fmt.Printf("\nTo authorize this client on the server, run:\n")
	fmt.Printf("  ./keygen -add-to-auth=/path/to/authorized_keys -client-id=%s -client-pubkey=%s\n", 
		*clientID, publicKeyPath)

	return nil
}

func addClientKey() error {
	// Load client public key
	pubKey, err := auth.LoadPublicKey(*clientPubKey)
	if err != nil {
		return fmt.Errorf("failed to load client public key: %w", err)
	}

	// Load existing authorized keys
	authKeys, err := auth.LoadAuthorizedKeys(*addToAuth)
	if err != nil {
		// If file doesn't exist, create new map
		authKeys = make(map[string]ed25519.PublicKey)
	}

	// Add new key
	authKeys[*clientID] = pubKey

	// Save updated authorized keys
	if err := auth.SaveAuthorizedKeys(authKeys, *addToAuth); err != nil {
		return fmt.Errorf("failed to save authorized keys: %w", err)
	}

	return nil
}
