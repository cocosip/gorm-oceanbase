# Changelog

Notable changes to `gorm-oceanbase`. Releases are git tags on the module root, so a consumer pin
uses `go get github.com/cocosip/gorm-oceanbase@<version>`. Notes for older tags are available in
[GitHub Releases](https://github.com/cocosip/gorm-oceanbase/releases).

## v0.5.1 — 2026-12-31

### Changed

- Updated `github.com/cocosip/go-oceanbase` from v0.5.0 to v0.5.1. The driver release has no
  public API changes relevant to this dialect; Go 1.27.0 remains the minimum.
- Re-ran `go get -t -u go@1.27.0`, `go get -t -u ./...`, and `go mod tidy`; all other module
  versions were already current, and `go.sum` now carries only the v0.5.1 driver checksums.

### Documentation

- Moved the changelog from `CHANGELOG.md` to `docs/changelog.md`.
- Removed the development plan and progress document.
- Updated README and design references to the current driver baseline, acceptance records, and
  implemented behavior, including `time.Time` support for Oracle zoned timestamp results.

### Verification

- On Go 1.27.5 (Windows amd64): `go build ./...`, `go vet ./...`, `CGO_ENABLED=0 go test ./...`,
  integration-tag test compilation, `golangci-lint v2.14.0 --build-tags=integration`,
  `go mod tidy -diff`, and `go mod verify` passed.
- The live OceanBase acceptance suite was not rerun for v0.5.1. Results under `tests/acceptance`
  were recorded on earlier driver baselines and remain historical.

## v0.5.0 — 2026-12-23

### Changed

- **Breaking: Go 1.27 minimum.** The module `go` directive is now `1.27.0`, because
  `go-oceanbase v0.5.0` requires Go 1.27.0. There are no dialector API changes.
- Updated `github.com/cocosip/go-oceanbase` from v0.4.2 to v0.5.0. Apart from raising the Go
  minimum, the driver's v0.5.0 release contains no API changes.
- Updated `github.com/mattn/go-sqlite3` from v1.14.53 to v1.14.55.
- `gorm.io/gorm v1.31.2`, `golang.org/x/sys v0.51.0`, and `golang.org/x/text v0.45.0` were
  already current and remain at those versions.

### Documentation

- Updated the README, design, and development documents to the Go 1.27 / `go-oceanbase v0.5.0`
  baseline.
- Added this changelog.

### Verification

- On Go 1.27.5 (Windows amd64): `go build ./...`, `go vet ./...`,
  `CGO_ENABLED=0 go test ./...`, integration-tag test compilation, `go mod tidy -diff`, and
  `go mod verify` passed.
- The live OceanBase acceptance suite was not rerun for v0.5.0. Results under
  `tests/acceptance` were recorded on the earlier v0.1.4 driver baseline and remain historical.
