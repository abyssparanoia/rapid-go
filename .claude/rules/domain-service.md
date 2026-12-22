---
description: Domain service patterns for complex business logic
paths:
  - "internal/domain/service/**/*.go"
---

# Domain Service Guidelines

## When to Use Domain Services

Use domain services when:

- Business logic spans multiple entities
- Logic doesn't naturally belong to a single entity
- Complex calculations or validations are needed
- External service coordination is required (via interfaces)

## No Private Functions / Helpers

Service implementations must not define package-level private (lowercase) functions or helper types. Only methods on the service struct itself are allowed.

Reason: package-level helpers in service files scatter business logic, reduce testability, and bypass the `domain/model` layer. The whole point of having a service is to dispatch to domain models.

| Situation | Solution |
|-----------|----------|
| Logic operates on a single entity slice (grouping, filtering, etc.) | Add a method to the slice type (e.g. `(s TripSegments) GroupByVehicleID()`) |
| Logic produces a domain model from inputs | Add an exported constructor/builder function in `domain/model/` (e.g. `model.BuildDailyOperatingStatuses(...)`) |
| Internal calculation type (bucket, accumulator) needed | Define it inside `domain/model/` as a lowercase type with methods. Expose only the exported builder. |
| Short logic (a few lines) | Inline in the public service method |

```go
// BAD - package-level helpers in service file
func groupSegmentsByVehicleID(segs model.TripSegments) map[string]model.TripSegments { ... }
func fillBucket(b *bucket, segs []*model.TripSegment) { ... }

func (s *xxxService) PopulateDailyMetrics(p Param) {
    grouped := groupSegmentsByVehicleID(p.Segments)
    // ...
}

// GOOD - logic moved to domain/model methods + exported builder
// In domain/model:
func (s TripSegments) GroupByVehicleID() map[string]TripSegments { ... }
func BuildDailyOperatingStatuses(segs TripSegments, ...) []*DailyOperatingStatus { ... }

// Service is a thin dispatch:
func (s *xxxService) PopulateDailyMetrics(p Param) {
    grouped := p.Segments.GroupByVehicleID()
    for _, status := range p.Statuses {
        status.DailyOperatingStatuses = model.BuildDailyOperatingStatuses(grouped[id], ...)
    }
}
```

Same principle applies to **gRPC handler** package-level helpers: auth-related logic (e.g. intersecting accessible device groups with a request filter) belongs in `internal/infrastructure/grpc/internal/interceptor/session_interceptor/` as exported functions, not in handler-level lowercase helpers.

## Service Structure

Domain services consist of:
- Interface definition (`{service}.go`) - defines the contract
- Implementation (`{service}_impl.go`) - implements the interface
- Tests (`{service}_impl_test.go`) - unit tests

### Interface Definition (staff.go)

```go
package service

import (
    "context"
    "time"

    "github.com/abyssparanoia/rapid-go/internal/domain/model"
)

//go:generate go tool go.uber.org/mock/mockgen -source=$GOFILE -destination=mock/$GOFILE -package=mock_service
type Staff interface {
    Create(
        ctx context.Context,
        param StaffCreateParam,
    ) (*model.Staff, error)
}

type StaffCreateParam struct {
    TenantID    string
    Email       string
    Password    string
    StaffRole   model.StaffRole
    DisplayName string
    ImagePath   string
    RequestTime time.Time
}
```

### Implementation (staff_impl.go)

```go
package service

import (
    "context"

    "github.com/abyssparanoia/rapid-go/internal/domain/model"
    "github.com/abyssparanoia/rapid-go/internal/domain/repository"
)

type staffService struct {
    staffRepository               repository.Staff
    staffAuthenticationRepository repository.StaffAuthentication
}

func NewStaff(
    staffRepository repository.Staff,
    staffAuthenticationRepository repository.StaffAuthentication,
) Staff {
    return &staffService{
        staffRepository,
        staffAuthenticationRepository,
    }
}
```

## Param/Result Pattern

### Input Parameters

```go
// Use Param suffix for input structs
type DoSomethingParam struct {
    ExampleID string
    Value     string
    Options   DoSomethingOptions
}

type DoSomethingOptions struct {
    SkipValidation bool
    NotifyUsers    bool
}
```

### Output Results

```go
// Use Result suffix for output structs
type DoSomethingResult struct {
    Example *model.Example
    Count   int
    Summary string
}
```

## Method Signatures

```go
func (s *ExampleService) DoSomething(
    ctx context.Context,
    param *DoSomethingParam,
) (*DoSomethingResult, error) {
    // 1. Validate input
    if param.ExampleID == "" {
        return nil, errors.RequestInvalidArgumentErr.Errorf("example_id is required")
    }

    // 2. Fetch required data
    example, err := s.exampleRepo.Get(ctx, repository.GetExampleQuery{
        ID:     null.StringFrom(param.ExampleID),
        OrFail: true,
    })
    if err != nil {
        return nil, err
    }

    // 3. Execute business logic
    result := s.processExample(example, param)

    // 4. Return result
    return &DoSomethingResult{
        Example: example,
        Count:   result.count,
    }, nil
}
```

## Domain Service vs Interactor

| Aspect | Domain Service | Interactor |
|--------|---------------|------------|
| Location | `domain/service/` | `usecase/` |
| Transaction | Assumes context has TX | Manages TX boundaries |
| Focus | Pure business logic | Application workflow |
| Dependencies | Only domain layer | Domain + infrastructure interfaces |

## Best Practices

1. **Keep services focused** - Each service handles one domain concept
2. **No transaction management** - Services assume transaction context exists
3. **Use Param/Result** - Clear input/output contracts
4. **Return domain errors** - Use errors from `domain/errors`
5. **No infrastructure dependencies** - Only repository interfaces

## Asset Service Pattern

The Asset service is responsible for generating presigned URLs for assets (images, files, etc.) stored in external storage (GCS, S3).

### Interface Method Naming Convention

AssetService methods follow strict naming and signature conventions:

```go
type Asset interface {
    CreatePresignedURL(
        ctx context.Context,
        assetType model.AssetType,
        contentType model.ContentType,
        requestTime time.Time,
    ) (*AssetCreatePresignedURLResult, error)

    GetWithValidate(
        ctx context.Context,
        assetType model.AssetType,
        assetID string,
    ) (string, error)

    // BatchSet methods - Always use plural slice type and include requestTime
    BatchSetTenantURLs(ctx context.Context, tenants model.Tenants, requestTime time.Time) error
    BatchSetStaffURLs(ctx context.Context, staffs model.Staffs, requestTime time.Time) error
    BatchSet{Entity}URLs(ctx context.Context, {entities} model.{Entity}s, requestTime time.Time) error
}
```

### Method Signature Rules

Every new resource type follows these signature rules:

1. **Method name**: `BatchSet{Entity}URLs` where `{Entity}` is singular form. With one naming form, a missing call can be found with grep and in review.
   - ✅ `BatchSetStaffURLs` (Staff → Staffs)
   - ✅ `BatchSetTenantURLs` (Tenant → Tenants)
   - ❌ NOT `BatchSetStaffURL` (missing 's' at end)

2. **Parameter type**: plural slice type `model.{Entity}s` + `requestTime time.Time`. One method then serves both Get (a slice of one) and List without the caller signing URLs one entity at a time, and passing `requestTime` makes every URL in one response expire at the same moment and lets tests use a fixed time.
   - ✅ `tenants model.Tenants, requestTime time.Time` (type alias + time)
   - ✅ `staffs model.Staffs, requestTime time.Time` (type alias + time)
   - ❌ NOT `tenants []*model.Tenant` (use type alias)
   - ❌ NOT missing `requestTime` parameter

3. **Return type**: `error` only (modifies entities in-place)

### URL Generation Logic

The Asset service generates different URL types based on asset path prefix:

- **Private paths** (prefix `private/`): Returns presigned URL with time-based rounding
  - Uses 5-minute rounding (constant) for cache optimization
  - Expiration: rounded time + 10 minutes (2 × 5-minute intervals)
  - Same URL generated within 5-minute window for caching

- **Public paths** (prefix `public/`): Returns environment-configured base URL + path
  - No signing required
  - Direct HTTP access to public bucket
  - Base URL configured via environment variable

### Implementation Pattern

```go
func (s *assetService) BatchSetStaffURLs(
    ctx context.Context,
    staffs model.Staffs,
    requestTime time.Time,
) error {
    // Generate URLs for each staff's ImagePath
    for _, staff := range staffs {
        if staff.ImagePath != "" {
            url, err := s.assetRepository.GenerateReadURL(ctx, staff.ImagePath, requestTime)
            if err != nil {
                return err
            }
            staff.ImageURL = null.StringFrom(url)
        }

        // Recursively set URLs for ReadonlyReference relations
        if staff.ReadonlyReference != nil && staff.ReadonlyReference.Tenant != nil {
            if err := s.BatchSetTenantURLs(ctx, model.Tenants{staff.ReadonlyReference.Tenant}, requestTime); err != nil {
                return err
            }
        }
    }
    return nil
}
```

### Usage in Usecase Layer

Call BatchSet methods when returning entities, even if no asset fields currently exist. When an asset field is added to the entity later, its URL is then populated at every existing call site without editing them; a call site that skipped the call would silently return the entity without the URL.

```go
// Single entity - wrap in slice
staff, err := i.staffRepository.Get(ctx, query)
if err != nil {
    return nil, err
}
// Call even if Staff has no image field yet, so a field added later gets its URL here too
if err := i.assetService.BatchSetStaffURLs(ctx, model.Staffs{staff}, param.RequestTime); err != nil {
    return nil, err
}
return staff, nil

// Multiple entities - pass slice directly
staffs, err := i.staffRepository.List(ctx, query)
if err != nil {
    return nil, err
}
// Call even if Staff has no image field yet, so a field added later gets its URL here too
if err := i.assetService.BatchSetStaffURLs(ctx, staffs, param.RequestTime); err != nil {
    return nil, err
}
return output.NewAdminListStaffs(staffs, pagination), nil
```

### Storing Server-Generated Files

A file the server generates itself, such as an export or a report, is saved with `Asset.Store`. `Store` takes the body as an `io.Reader` in `AssetStoreParam.Body`, signs the download URL, writes the object, and records the asset path in the asset path cache, in that order. It does not close `Body`.

When the producer writes to an `io.Writer` (for example `encoding/csv.Writer`), adapt it with `internal/pkg/pipe.NewReader` and close the returned reader in the caller.

The asset type to define, the expiry of the returned URL, and when to persist `Path` instead of handing out `DownloadURL` are described in the "Server-generated files" section of `object-storage-paths.md`.

### When to Add New BatchSet Methods

Add a new `BatchSet{Entity}URLs` method when:
1. **New resource with asset field** - Entity has `ImagePath`, `FilePath`, etc.
2. **Future-proofing** - Even if no asset field exists yet, add the method for defensive programming
3. **ReadonlyReference contains assets** - Entity has relations that may contain assets

### Adding New Resource Support

When adding support for a new resource type (e.g., `Product`):

**Step 1: Add interface method**
```go
type Asset interface {
    // ... existing methods
    BatchSetProductURLs(ctx context.Context, products model.Products, requestTime time.Time) error
}
```

**Step 2: Implement method**
```go
func (s *assetService) BatchSetProductURLs(
    ctx context.Context,
    products model.Products,
    requestTime time.Time,
) error {
    for _, product := range products {
        // Set URLs for product's asset fields
        if product.ImagePath != "" {
            url, err := s.assetRepository.GenerateReadURL(ctx, product.ImagePath, requestTime)
            if err != nil {
                return err
            }
            product.ImageURL = null.StringFrom(url)
        }

        // Set URLs for ReadonlyReference relations
        if product.ReadonlyReference != nil {
            if product.ReadonlyReference.Category != nil {
                if err := s.BatchSetCategoryURLs(ctx, model.Categories{product.ReadonlyReference.Category}, requestTime); err != nil {
                    return err
                }
            }
        }
    }
    return nil
}
```

**Step 3: Call in usecase**
```go
// Always call when returning Product entities
if err := i.assetService.BatchSetProductURLs(ctx, model.Products{product}, param.RequestTime); err != nil {
    return nil, err
}
```

### Why This Pattern

1. **Defensive Programming**: Adding BatchSet methods even when no assets exist prevents missed updates when asset fields are added later
2. **Recursive URL Setting**: BatchSet methods automatically handle ReadonlyReference relations
3. **Consistent Interface**: Uniform method signatures make the codebase predictable
4. **Type Safety**: Using type aliases (`model.Staffs`) instead of raw slices provides better type checking

## Example: Publishing Workflow

```go
type PublishExampleParam struct {
    ExampleID string
    PublisherID string
}

type PublishExampleResult struct {
    Example       *model.Example
    Notifications []model.Notification
}

func (s *ExampleService) Publish(
    ctx context.Context,
    param *PublishExampleParam,
) (*PublishExampleResult, error) {
    // Get example with lock
    example, err := s.exampleRepo.Get(ctx, repository.GetExampleQuery{
        ID:        null.StringFrom(param.ExampleID),
        OrFail:    true,
        ForUpdate: true,
    })
    if err != nil {
        return nil, err
    }

    // Validate status transition
    if example.Status != model.ExampleStatusDraft {
        return nil, errors.ExampleStatusInvalidErr.Errorf(
            "cannot publish: current status=%s", example.Status,
        )
    }

    // Update status
    example.Status = model.ExampleStatusPublished
    example.UpdatedAt = time.Now()

    if err := s.exampleRepo.Update(ctx, example); err != nil {
        return nil, err
    }

    return &PublishExampleResult{
        Example: example,
    }, nil
}
```
