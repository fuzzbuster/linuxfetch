# Download Storage

The built-in downloader keeps incomplete ISOs in the user cache. Each new download has a random cache identity, independent of its display filename. Resuming opens that identity; starting another download with the same filename does not overwrite retained bytes.

`Download` coordinates transfer, pause, cancellation, and publication. Its private `downloadStorage` owns the record, payload paths, fixed segment boundaries, destination, and staging file. The UI restores a record instead of supplying a byte offset.

## Resume

Version 1 records persist inclusive segment intervals and the final destination. The connection setting controls worker count, never the interpretation of existing chunks. Single-file downloads stay single-file. Resume progress comes from validated file sizes rather than the last checkpoint's byte counter. Range responses must match the requested interval and total.

Completed caches can publish without network access. Incomplete segmented caches require a server that honors Range; loss of Range support produces an error and retains the data.

The original destination is shown when a resumable image is selected. Choosing another save folder updates that record. Legacy single-file caches use the selected folder on their first resume. Legacy chunks without recorded boundaries require a redownload decision; they remain available to keep or clear.

## Publication

Assembly writes to a tracked temporary file beside the final destination, so cache and destination can be on different volumes. The downloader checks completeness, closes and syncs the assembled file, and verifies SHA-256 when available before replacing the target with `os.Rename`.

An assembly, verification I/O, or rename failure retains source payloads and leaves the previous target intact. A proven checksum mismatch invalidates the corrupt cache for a fresh retry. Successful publication removes the cache. Startup never infers publication from a matching target filename and size.

Source payloads and the assembled file coexist until publication. Peak space for new data is approximately twice the ISO size, excluding a previous target. Filesystem replacement and power-loss guarantees depend on the platform; Windows does not provide the same atomicity guarantee as Unix.

## Cancellation and Clearing

Cancellation, including cancellation caused by switching distributions or mirrors, preserves download data. Pause, cancellation, and retry serialize the writer lifecycle and join all transfer, verification, and checkpoint work.

Checkpoint replacement uses a synced temporary JSON file and rename. Periodic saves occur during transfer; there is no independent heartbeat writer that can recreate a cleared cache.

Settings statistics count all cache records, including retained and unsupported legacy downloads, and their tracked staging files. Clearing stops the current task, waits for its writes to finish, and removes those artifacts while leaving saved ISOs alone.

## Files

| Files | Responsibility |
| --- | --- |
| `download_storage.go`, `resume.go` | Cache identity, fixed layout, checkpoints, discovery, retention, removal, and statistics |
| `download.go`, `chunked.go`, `single.go`, `download_publish.go` | Serialized task lifecycle, bounded Range transfer, destination-volume assembly, verification, and publication |
| `actions.go`, `app.go` | Restore records and destinations, preserve cache during selection changes, and avoid size-based startup deletion; share the existing refresh path |
| `sections.go`, `settings.go`, `view.go` | Display resume destinations, coordinate clearing, and explain unsupported legacy caches |
| `i18n_en.go`, `i18n_zh.go` | Cancellation, clearing, connection-count, and cache-error messages |
| `download_storage_test.go`, `download_lifecycle_test.go`, `download_test.go`, `resume_test.go`, `actions_test.go` | Transfer, resume, retention, publication, cancellation, clearing, and startup regressions |
| `AGENTS.md`, `GLOSSARY.md`, `docs/DOWNLOAD_STORAGE.md` | English documentation convention, domain vocabulary, and storage behavior |
