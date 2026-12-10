# leafnet

[![CI](https://github.com/alexanderi96/leafnet/actions/workflows/ci.yml/badge.svg)](https://github.com/alexanderi96/leafnet/actions/workflows/ci.yml)

A small Go web application for building and exploring family trees. People and their parent relationships live in Neo4j as a graph, and the browser renders them as an interactive 3D force-directed graph.

It is deliberately small: standard library HTTP server and templates, five direct dependencies, one static binary.

## Features

- Sign-up and login with bcrypt-hashed passwords and signed session cookies
- Add, edit and delete people, each with up to two parents
- Interactive 3D family graph with switchable DAG layouts (top-down, bottom-up, radial, free); any person's ancestors can be shown on their own
- Sortable, searchable people table and upcoming anniversaries on the home page
- People can be edited and deleted only by the user who created them

## Quick start

Needs Docker with the Compose plugin.

```bash
LEAFNET_SESSION_KEY=$(openssl rand -hex 32) docker compose up --build
```

Then open <http://localhost:8080> and sign up. Compose starts Neo4j 4.4 and the app; the database is not exposed outside the Compose network.

## Running without Docker

With Go 1.25+ and a reachable Neo4j 4.4:

```bash
cp config.example.toml ~/.config/leafnet/config.toml   # then edit it
export LEAFNET_SESSION_KEY=$(openssl rand -hex 32)
go run .
```

## Configuration

Settings come from an optional TOML file (`-config path`, default `~/.config/leafnet/config.toml` if it exists) and from environment variables, which take precedence. See [`config.example.toml`](config.example.toml).

| TOML key | Environment variable | Required | Notes |
|---|---|---|---|
| `neo4j_endpoint` | `LEAFNET_NEO4J_ENDPOINT` | yes | Neo4j host |
| `neo4j_port` | `LEAFNET_NEO4J_PORT` | yes | Bolt port, usually `7687` |
| `neo4j_username` | `LEAFNET_NEO4J_USERNAME` | yes | |
| `neo4j_password` | `LEAFNET_NEO4J_PASSWORD` | yes | |
| `neo4j_database` | `LEAFNET_NEO4J_DATABASE` | no | defaults to the server's default database |
| `leafnet_port` | `LEAFNET_PORT` | yes | HTTP listen port |
| `cookie_secure` | `LEAFNET_COOKIE_SECURE` | no | `false` allows the session cookie over plain HTTP; local development only |
| — | `LEAFNET_SESSION_KEY` | yes | at least 32 bytes; environment only, so it never appears in `ps` |

## How it works

### Structure

```
main.go          startup, HTTP server with timeouts, graceful shutdown
config/          TOML + environment configuration
db/              Neo4j driver and every Cypher query
sessions/        signed cookie sessions (gorilla/sessions)
views/           routes, handlers, template rendering
templates/       embedded HTML pages and layouts
types/           Person, User and the template context
internal/dbtest/ wiring for the Neo4j integration tests
```

### Request flow

`views.Routes` registers method-specific routes (`GET /graph`, `POST /delete`, …) on a standard `http.ServeMux`, wrapped in `http.CrossOriginProtection`. Pages that need a user go through `requiresLogin`, which reads the session, loads the user and builds a fresh template context for that request only, then calls the handler with it. Templates render into a buffer first, so a template error turns into a clean 500 instead of a half-written page.

### Data model

`Person` and `User` are Neo4j nodes sharing a UUID, timestamps and (for people) the owner's user name. Parenthood is a `PARENT_OF` relationship. Saving a person is a single Cypher statement that upserts the node and replaces its incoming `PARENT_OF` edges; the owner is set only when the node is created. Uniqueness of user emails, user names and UUIDs is enforced by database constraints created at startup, so concurrent sign-ups cannot create duplicates.

A family tree is a DAG, and "all ancestors of X" is a single variable-length match (`<-[:PARENT_OF*0..]-`), which is why the data lives in a graph database.

### Security

- **Injection**: user input reaches Cypher only as query parameters. A test feeds injection payloads, including one that would bypass the login, to every query that takes input.
- **CSRF**: every state-changing route is POST-only, and cross-origin POSTs are rejected via `Sec-Fetch-Site`/`Origin` checks (`http.CrossOriginProtection`). Session cookies are `SameSite=Lax`.
- **Sessions**: cookies are signed, `HttpOnly`, `Secure` by default and expire after one hour, which the signature check also enforces. Logout deletes the cookie.
- **Authorization**: edits and deletes are checked against the person's owner on the server; the read-only form in the UI is only a convenience.
- **Passwords**: bcrypt; the hash is never loaded into the template context.

## Testing

```bash
go test ./...                       # unit tests; integration tests skip without a database

docker run -d --rm -p 7687:7687 -e NEO4J_AUTH=neo4j/leafnet-test neo4j:4.4
LEAFNET_NEO4J_ENDPOINT=localhost LEAFNET_NEO4J_PORT=7687 \
LEAFNET_NEO4J_USERNAME=neo4j LEAFNET_NEO4J_PASSWORD=leafnet-test \
go test -race ./...                 # unit + integration tests against Neo4j
```

The integration tests drive the real HTTP handlers through `httptest` with one cookie jar per user: sign-up, login, ownership checks, account deletion, and a concurrent check that two logged-in users never see each other's data. They create uniquely named data and delete it afterwards.

CI (GitHub Actions) runs gofmt, `go vet`, staticcheck, govulncheck and the full test suite with the race detector against a Neo4j service container, and builds the Docker image.

## Known limitations

- **Neo4j driver**: the app uses `neo4j-go-driver` v1.8, which speaks Bolt 3/4.0: it cannot talk to Neo4j 5.x, and the schema constraints need 4.4, so Neo4j 4.4 is the only supported version. Moving to the v5 driver (new module path, context-aware API) is the next step.
- **Shared tree**: every logged-in user can view every person; ownership only restricts changes.
- **Scale**: each page loads all people (for select boxes and the events table). Fine for family-sized trees, not for very large ones.
- **Transport**: Bolt runs unencrypted, which assumes the database sits on a private network as in the Compose setup. The app itself expects TLS to be terminated by a reverse proxy.
- No rate limiting on login.

## License

GPL-3.0, see [LICENSE](LICENSE).
