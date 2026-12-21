# 62: Terraform: data stores module

**What to build:** One module describes Postgres, Redis, and search for a real environment, and applies on Floci.

**Blocked by:** 05 Floci and Terraform smoke test

**Status:** ready-for-agent

- [ ] Module `deploy/terraform/modules/datastores/`: RDS Postgres instance, ElastiCache Redis, OpenSearch domain, with variables for sizes and a Multi-AZ switch (off locally)
- [ ] Applied by the `local` environment on Floci where `docs/floci-support.md` says it works. Resources that are API-only there are still created and pass `terraform validate` and `plan`
- [ ] Outputs expose connection endpoints. Secrets (DB password) generated and stored in Secrets Manager, not in plain outputs
