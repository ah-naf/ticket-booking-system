# 69: Static pages: event page and waiting room page

**What to build:** A visitor can open an event page and a waiting room page that shows queue position and sends them on when admitted.

**Blocked by:** 14 Waiting Room: status returns token when admitted, 63 Terraform: static site and CDN module

**Status:** ready-for-agent

- [ ] Plain HTML, CSS, and a small amount of JavaScript under `web/` (no framework)
- [ ] Event page loads `GET /events/{id}` and seat map, shows seats, lets a logged-in user hold a seat
- [ ] Waiting room page joins the queue, polls status every 3 seconds, shows position, and when admitted stores the token and redirects to the event page
- [ ] Files uploaded to the S3 bucket by `make deploy-web` against Floci, and served locally by the gateway in dev
- [ ] Page works against `localhost:8080` with a pasted access token (full login redirect is out of scope)
