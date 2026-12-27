Terraform modules and environments.

- `smoke/`: one-off check of what Floci supports, see `docs/floci-support.md`. Run with `make smoke-tf`.
- `modules/messaging/`: all SNS topics, SQS queues and DLQs, written as data (`locals`) and created with `for_each`. No provider block: the environment root configures it.
- `envs/local/`: Floci provider (`http://localhost:4566`, dummy credentials) and the module call. Its `env_file` output becomes `messaging.env`.

## Messaging on Floci

Needs `make up` first.

| Command | What it does |
|---|---|
| `make tf-test` | Offline `terraform test` of the module with a mock provider. Checks names, FIFO or standard, queue settings, DLQ redrive, subscriptions. No Floci needed |
| `make tf-local-apply` | Creates the 36 resources (slow, see `docs/floci-support.md`) and writes `envs/local/messaging.env` |
| `make tf-local-verify` | Checks the applied stack: queue settings, each queue redrives to its own DLQ, `event-created` reaches both `booking-inventory-q` and `search-index-q`, FIFO delivery |
| `make tf-local-destroy` | Removes everything and deletes `messaging.env` |

`messaging.env` is git-ignored. It holds `SNS_TOPIC_<NAME>_ARN` and `SQS_<NAME>_URL` lines, with `<NAME>` the logical name upper-cased and `-` as `_` (`SNS_TOPIC_EVENT_CREATED_ARN`, `SQS_BOOKING_INVENTORY_Q_URL`). Services read it, they never build names.

To change topics, queues or subscriptions, edit `locals` in `modules/messaging/main.tf` and the expected sets in `modules/messaging/tests/messaging.tftest.hcl`. A new real-AWS environment is a new folder under `envs/` with its own provider block that calls the same module.

If an apply is interrupted, resources can be left in Floci and the next apply fails on name conflicts. Run `make tf-local-destroy`, or `make reset` to wipe Floci.
