# ledger-cu-operator

## Description

`ledger-cu-operator` manages `LedgerCodeUpgrade` custom resources for Ledger
application version upgrades.

The operator reconciles upgrade requests, records status, and publishes work
to Azure Service Bus. KEDA watches that queue and creates upgrade Jobs to do
the actual upgrade work. This keeps the controller focused on desired state
and lets the Job worker handle the long-running upgrade process.

### How it works

1. A user creates a `LedgerCodeUpgrade` resource.
2. The operator validates the request and queues an upgrade message.
3. KEDA sees the Azure Service Bus queue depth and creates a Job.
4. The Job runs the upgrade worker container and performs the upgrade.
5. The operator keeps reconciling the resource and updates status.

### Core pieces

- [API](./api/v1alpha1/ledgercodeupgrade_types.go): defines `currentVersion`,
  `targetVersion`, and status fields like `phase`, `requestId`, and
  `observedGeneration`
- [Controller](./internal/controller/ledgercodeupgrade_controller.go):
  generates a deterministic request ID, publishes upgrade messages, and keeps
  the CR status in sync
- [KEDA manifests](./config/keda/): define the Azure Service Bus trigger and
  placeholder upgrade Job
- [Helm chart](./dist/chart/): packages the operator, Service Bus settings,
  and optional KEDA resources

## Getting Started

### Prerequisites

- go version v1.24.6+
- docker version 17.03+
- kubectl version v1.11.3+
- Access to a Kubernetes v1.11.3+ cluster

### Deploy the operator

Build and push the manager image:

```sh
make docker-build docker-push IMG=<some-registry>/ledger-cu-operator:tag
```

Install the CRDs:

```sh
make install
```

Deploy the controller:

```sh
make deploy IMG=<some-registry>/ledger-cu-operator:tag
```

### Create an upgrade request

Apply the sample custom resource from [config/samples/](/Users/siddharthmore/ledger-cu-operator/config/samples/):

```sh
kubectl apply -k config/samples/
```

The sample sets `currentVersion: 1.0.0` and `targetVersion: 1.1.0`.

## Helm and KEDA

The repository includes a Helm chart under [dist/chart/](/Users/siddharthmore/ledger-cu-operator/dist/chart).

Deploy with:

```sh
make helm-deploy IMG=<registry>/ledger-cu-operator:tag
```

To enable KEDA-driven upgrade Jobs:

- set `keda.enabled=true`
- provide an Azure Service Bus connection secret
- set `keda.worker.image.repository` and the worker command/args

The chart can also create the Service Bus secret if you set
`serviceBus.createSecret=true`.

## Uninstall

Delete sample resources:

```sh
kubectl delete -k config/samples/
```

Remove the CRDs:

```sh
make uninstall
```

Remove the controller:

```sh
make undeploy
```

## Project Distribution

Build a standalone installer:

```sh
make build-installer IMG=<some-registry>/ledger-cu-operator:tag
```

Then apply the generated bundle:

```sh
kubectl apply -f https://raw.githubusercontent.com/<org>/ledger-cu-operator/<tag or branch>/dist/install.yaml
```

## Contributing

Run `make help` for available targets.

More information can be found via the [Kubebuilder Documentation](https://book.kubebuilder.io/introduction.html)

## License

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
