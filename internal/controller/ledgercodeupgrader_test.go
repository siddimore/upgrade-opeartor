/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"os"
	"testing"
)

func TestLoadServiceBusUpgradeQueueConfig(t *testing.T) {
	t.Setenv(ledgerUpgradeServiceBusConnectionStringEnvVar, "Endpoint=sb://example.servicebus.windows.net/;SharedAccessKeyName=RootManageSharedAccessKey;SharedAccessKey=abc123")
	t.Setenv(ledgerUpgradeServiceBusQueueNameEnvVar, "ledger-code-upgrades")

	config, err := loadServiceBusUpgradeQueueConfig()
	if err != nil {
		t.Fatalf("loadServiceBusUpgradeQueueConfig() returned error: %v", err)
	}

	if config.ConnectionString == "" {
		t.Fatal("expected connection string to be loaded")
	}

	if got, want := config.QueueName, "ledger-code-upgrades"; got != want {
		t.Fatalf("loadServiceBusUpgradeQueueConfig() queueName = %q, want %q", got, want)
	}
}

func TestLoadServiceBusUpgradeQueueConfigRequiresVariables(t *testing.T) {
	t.Setenv(ledgerUpgradeServiceBusConnectionStringEnvVar, "")
	t.Setenv(ledgerUpgradeServiceBusQueueNameEnvVar, "")

	_, err := loadServiceBusUpgradeQueueConfig()
	if err == nil {
		t.Fatal("expected loadServiceBusUpgradeQueueConfig() to fail when variables are missing")
	}
}

func TestCreateRequestIDIsDeterministic(t *testing.T) {
	t.Setenv("UNRELATED_ENV", "kept")

	first := createRequestID("abc-123", 7)
	second := createRequestID("abc-123", 7)
	third := createRequestID("abc-123", 8)

	if first == "" {
		t.Fatal("expected createRequestID() to return a value")
	}

	if first != second {
		t.Fatalf("expected deterministic request IDs, got %q and %q", first, second)
	}

	if first == third {
		t.Fatalf("expected generation change to alter request ID, got %q", third)
	}

	if got, want := os.Getenv("UNRELATED_ENV"), "kept"; got != want {
		t.Fatalf("expected unrelated env to be preserved, got %q want %q", got, want)
	}
}
