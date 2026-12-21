# 43: Payment: gateway port with fake and Stripe adapters

**What to build:** The Payment Service can create and refund payments through one interface. Tests use a fake, real runs use Stripe test mode.

**Blocked by:** 03 Shared service bootstrap (`pkg/service`)

**Status:** ready-for-agent

- [ ] New service under `services/payment/` using the shared bootstrap and schema `payment`
- [ ] Interface `PaymentGateway`: create intent (amount, currency, idempotency key, metadata) returning intent id and `client_secret`; get intent status; refund an intent
- [ ] `fake` implementation, deterministic, usable in tests and in offline local runs (selected by config)
- [ ] `stripe` implementation using the standard library `net/http` against the Stripe REST API with the `Idempotency-Key` header. Secret key from environment
- [ ] Contract test suite runs against both implementations. The Stripe one only runs when a test key is set
- [ ] Calling create twice with the same idempotency key returns the same intent (both implementations)
