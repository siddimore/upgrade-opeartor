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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"
)

const (
	ledgerUpgradeServiceBusConnectionStringEnvVar = "LEDGER_UPGRADE_SERVICEBUS_CONNECTION_STRING"
	ledgerUpgradeServiceBusQueueNameEnvVar        = "LEDGER_UPGRADE_SERVICEBUS_QUEUE_NAME"
)

type LedgerCodeUpgrader struct {
	client    *azservicebus.Client
	queueName string
}

type DisabledUpgradeQueue struct {
	err error
}

type serviceBusUpgradeQueueConfig struct {
	ConnectionString string
	QueueName        string
}

func NewLedgerCodeUpgrader(
	connectionString string,
	queueName string,
) (*LedgerCodeUpgrader, error) {
	config := serviceBusUpgradeQueueConfig{
		ConnectionString: connectionString,
		QueueName:        queueName,
	}
	if err := config.validate(); err != nil {
		return nil, err
	}

	client, err := azservicebus.NewClientFromConnectionString(
		config.ConnectionString,
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("create service bus client: %w", err)
	}

	return &LedgerCodeUpgrader{
		client:    client,
		queueName: config.QueueName,
	}, nil
}

func NewLedgerCodeUpgraderFromEnv() (UpgradeQueue, error) {
	config, err := loadServiceBusUpgradeQueueConfig()
	if err != nil {
		return &DisabledUpgradeQueue{err: err}, err
	}

	queue, err := NewLedgerCodeUpgrader(
		config.ConnectionString,
		config.QueueName,
	)
	if err != nil {
		return &DisabledUpgradeQueue{err: err}, err
	}

	return queue, nil
}

func (u *LedgerCodeUpgrader) SendUpgrade(
	ctx context.Context,
	msg UpgradeMessage,
) error {
	payload, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal upgrade message: %w", err)
	}

	sender, err := u.client.NewSender(u.queueName, nil)
	if err != nil {
		return fmt.Errorf("create sender for service bus queue %q: %w", u.queueName, err)
	}

	sendErr := sender.SendMessage(ctx, &azservicebus.Message{
		ApplicationProperties: map[string]any{
			"ledgerName":     msg.LedgerName,
			"namespace":      msg.Namespace,
			"currentVersion": msg.CurrentVersion,
			"targetVersion":  msg.TargetVersion,
		},
		Body:          payload,
		ContentType:   ptrTo("application/json"),
		CorrelationID: ptrTo(msg.RequestID),
		MessageID:     ptrTo(msg.RequestID),
		Subject:       ptrTo("LedgerCodeUpgrade"),
	}, nil)
	closeErr := sender.Close(ctx)

	if sendErr != nil {
		sendError := fmt.Errorf(
			"send upgrade request %q to service bus queue %q: %w",
			msg.RequestID,
			u.queueName,
			sendErr,
		)
		if closeErr != nil {
			return errors.Join(
				sendError,
				fmt.Errorf("close service bus sender for queue %q: %w", u.queueName, closeErr),
			)
		}

		return sendError
	}

	if closeErr != nil {
		return fmt.Errorf("close service bus sender for queue %q: %w", u.queueName, closeErr)
	}

	return nil
}

func (q *DisabledUpgradeQueue) SendUpgrade(
	context.Context,
	UpgradeMessage,
) error {
	return q.err
}

func createRequestID(uid string, generation int64) string {
	hash := sha256.Sum256(fmt.Appendf(nil, "%s:%d", uid, generation))
	return hex.EncodeToString(hash[:16])
}

func loadServiceBusUpgradeQueueConfig() (serviceBusUpgradeQueueConfig, error) {
	config := serviceBusUpgradeQueueConfig{
		ConnectionString: strings.TrimSpace(os.Getenv(ledgerUpgradeServiceBusConnectionStringEnvVar)),
		QueueName:        strings.TrimSpace(os.Getenv(ledgerUpgradeServiceBusQueueNameEnvVar)),
	}

	if err := config.validate(); err != nil {
		return serviceBusUpgradeQueueConfig{}, err
	}

	return config, nil
}

func (c serviceBusUpgradeQueueConfig) validate() error {
	switch {
	case c.ConnectionString == "" && c.QueueName == "":
		return fmt.Errorf(
			"%s and %s must be set",
			ledgerUpgradeServiceBusConnectionStringEnvVar,
			ledgerUpgradeServiceBusQueueNameEnvVar,
		)
	case c.ConnectionString == "":
		return fmt.Errorf("%s must be set", ledgerUpgradeServiceBusConnectionStringEnvVar)
	case c.QueueName == "":
		return fmt.Errorf("%s must be set", ledgerUpgradeServiceBusQueueNameEnvVar)
	default:
		return nil
	}
}

func ptrTo[T any](value T) *T {
	return &value
}
