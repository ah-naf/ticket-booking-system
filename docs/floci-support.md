# Floci support for Terraform

Result of `make smoke-tf` (`deploy/terraform/smoke/`) against `floci/floci` with `FLOCI_STORAGE_MODE=hybrid` and the Docker socket mounted. Run on 2026-12-21.

| Resource | Terraform resource | Result |
|---|---|---|
| S3 bucket | `aws_s3_bucket` | applies and works |
| SQS queue | `aws_sqs_queue`, `aws_sqs_queue_policy` | applies and works |
| SNS topic and SQS subscription | `aws_sns_topic`, `aws_sns_topic_subscription` | applies and works: a message published to the topic arrives in the queue |
| RDS Postgres | `aws_db_instance` | applies and works: Floci starts a real Postgres container. Endpoint is an IP and a proxy port (for example `172.19.0.2:7001`), reachable from the host |
| ElastiCache Redis | `aws_elasticache_cluster` | applies and works: Floci starts a real Valkey container. The reported address is `localhost:6379`, which on this stack is the compose Redis, not the new cluster. Do not use the endpoint output locally |
| CloudFront distribution | `aws_cloudfront_distribution` | applies, function not checked |
| ALB | `aws_lb` (plus VPC and two subnets) | applies, function not checked |
| ECS cluster | `aws_ecs_cluster` | applies, function not checked |
| OpenSearch domain | `aws_opensearch_domain` | applies, function not checked |
| SES identity | `aws_ses_email_identity` | applies. Sending works (ticket 31, SES API `VerifyEmailIdentity` and `SendEmail`): an unverified sender gets `MessageRejected`, and `GET /_aws/ses` lists what was sent |

"Applies, function not checked" means `terraform apply` and `destroy` succeed. Nobody has yet sent traffic through the resource. Treat these as API-only until a later ticket proves more.

No resource failed in the final run.

## Messaging module (ticket 20)

Checked on 2026-12-26 with `make tf-local-apply` and `make tf-local-verify`.

| Feature | Result |
|---|---|
| FIFO SNS topic (`fifo_topic`) feeding a FIFO SQS queue, raw message delivery | applies and works: publish with `MessageGroupId` and `MessageDeduplicationId`, the raw body arrives |
| FIFO DLQ and `redrive_policy` (`maxReceiveCount = 5`) | applies, settings read back correctly. A message moving to the DLQ after 5 receives works on a standard queue with the same `RedrivePolicy` (ticket 22, `pkg/consumer`). Not tested on a FIFO queue |
| Standard topic to two standard queues (fan-out) | applies and works |

So the standard-queue fallback is not needed: all FIFO queues in `ARCHITECTURE.md` are FIFO locally too. Names must end in `.fifo`, see `docs/contracts.md`.

- Each `aws_sqs_queue_policy` takes about 25 s to create. A full apply (36 resources) is slow, it is not hung.
- The ticket asks for an AWS CLI check. The delivery check in `deploy/terraform/envs/local/verify.sh` uses `curl --aws-sigv4` because of the CLI crash below.

## Things that went wrong on the way

- **No Docker socket, no data stores.** The first run mounted no `/var/run/docker.sock`. `aws_opensearch_domain` then never became ready and `terraform destroy` hung past the provider's 60 minute default. RDS, ElastiCache and OpenSearch need the socket so Floci can start containers. The compose file now mounts it. This gives the Floci container control of the host Docker daemon, so use it for local development only.
- **Probe timeout.** Every probe that waits for readiness uses `probe_timeout` (default `3m`). On real AWS set `TF_VAR_probe_timeout=60m`.
- **AWS CLI 2.31 on Python 3.14 crashes** with `badly formed help string` on `aws sns publish` and `aws sqs receive-message`. The delivery check in `run.sh` calls the query API with `curl --aws-sigv4` instead.

## Running it

```sh
make smoke-tf                               # Floci at http://localhost:4566, needs `make up`
SMOKE_PROBES="ecs ses" make smoke-tf        # only some probes
```

Real AWS account (creates billable resources, then destroys them; RDS, OpenSearch and CloudFront take a long time and cost money):

```sh
export AWS_ACCESS_KEY_ID=... AWS_SECRET_ACCESS_KEY=... AWS_REGION=eu-west-1
TF_VAR_probe_timeout=60m SMOKE_ENDPOINT= SMOKE_PROBES="ecs ses" make smoke-tf
```

An empty `SMOKE_ENDPOINT` removes the Floci endpoint overrides and dummy credentials. The same Terraform then talks to real AWS. `ses_email` (default `smoke@example.com`) and `prefix` are variables, so change them if the defaults clash in your account.
