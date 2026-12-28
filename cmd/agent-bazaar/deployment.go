package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zain08816/agent-bazaar/internal/auth"
	"github.com/zain08816/agent-bazaar/internal/market"
)

func loadSecretFiles() error {
	for _, name := range []string{
		"AGENT_BAZAAR_API_KEY",
		"AGENT_BAZAAR_DIRECTORY_KEY",
		"AGENT_BAZAAR_MERCHANT_KEY",
		"AGENT_BAZAAR_LLM_API_KEY",
	} {
		path := os.Getenv(name + "_FILE")
		if path == "" {
			continue
		}
		if os.Getenv(name) != "" {
			return fmt.Errorf("set only one of %s and %s_FILE", name, name)
		}
		value, err := readSecret(path)
		if err != nil {
			return fmt.Errorf("%s_FILE: %w", name, err)
		}
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	return nil
}

func readSecret(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	value := strings.TrimSpace(string(b))
	if value == "" {
		return "", fmt.Errorf("%s is empty", path)
	}
	return value, nil
}

func cmdHealthcheck(args []string) int {
	return report(func() error {
		if len(args) != 1 {
			return errors.New("usage: agent-bazaar healthcheck URL")
		}
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get(args[0])
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return fmt.Errorf("health check returned HTTP %d", resp.StatusCode)
		}
		return nil
	}())
}

type agentKey struct {
	Role    string `json:"role"`
	AgentID string `json:"agentId"`
	KeyEnv  string `json:"keyEnv,omitempty"`
	KeyFile string `json:"keyFile,omitempty"`
}

// cmdInitSecrets creates separate credentials for the services in compose.yaml.
// Existing credentials are preserved across restarts.
func cmdInitSecrets(args []string) int {
	fs := flag.NewFlagSet("init-secrets", flag.ExitOnError)
	dir := fs.String("dir", "/run/agent-bazaar", "directory containing one subdirectory per service")
	mount := fs.String("mount", "/run/agent-bazaar", "directory where each service reads its credentials")
	_ = fs.Parse(args)
	return report(func() error {
		write := func(service, name string, data []byte) error {
			d := filepath.Join(*dir, service)
			if err := os.MkdirAll(d, 0o700); err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(d, name), data, 0o600)
		}
		writeJSONFile := func(service, name string, value any) error {
			b, err := json.MarshalIndent(value, "", "  ")
			if err != nil {
				return err
			}
			return write(service, name, append(b, '\n'))
		}
		secret := func(service, name string) (string, error) {
			path := filepath.Join(*dir, service, name)
			value, err := readSecret(path)
			if err == nil {
				return value, nil
			}
			if !errors.Is(err, os.ErrNotExist) {
				return "", err
			}
			value = auth.Secret()
			return value, write(service, name, []byte(value+"\n"))
		}

		merchants := []string{"merchant-premium", "merchant-budget", "merchant-warranty"}
		for _, service := range append([]string{"buyer", "directory"}, merchants...) {
			if _, err := secret(service, "admin"); err != nil {
				return err
			}
		}
		directoryAdmin, err := secret("directory", "admin")
		if err != nil {
			return err
		}
		creds := market.Credentials{Directory: directoryAdmin, Merchants: map[string]string{}}
		directoryKeys := []agentKey{}
		for _, id := range merchants {
			buyerKey, err := secret(id, "buyer-key")
			if err != nil {
				return err
			}
			creds.Merchants[id] = buyerKey
			directoryKey, err := secret(id, "directory-key")
			if err != nil {
				return err
			}
			if err := write("directory", id+"-key", []byte(directoryKey+"\n")); err != nil {
				return err
			}
			directoryKeys = append(directoryKeys, agentKey{
				Role: "merchant", AgentID: id, KeyFile: filepath.Join(*mount, id+"-key"),
			})
			if err := writeJSONFile(id, "agent-keys.json", []agentKey{{
				Role: "buyer-gateway", AgentID: "buyer-service", KeyFile: filepath.Join(*mount, "buyer-key"),
			}}); err != nil {
				return err
			}
		}
		if err := writeJSONFile("directory", "agent-keys.json", directoryKeys); err != nil {
			return err
		}
		if err := writeJSONFile("buyer", "credentials.json", creds); err != nil {
			return err
		}
		fmt.Println("Service credentials are ready.")
		return nil
	}())
}
