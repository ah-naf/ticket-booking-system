# 05: Floci and Terraform smoke test

**What to build:** We know which AWS resources Terraform can really create on Floci before we plan infra around it. The result is written down.

**Blocked by:** 02 Docker Compose base stack

**Status:** done

- [x] `deploy/terraform/smoke/` configures the AWS provider with endpoint overrides pointing to `http://localhost:4566` and dummy credentials
- [x] `terraform apply` creates one S3 bucket, one SQS queue, one SNS topic, and a subscription between them. `terraform destroy` removes them
- [x] A short probe (one resource each) is attempted for: CloudFront distribution, ALB, ECS cluster, RDS instance, ElastiCache cluster, OpenSearch domain, SES identity
- [x] `docs/floci-support.md` records, per resource, one of: applies and works, applies but is API-only, fails. Include the exact error for failures
- [x] `make smoke-tf` runs the whole check and prints the result table
