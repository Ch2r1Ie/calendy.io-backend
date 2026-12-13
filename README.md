# calendy.io backend

Go API (Echo, plain `database/sql` with pgx) for the static Next.js frontend in `../frontend`. Sign-in and 2FA run in the browser through Supabase; this API verifies the Supabase JWT. Big picture: `../ARCHITECTURE.md`.

## Run

```sh
cp .env.template .env.local   # fill in the values
make run                      # loads .env.local and runs
make check                    # gofmt, go vet, go build: must be clean
```

## Where things are

- `main.go`: wiring, global middleware and every route
- `app/<feature>/`: handler, service, model, constant per feature
- `db/repo/`: queries behind interfaces; `sql/schema/` (see `sql/README.md`)
- `http/<service>/`: outside APIs, all on `http/httpx`
- `spec/`: one plain-text spec per route group (index: `spec/README.md`)
- `.claude/skills/go-backend`, `.claude/skills/auth`: layout, code style, API contract, auth
