# Ticket Booking

Event ticket booking system built as small Go services.

- Event: create and read events and seat layouts
- Search: full-text event search
- Booking: seat holds and bookings
- Payment: Stripe payments and refunds
- Notification: ticket and status emails
- Waiting Room: queue for busy events
- Gateway: routing, auth, rate limits

Design: [ARCHITECTURE.md](ARCHITECTURE.md). Tickets: [.scratch/ticket-booking/issues/README.md](.scratch/ticket-booking/issues/README.md).

Run `make build`, `make test`, `make lint`.
