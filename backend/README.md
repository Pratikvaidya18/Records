# Records API

Go development API for synthetic intake, mapping, validation and source review. Start with the root [README](../README.md), [status](../STATUS.md) and [dependencies](../DEPENDENCIES.md).

```sh
go mod download
go build ./...
RECORDS_DEVELOPMENT_MODE=synthetic-only DATA_DIR="$(mktemp -d)" go run -buildvcs=false .
```

The executable binds to loopback and uses local JSON/file storage. It does not configure production identity or the PostgreSQL repository. Client namespaces are not authentication.

CSV/XLSX source intake preserves raw evidence and requires reviewed boundaries and mappings. Formulas, ambiguous units and unsupported source structures fail closed. Exact-decimal values and explicit missing-value states remain distinct. Data review does not establish statutory applicability or acceptance.

Technical package notes describe bounded implementation slices and historical checks. Refer to the root VERIFICATION.md for checks performed on this handoff. Source-driven Form T output remains blocked; the separate experimental Form XVII/summary renderer is not evidence that Form T is complete.
