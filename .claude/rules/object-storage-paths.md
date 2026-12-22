---
description: S3/GCS object path prefix の AssetType 集約と private/ prefix 規約
paths:
  - "internal/domain/model/asset.go"
  - "internal/domain/model/job_*.go"
  - "internal/infrastructure/s3/**/*.go"
  - "internal/infrastructure/gcs/**/*.go"
---

# Object Storage Path Guidelines

## Core Rule: AssetType as Single Source of Truth

Object storage (S3/GCS) の path prefix は `internal/domain/model/asset.go` の `AssetType` 文字列定数で定義する。prefix は格納先 bucket の振り分け (`public/` か否か、下記) を決め、read 側と write 側は同じ prefix を参照しなければオブジェクトを見つけられない (下記「整合性制約」) ため、定義を `AssetType` の一か所に集める。path family を新設するときは `AssetType` 定数を追加してから、その `.String()` を参照するかたちで builder を書く。

```go
// asset.go — パス prefix はすべてここに集約
const (
    AssetTypeUnknown                          AssetType = "unknown"
    AssetTypeFirmware                         AssetType = "firmware"
    AssetTypeInitializeBotJob                 AssetType = "initialize-bot-jobs"
    AssetTypeDownloadBotCertificationJob      AssetType = "download-bot-certification-jobs"
    AssetTypeRegisterManufactureDataJob       AssetType = "register-manufacture-data-jobs"
    AssetTypeUserImage                        AssetType = "private/user_images"
    // ...
)
```

path family を `AssetType` 定数以外の場所 (infra 側のリポジトリ実装、usecase 内定数、CLI コマンド内ハードコード等) には定義しない。定義が散ると、bucket の振り分けと read/write の prefix 一致を `asset.go` だけで確認できなくなる。

## private/ prefix は必須

**Bucket routing**: `public/` prefix を持つオブジェクト → public bucket、それ以外 → private bucket。

秘匿性を要する path (device private key, 個人情報 CSV, 証明書など) は `private/` prefix を持つ `AssetType` 定数として定義しなければならない。`private/` prefix なしで private bucket に格納される path は規約違反。

`AssetType.IsPrivate()` / `AssetType.IsPublic()` ヘルパーで bucket 分類を確認できる:

```go
func (m AssetType) IsPrivate() bool {
    return strings.HasPrefix(m.String(), "private")
}

func (m AssetType) IsPublic() bool {
    return strings.HasPrefix(m.String(), "public")
}
```

## Path Builder は AssetType.String() を参照する

Path builder 関数 (S3/GCS のオブジェクトキーを生成する関数) は prefix を文字列リテラルでハードコードせず、`AssetType` 定数の `.String()` を使用する。

```go
// GOOD — AssetType.String() を参照
func (r *firmware) GetFile(ctx context.Context, version string, modelNumber uint32) ([]byte, error) {
    key := fmt.Sprintf("%s/FW%dth_V%s.bin", model.AssetTypeFirmware.String(), modelNumber, version)
    // ...
}

func RegisterManufactureDataCSVPath(t time.Time) string {
    return fmt.Sprintf("%s/inputs/%d.csv", AssetTypeRegisterManufactureDataJob.String(), t.UnixNano())
}

func DownloadBotCertificationsOutputPath(jobID string) string {
    return fmt.Sprintf("%s/%s/output.zip", AssetTypeDownloadBotCertificationJob.String(), jobID)
}
```

```go
// BAD — prefix をハードコード
key := fmt.Sprintf("firmware/FW%dth_V%s.bin", modelNumber, version)
csvPath := fmt.Sprintf("register-manufacture-data-jobs/inputs/%d.csv", t.UnixNano())
```

## Read Path と Writer の AssetType を共有する(整合性制約)

ある write 操作が `AssetTypeA` の prefix で書いたオブジェクトを read する path builder は、同じ `AssetTypeA` を参照する。別の prefix を使うとオブジェクトが見つからなくなる。

```go
// GOOD — initialize-bots が書いた証明書を読むために AssetTypeInitializeBotJob を共有する
// (コメントで cross-job 依存を明示すること)
//
// initialize-bots が書いた証明書を読むため、AssetTypeInitializeBotJob prefix を共有する。
func DownloadBotCertificationsDIDPrefix(sourceJobID string) string {
    return fmt.Sprintf("%s/%s/dids/", AssetTypeInitializeBotJob.String(), sourceJobID)
}
```

```go
// BAD — write 側と異なる AssetType を使用すると read 不能になる
func DownloadBotCertificationsDIDPrefix(sourceJobID string) string {
    // AssetTypeDownloadBotCertificationJob を使うと initialize-bots が書いたパスと一致しない
    return fmt.Sprintf("%s/%s/dids/", AssetTypeDownloadBotCertificationJob.String(), sourceJobID)
}
```

cross-job でオブジェクトを共有する場合はコメントでその意図を明示する。

## Reviewer Checkpoints

変更されたファイルが以下のいずれかに該当するとき、上記ルールを確認する:

- `internal/domain/model/asset.go` — 新規 `AssetType` 定数が追加されているか、既存定数が変更・削除されていないか
- `internal/domain/model/job_*.go` — path builder が `AssetType.String()` を参照しているか、prefix ハードコードがないか
- `internal/infrastructure/s3/**/*.go` — S3 key 生成が `AssetType.String()` を参照しているか、raw 文字列を使っていないか
- `internal/infrastructure/gcs/**/*.go` — GCS オブジェクト名生成が `AssetType.String()` を参照しているか

新規 path family を追加するときのチェックリスト:

1. `asset.go` に `AssetType` 定数を追加したか
2. path が private データを扱う場合、定数値が `private/` で始まるか
3. path builder は `AssetType.String()` を参照しているか(prefix ハードコードなし)
4. read path が writer と同じ `AssetType` を共有しているか(cross-job 依存がある場合はコメントあり)

## Server-generated files

サーバがコードで生成して保存するファイル (CSV エクスポートなど) には、`private/` prefix を持つ専用の `AssetType` を定義し、`Uploadable()` が false を返すようにする。こうするとクライアントがその種別の presigned upload URL を発行できない。

保存は `assetService.Store` で行い、内容はストリーム (`io.Reader`) として渡す。`Store` はダウンロード URL を返す。

`encoding/csv.Writer` のように書き込む側の producer は `pipe.NewReader` で `Body` につなぐ。

```go
body := pipe.NewReader(func(w io.Writer) error {
    cw := csv.NewWriter(w)
    for _, row := range rows {
        if err := cw.Write(row); err != nil {
            return err
        }
    }
    cw.Flush()
    return cw.Error()
})
defer body.Close()

result, err := i.assetService.Store(ctx, &service.AssetStoreParam{
    AssetType:   model.AssetTypeCSVExport,
    ContentType: model.ContentTypeTextCSV,
    AuthContext: authContext,
    Body:        body,
    RequestTime: param.RequestTime,
})
```

ファイル全体をメモリに載せないため、メモリ使用量はファイルサイズによらずアップローダのバッファ分に収まる。

`Store` が返すダウンロード URL はアップロード開始前に署名され、`RequestTime` から 15 分後に期限が切れる。ジョブが大きなファイルを生成する場合のようにアップロードが長くかかりうるときは、結果の `Path` をエンティティに保存し、ファイルが要求された時点で `BatchSet…URLs` を通して URL を発行する。

アップロードが失敗しても、途中までの内容がオブジェクトとして確定されることはない。S3 では失敗時に multipart upload を中断するが、その中断自体が失敗するまれなケースの備えとして、バケットに未完了の multipart upload を中断するライフサイクルルールを設定しておく。
