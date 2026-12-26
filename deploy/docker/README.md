Dockerfiles, one per service. `gateway.Dockerfile` builds the nginx gateway from `deploy/nginx/`.

`postgres/init.sh` creates one schema and one login role per service (`event`, `booking`, `payment`, `notification`). Each role owns its schema and has no access to the others. It runs only when the Postgres volume is first created, so run `make reset` after changing it. Role passwords are `<SERVICE>_DB_PASSWORD` in `.env`.
