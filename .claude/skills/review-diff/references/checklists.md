# Review Checklists by Category

Detailed checklists for each file category. Apply the relevant sections based on changed files.

## Domain Errors (`internal/domain/errors/**`)

- [ ] Error codes are in ascending numerical order within `errors.go`
- [ ] No duplicate error codes exist
- [ ] New error codes use the next available sequence number in a new group (not reusing existing groups)
- [ ] Error code groups are sorted by group number (E2001xx before E2002xx)

## Domain Model (`internal/domain/model/**`)

- [ ] Entity has `ReadonlyReference` struct pointer for relations
- [ ] Constructor uses `id.New()` for ID generation
- [ ] Constructor sets both `CreatedAt` and `UpdatedAt` to same time
- [ ] Optional primitive/time fields & Update params use `null/v8` (`null.Int64`/`null.Bool`/`null.Float64`/`null.Time`/`null.String`), NOT `nullable.Type[primitive]` (#49); `nullable.Type[T]` only for custom types (enums, `civil.Date`)
- [ ] Update methods always update `UpdatedAt`
- [ ] Status/Enum types have `Unknown` as first constant
- [ ] Status types have `String()` and `Valid()` methods
- [ ] State changes done via domain methods (not direct field assignment)
- [ ] Role types have helper methods like `IsRoot()`, `IsNormal()`
- [ ] Slice types have `IDs()` and `MapByID()` helpers
- [ ] Type aliases defined: `{Entity}MapByID`, `{Entity}s`
- [ ] No package-level private functions (inline or move to model method)

## Domain Service (`internal/domain/service/**`)

- [ ] Does NOT inject `transactable` — transaction boundaries belong to the usecase layer
- [ ] Does NOT call `RWTx` / `ROTx` directly — assumes transaction is already active in context
- [ ] Asset service has a `BatchSet{Entity}URLs` for every entity a usecase returns — empty-but-recursing if the entity has no asset field, including master/lookup entities and singletons; a singleton uses a plural slice type (e.g. `LeasePricingSettingsList`) so the method keeps the slice signature (#50)
- [ ] No package-level private functions (use receiver methods on service struct)

## Repository Interface (`internal/domain/repository/**`)

- [ ] Has `//go:generate` directive for mockgen
- [ ] Query structs use `null/v8` for optional primitives (`null.String`/`null.Int64`/`null.Bool`/`null.Float64`/`null.Uint64`/`null.Time`) — never `nullable.Type[primitive]` (#49)
- [ ] Query structs use `nullable.Type[T]` ONLY for optional custom types (enums, sort keys, `civil.Date`)
- [ ] `BaseGetOptions`, `BaseBatchGetOptions`, `BaseListOptions` properly embedded

## Repository Implementation (`internal/infrastructure/**/repository/**`)

- [ ] Uses `transactable.GetContextExecutor(ctx)` for all queries
- [ ] `Get` method handles `OrFail` correctly (nil vs error on not found)
- [ ] `Get` method handles `ForUpdate` option
- [ ] `List` method applies pagination with `Page` and `Limit`
- [ ] `List` method validates sort key with `query.SortKey.Valid && query.SortKey.Ptr().Valid()`
- [ ] Preload helper defined if relations exist
- [ ] No package-level private functions (inline or move to struct method)

## Marshaller (`internal/infrastructure/**/internal/marshaller/**`)

- [ ] `ToModel` handles relations via `R != nil` check
- [ ] `ToDBModel` sets `R: nil, L: struct{}{}`
- [ ] Enum conversions handle all cases including Unknown/default
- [ ] Slice conversion function defined (`{Entity}sToModel`)
- [ ] Related entity's `ReadonlyReference` always nil (no recursive loading)
- [ ] Uses struct literal return (not field-by-field assignment on empty struct)

## Usecase Interactor (`internal/usecase/**`)

- [ ] Interface has `//go:generate` directive
- [ ] Implementation uses dependency injection via constructor
- [ ] All methods start with `param.Validate()` check
- [ ] Write operations wrapped in `transactable.RWTx`
- [ ] Get before update uses `ForUpdate: true` for locking
- [ ] Entity creation uses domain constructors (`model.NewXxx()`), not direct struct init
- [ ] State changes use domain methods (not direct field assignment)
- [ ] No unnecessary nil/valid checks on values guaranteed by preceding code
- [ ] No unnecessary intermediate variable declarations (return directly when possible)
- [ ] IdP sync (StoreClaims/DeleteUser) happens within transaction
- [ ] On delete: IdP deletion before database deletion
- [ ] Final return fetches entity with `Preload: true` for fresh data (#50)
- [ ] `BatchSet{Entity}URLs` called for the RETURNED entity type, even if no assets currently exist — not the parent's setter (#50)
- [ ] No package-level private functions (inline or move to struct method)

## Input Struct (`internal/usecase/input/**`)

- [ ] Named as `{Actor}{Action}{Resource}`
- [ ] Has `RequestTime` field with `validate:"required"`
- [ ] Has `Validate()` method that uses `validation.Validate()`
- [ ] Optional update fields: `null/v8` for primitives/time (not pointers, not `nullable.Type[primitive]` #49); `nullable.Type[T]` only for custom types
- [ ] Validation includes business rule checks for optional fields

## gRPC Handler (`internal/infrastructure/grpc/internal/handler/**`)

- [ ] Gets claims via `session_interceptor.Require{Actor}SessionContext(ctx)`
- [ ] Gets request time via `request_interceptor.GetRequestTime(ctx)`
- [ ] Converts proto to input struct correctly
- [ ] Handles optional proto fields with `if req.Field != nil` pattern
- [ ] Optional proto primitives → input via `null/v8` FromPtr (`null.StringFromPtr`/`null.Int64FromPtr`/`null.BoolFromPtr`/`null.Float64FromPtr`), not custom `nullable` wrapper helpers (#40, #49)
- [ ] Returns error directly (interceptor handles conversion)
- [ ] Uses marshaller for domain-to-proto conversion

## Handler Marshaller (`internal/infrastructure/grpc/internal/handler/**/marshaller/**`)

- [ ] Each resource has its own file (not combined)
- [ ] `ToPb` handles nil input
- [ ] `ToPb` uses variable declaration pattern for optional/nullable fields
- [ ] Enum conversions have both `ToPb` and `ToModel` directions
- [ ] Slice conversion function defined (`{Entity}sToPb`)
- [ ] All proto fields are explicitly mapped (check for omissions)
- [ ] Uses struct literal return (not field-by-field assignment on empty struct)

## Proto Definition (`schema/proto/**`)

- [ ] Enum values start with `{ENUM_NAME}_UNSPECIFIED = 0`
- [ ] Field names use snake_case
- [ ] Request/Response named as `{Action}{Resource}Request/Response`
- [ ] HTTP annotations follow REST patterns
- [ ] Optional fields marked with `optional` keyword
- [ ] List requests have `page` and `limit` fields
- [ ] Required fields annotated with `openapiv2_schema`

## Migration (`db/**/migrations/**`)

- [ ] Has both `+goose Up` and `+goose Down` sections
- [ ] Column types match Go types (see migration.md for mapping)
- [ ] Foreign keys named as `{table}_fkey_{column}`
- [ ] Indexes named as `{table}_idx_{column}`
- [ ] Unique constraints named as `{table}_uq_{columns}`
- [ ] `TIMESTAMPTZ` used for all timestamps (not TIMESTAMP)
- [ ] Constant tables have corresponding YAML in `db/**/constants/`

## Tests (`**/*_test.go`)

- [ ] Uses table-driven tests with `map[string]testcaseFunc` — usecase interactor tests are table-driven ONLY (no flat sequential `Test*`); every case incl. errors lives in the one `Test{Receiver}_{Method}` (#3)
- [ ] Each interactor method covers `invalid argument` / `not found` (where applicable) / `success`
- [ ] Computed/derived fixtures (`*Calculation`, box-faces, …) come from the factory, not inline literals or package-level helpers (#6, #42)
- [ ] Test function returns `(args, usecase/service, want)` tuple
- [ ] Mock setup uses closure pattern with `func(ctrl *gomock.Controller)`
- [ ] Transactable mock uses `DoAndReturn` to execute function
- [ ] Error assertions use `assert.ErrorIs(t, err, want.err)`
- [ ] Test data created via `factory.NewFactory()` + `testdata.X` (and `factory.CloneValue` for copies), NOT `&model.X{...}` literals or ad-hoc `newTestX()` helpers (#6, #42) — if the entity isn't in the factory yet, add it to `factory.go`

## Cross-cutting (whole diff)

- [ ] E2E: flag the diff unless the change is a pure refactor, when it either changes the behavior of an existing endpoint, command, or job in non-test files under `internal/` or `cmd/` with nothing under `docs/e2e/` changed, or adds a new CLI task command, job, or webhook with no e2e (CI's coverage check only sees swagger endpoints). Manual action only, not auto-fixable; the e2e policy is in `docs/e2e/README.md`. This item applies to diff reviews only, since a whole-codebase audit has no diff

## Dependency Injection (`internal/infrastructure/dependency/**`)

- [ ] New repository registered in Dependency struct
- [ ] New interactor registered in Dependency struct
- [ ] Constructor call added in `Inject()` method
- [ ] Handler updated to include new interactor
- [ ] Injection order: clients -> transactable -> repos -> services -> interactors -> handlers

## External Service Integration

- [ ] Claims model uses `null.String` and `nullable.Type[T]` for optional fields
- [ ] `StoreClaims` called after entity creation/update
- [ ] `DeleteUser` called before database deletion
- [ ] All IdP operations within transaction boundary

## Implementation Structure (`internal/usecase/**`, `internal/domain/service/**`, `internal/infrastructure/**`, see `implementation-structure.md`)

- [ ] No package-level private (receiver-less) functions in implementation packages — especially none that take the struct's dependency (`cli` / `repo` / `tx`) as a parameter or perform I/O; such logic is a method on the struct (private receiver methods are allowed; duplicate across structs rather than share via a package-level function). Allowed pure exceptions only: shared error mapping (e.g. repository `handleError`), query-option builders (e.g. `addForUpdateFromBase*Options`), ctx/auth injection (e.g. `with<Actor>Context`)
- [ ] Complexity lint (gocognit/funlen) satisfied by inlining/flattening or by extracting a private **method on the receiver**, never a package-level function
- [ ] Implementation structs (incl. `*Debug` stand-ins) use pointer receivers and constructors return `&struct{}`
- [ ] Every input (incl. values from a second query / fallback API call) is resolved BEFORE the model is built; the model is built once via constructor / marshaller, never built-then-patched (`m.Field = …`) and never patched through ad-hoc `Set{X}` on an external read model
- [ ] Marshaller functions take every input they need as parameters and never call the client

## Architecture & File Placement (All new files)

- [ ] Domain layer (`internal/domain/`) has NO infrastructure dependencies (no HTTP clients, no SDK imports, no DB packages)
- [ ] Repository interfaces are in `internal/domain/repository/` — interfaces for external data access only (DB, external API)
- [ ] Non-data-access interfaces (e.g., geocoding, IoT, publisher) belong in their own domain package (`internal/domain/{concept}/`) or in `internal/domain/service/`, NOT in `internal/domain/repository/`. Existing examples: `domain/iot/`, `domain/publisher/`, `domain/cache/`, `domain/geocode/`
- [ ] Infrastructure implementations are in the correct subdirectory under `internal/infrastructure/` (e.g., `googlemaps/`, `cognito/`, `firebase/`)
- [ ] DTO types for external API responses are in `internal/infrastructure/{provider}/internal/dto/`, NOT in the repository package itself
- [ ] Marshaller files are under `internal/infrastructure/{db}/internal/marshaller/` — check that new marshallers don't introduce unnecessary type conversions when direct field mapping suffices
- [ ] No new packages created under `internal/domain/` unless they represent a genuine domain concept — utility-style packages belong in `internal/pkg/`

## Object Storage Paths (`asset.go`, `job_*`, `s3/**`, `gcs/**`)

- [ ] object path prefix は `asset.go` の `AssetType` 定数で定義されている(新規 path family が infra 側や usecase 側に散在ハードコードされていない)
- [ ] private な path(秘匿データ)に `private/` prefix が付いている
- [ ] path builder が prefix をハードコードせず `AssetType.String()` を参照している
- [ ] read path が writer と同じ `AssetType` を共有している(別 prefix にして read 不能になっていない)

## Invitation Workflow (`*invitation*`)

- [ ] Status enum includes: Pending, Accepted, Rejected, Invalidated
- [ ] `ExpiresAt` field set in constructor
- [ ] State transition methods validate current state
- [ ] `IsExpired()` helper method exists
- [ ] Email sent within transaction
