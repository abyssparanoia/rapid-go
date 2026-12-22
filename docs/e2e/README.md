# E2E Test

This directory contains the E2E test suite for verifying the complete API flow.

## Directory Structure

```
docs/e2e/
├── run_e2e.sh              # Orchestrator: builds server, runs all tests
├── common.sh               # Shared helpers, config, state variables
├── check_e2e_coverage.sh   # CI coverage enforcement vs swagger.json
├── tests/
│   ├── health.sh           # Prerequisites & health check
│   ├── admin_setup.sh      # Admin creation + token retrieval
│   ├── cli_create_root_admin.sh  # CLI task command: create-root-admin
│   ├── admin_tenant.sh     # Admin tenant CRUD
│   ├── admin_staff.sh      # Admin staff CRUD
│   ├── staff_me.sh         # Staff me/tenant APIs
│   ├── staff_list.sh       # Staff list/get APIs
│   └── staff_signup.sh     # Staff signup flow
└── README.md
```

## Endpoint Coverage

All 22 endpoints are covered with `# @e2e` annotations:

| File | Endpoints |
|------|-----------|
| `health.sh` | `GET /v1/deep_health_check` |
| `admin_setup.sh` | `POST /debug/v1/admins/-/id_token` |
| `admin_tenant.sh` | `GET/POST/PATCH/DELETE /admin/v1/tenants[/{id}]` |
| `admin_staff.sh` | `POST /admin/v1/assets/-/presigned_url`, `GET/POST/PATCH /admin/v1/staffs[/{id}]` |
| `staff_me.sh` | `POST /debug/v1/staffs/-/id_token`, `GET/PATCH /staff/v1/me`, `GET/PATCH /staff/v1/me/tenant`, `POST /staff/v1/assets/-/presigned_url` |
| `staff_list.sh` | `GET /staff/v1/staffs`, `GET /staff/v1/staffs/{staff_id}` |
| `staff_signup.sh` | `POST /debug/v1/staffs/-/auth_uid`, `POST /staff/v1/me:signup` |

## Prerequisites

### 1. Start Infrastructure Services

```bash
docker compose up -d
```

### 2. Run Database Migrations

```bash
make migrate.up
```

### 3. Initialize Cognito User Pools

```bash
make init.local.cognito
```

## Running Tests

### Full E2E test (auto-builds and starts server)

```bash
make e2e
```

This automatically:
1. Builds the CLI binary (`make build`)
2. Starts the HTTP server in the background
3. Runs all test functions in dependency order
4. Stops the server and cleans up on exit (pass or fail)

### Check endpoint coverage

```bash
make e2e.cover
```

Reports any endpoints in `schema/openapi/rapid/*/api.swagger.json` that lack `# @e2e` annotations.

### Manual run (server already running)

```bash
bash docs/e2e/run_e2e.sh
```

## Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `BASE_URL` | `http://localhost:8080` | API server base URL |
| `CLI_PATH` | `.bin/app-cli` | Path to CLI binary |
| `ADMIN_EMAIL` | auto-generated | Admin user email |
| `ADMIN_DISPLAY_NAME` | auto-generated | Admin display name |
| `STAFF_EMAIL` | auto-generated | Staff user email |
| `STAFF_DISPLAY_NAME` | auto-generated | Staff display name |
| `TENANT_NAME` | auto-generated | Test tenant name |
| `POSTGRES_CONTAINER` | `rapid-go-postgresql-1` | PostgreSQL Docker container name |

## When to Add or Update Tests

A PR that adds or changes observable behavior of the service (an API endpoint, a CLI task command, a job, a webhook or other external integration) includes the matching e2e addition or update in the same PR. When the behavior of an existing endpoint changes, update the existing e2e for it. When a PR needs no e2e change (internal refactor, test-only, docs), the PR description says so in one line.

`make e2e.cover` and the CI job `e2e-coverage` only check that every endpoint in swagger has a `# @e2e` annotation. They report a new endpoint without e2e, but they cannot see that the behavior of an already-annotated endpoint changed, so that update has to be made and reviewed by hand.

## Adding New Tests

### 1. Add `# @e2e` annotation

Every `curl` call that tests an API endpoint must have a `# @e2e METHOD /path` comment directly above it:

```bash
# @e2e GET /admin/v1/examples
response=$(curl -s "$BASE_URL/admin/v1/examples" \
    -H "Authorization: Bearer $ADMIN_TOKEN")
```

### 2. Place in the correct test file

Add the test function to the appropriate resource file in `tests/`. If the resource doesn't exist, create a new file.

### 3. Register in `run_e2e.sh`

Add the function call to the appropriate phase in `main()` in `run_e2e.sh`.

### 4. Verify coverage

```bash
make e2e.cover
```

## Adding Tests for CLI Task Commands

A CLI task command (`"$CLI_PATH" task <command>`) is tested by running the built binary from a test function in `tests/`. `tests/cli_create_root_admin.sh` is the example to copy: it tests `task create-root-admin`.

1. Create `tests/cli_<command>.sh` with a function `test_cli_<command>`. The function calls `"$CLI_PATH" task <command>` with the flags under test and captures the exit code without `|| true`, so that a failing command fails the test. A task command panics on error, which shows up as a non-zero exit code.
2. Check the exit code, then the output the command promises (for `create-root-admin`, the `AdminID:`, `AuthUID:` and `Password:` lines).
3. Check the resulting state through the API. For `create-root-admin`, the test signs in with the printed credentials through the debug ID-token endpoint. Query the database with `run_psql` only when no API shows the state.
4. Add a failure case when the command has one, such as running it again with the same input and expecting a non-zero exit code.
5. Use values that no other test uses (derive them from `TEST_ID`), and keep the results in `local` variables so that shared state such as `ADMIN_TOKEN` is not overwritten.
6. Register the function in `main()` in `run_e2e.sh`, in the phase where its prerequisites exist. `create-root-admin` needs the running server for the sign-in, so it runs right after the admin setup phase.

`make e2e.cover` does not check task commands. Nothing fails when a command has no test, so adding the test and registering it in `run_e2e.sh` are done by hand and checked in review.

The CI `e2e` job builds the binary on the runner, and the binary inherits the job's environment. A command that needs environment variables beyond those already set in the `e2e` job in `.github/workflows/ci.yml` needs them added there.

## Testing Jobs, Workers and Webhooks

This template has no jobs, workers or webhooks, so there is no example. When a project adds one, its e2e test triggers the work (for example by calling the endpoint that enqueues a job, or by posting a webhook request), runs the processing step synchronously inside the test (the local stand-in for the batch runner or the queue consumer), and asserts on the resulting state through the API or the database. A test that only checks that the process starts or does not panic is not coverage for a behavior change.

## Troubleshooting

### Server not reachable

Ensure Docker Compose services are running: `docker compose up -d`

### Database not connected

Run migrations: `make migrate.up`

### Authentication failed

Initialize Cognito: `make init.local.cognito` and verify `ENV=local` in `.envrc`

### Admin already exists

Use a different email: `ADMIN_EMAIL=other@example.com make e2e`

### Reset everything

```bash
docker compose down -v
docker compose up -d
make migrate.up
make init.local.cognito
```
