# RAPID GO

## Project Overview

Go-based gRPC API server with HTTP API via gRPC-Gateway.

**Architecture**: Layered Architecture + Domain-Driven Design (DDD)

## Tech Stack

| Category | Technology |
|----------|------------|
| Language | Go 1.25+ |
| API | gRPC + gRPC-Gateway |
| Database | MySQL / PostgreSQL (SQLBoiler ORM), Spanner (yo) |
| Auth | Firebase Auth, AWS Cognito |
| Storage | Google Cloud Storage, AWS S3 |

## Key Commands

| Command | Description |
|---------|-------------|
| `make http.dev` | Start server with hot reload |
| `make migrate.create` | Create new migration file |
| `make migrate.up` | Run migrations + generate SQLBoiler |
| `make generate.buf` | Generate Protocol Buffers code |
| `make generate.mock` | Generate mock files |
| `make test` | Run all tests |
| `make lint.go` | Lint Go code |
| `make e2e` | Run E2E tests (requires server running) |

## Layer Dependencies

```
Infrastructure → Usecase → Domain
     ↓              ↓         ↓
  (implements)  (uses)    (no deps)
```

- **Domain**: No external dependencies - pure business logic only
- **Usecase**: Depends only on domain layer
- **Infrastructure**: Implements interfaces defined in domain/usecase

## Rules & Guidelines

Detailed coding rules are organized by theme in `.claude/rules/`:

| Rule File | Applies To | Description |
|-----------|------------|-------------|
| `implementation-structure.md` | `internal/usecase/**`, `internal/domain/service/**`, `internal/infrastructure/**` | Implementation-layer baseline: no package-level private functions (logic needing the struct's deps is a receiver method), pointer receivers, gather inputs then build the result once |
| `domain-model.md` | `internal/domain/model/**` | Domain model conventions, state change methods |
| `domain-service.md` | `internal/domain/service/**` | Domain service patterns |
| `domain-errors.md` | `internal/domain/errors/**` | Error definition patterns |
| `repository.md` | `repository/** + marshaller/**` | Repository & marshaller patterns |
| `usecase-interactor.md` | `internal/usecase/**` | Interactor implementation, external service sync |
| `grpc-handler.md` | `internal/infrastructure/grpc/**` | gRPC handler patterns |
| `testing.md` | `**/*_test.go` | Testing conventions |
| `proto-definition.md` | `schema/proto/**` | Protocol Buffers style |
| `migration.md` | `db/{mysql,postgresql,spanner}/**` | Database migration patterns |
| `dependency-injection.md` | `internal/infrastructure/dependency/**` | DI configuration |
| `invitation-workflow.md` | `*invitation*` | Invitation/approval flow patterns |
| `external-service-integration.md` | `cognito/**`, `firebase/**`, `*authentication*`, IdP-syncing usecases | Auth (Cognito/Firebase) integration patterns |
| `webhook-implementation.md` | `**/*webhook*` | Webhook endpoint patterns (HTTP → gRPC routing) |
| `job-system.md` | `**/*job*` | Async job queue patterns (SNS/SQS → AWS Batch) |
| `worker-pattern.md` | `**/*worker*` | Background worker patterns (SQS/Pub/Sub subscribers) |
| `cli-command-pattern.md` | `internal/infrastructure/cmd/internal/task_cmd/**`, `internal/usecase/task_*` | CLI command implementation patterns (`./app task` commands) |
| `package-placement.md` | `internal/pkg/**`, `internal/domain/**` | Where to put new packages — pkg is domain-agnostic only |
| `object-storage-paths.md` | `internal/domain/model/asset.go`, `s3/**`, `gcs/**`, `job_*` | S3/GCS path prefix 集約と private/ prefix 規約 |
| `specification.md` | `docs/specifications/**` | Specification document (仕様書) writing guidelines |

Rules are path-scoped: they load only when a matching file is Read/Edited. When creating a new file, Read an existing file of the same category first so the rule loads (see Implementation Preflight).

## Workflows

**Implementation Workflow**: `add-database-table` → `add-domain-entity` → `add-api-endpoint`

**Review Workflow**: Use `review-diff` to auto-fix issues (includes `adversarial-review` via the `adversarial-reviewer` agent), then `create-pull-request` to create the PR. Every Diffo review opened in this repo (`/diffo`, branch or PR, any diff size) gets layers: right after the open and the poll, run `review-layers` and post the 7 layers with `diffo layers --stdin` without waiting for the reviewer to ask. The generic diffo skill's "suggest layers only when the change reads better in order / post only when asked" gate does not apply here — this repo's layer order is the reading order. Any other reading-order proposal (review steps, `review-diff` classification) also follows `review-layers`

**Post-Review Workflow**: Use `fix-review-comments` to address reviewer feedback, then `sync-rules-from-pr` if the feedback reveals a convention worth codifying

**Investigation Workflow**: Use `code-investigation` before changing code in an area not yet read in the session, or when tracing a flow across layers

**Documentation**: Follow the `documentation-guidelines` skill when writing specifications, READMEs, rule and skill files, PR descriptions, commit messages, review replies, and code comments

## Common Errors & Solutions

| Error | Cause | Solution |
|-------|-------|----------|
| `undefined: dbmodel.ExampleWhere` | SQLBoiler not regenerated | Run `make migrate.up` |
| `cannot find package "github.com/.../mock_repository"` | Mocks not generated | Run `make generate.mock` |
| `undefined: pb.Example` | Proto not generated | Run `make generate.buf` |
| `foreign key constraint violation` | Missing constant table entry | Add record to `db/mysql/constants/*.yaml` then `make migrate.up` |
| `transaction has already been committed` | Transaction misuse | Ensure single `RWTx`/`ROTx` per operation flow |
| `make` command not found or not working | Shell function override in Claude Code | Use full path `/usr/bin/make` instead of `make` |

## Claude Code Settings (`.claude/settings.json`)

- `.claude/settings.json` はリポジトリ全体で共有する Claude Code の設定。全員に同じ挙動を強制したいものだけをここに置き、個人の設定は `.claude/settings.local.json`(gitignore 済み)に置く。
- `CLAUDE_CODE_THRIFTY_SONIC` を `"false"` に固定している。この feature flag が有効だと、auto mode のシステムプロンプトが「Read / Edit / Write ツールではなく Bash(cat / sed / grep)を使え」と指示する。Rules(`.claude/rules/` の `paths:` 付きルール)、Read ツールで発火する Hooks、サブディレクトリの CLAUDE.md はいずれも Read ツールの実行をトリガーに読み込まれるため、Bash で読まれると全てバイパスされてしまう。このリポジトリの Rules はほぼ全て `paths:` 付きなので、これを防ぐために無効化している。詳細: https://kawasin73.hatenablog.com/entry/2026/09/05/092056
- この flag を削除・変更する前に、`.claude/rules/` のルールがファイル編集時に適用されることを確認すること。

## Implementation Preflight

新規ファイル作成・大きな変更の前に実施する。Rules は該当ファイルを Read したときにだけ読み込まれるので、Read を省くとそのレイヤーの規約を知らないまま書くことになる:

1. **同カテゴリの既存ファイルを Read する** — 記憶ではなく実物を見てパターンを確認
2. **該当する `.claude/rules/*.md` を参照する** — 対象レイヤーのルールを確認してから実装
3. **`internal/pkg/` を検索する** — 新しいユーティリティ定義前に既存実装を確認
4. **新規パッケージを置く位置に迷ったら `package-placement.md` を確認** — `internal/pkg/` はドメイン非依存のみ、ドメイン依存は `internal/domain/` 配下
5. **テスト作成時は `testing.md` と `.claude/skills/review-diff/references/ai-antipatterns.md` を参照する**

## Validation

作業中は変更したパッケージのテストだけを実行し、`make lint.go` と全体の `make test` は最後に 1 回実行する。全体テストは時間がかかり、手順ごとに繰り返しても得られる情報が増えないため。再現しにくいバグやマイグレーションのようにリスクの高い変更では、必要なだけ追加で確認する。

## E2E Policy

A PR that adds or changes observable behavior of the service (an API endpoint, a CLI task command, a job, a webhook or other external integration) includes the matching e2e addition or update in the same PR. When the behavior of an existing endpoint changes, update the existing e2e for it. The CI job `e2e-coverage` only checks that every swagger endpoint has a `# @e2e` annotation, so it catches a new endpoint without e2e but cannot see a behavior change to an endpoint that is already annotated. When a PR needs no e2e change (internal refactor, test-only, docs), say so in one line in the PR description. See `docs/e2e/README.md` for how to write the tests.

## PR Checklist

Before creating a PR, verify:

- [ ] `make lint.go` passes
- [ ] `make test` passes
- [ ] Migrations are idempotent (can run up/down)
- [ ] Proto changes are backward compatible
- [ ] New interactors registered in `dependency.go`
- [ ] New handlers added to gRPC server registration
- [ ] E2E added or updated for added or changed service behavior, or the PR description says why it is not needed (see E2E Policy)
- [ ] Mocks regenerated if repository interfaces changed
