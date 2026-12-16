# Third-party notices

Components derived from `qatlas-cli`, `qatlas-connect` and `qatlas-sysmin` retain their original AGPL-3.0 license.

| Source | Copyright | License | Included components |
| --- | --- | --- | --- |
| `qatlas-cli/internal/i18n/detect_unix.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Locale detection on non-Windows systems |
| `qatlas-cli/internal/i18n/detect_windows.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Windows preferred UI language detection |
| `qatlas-cli/internal/i18n/i18n.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Language parsing and catalog lookup |
| `qatlas-cli/internal/i18n/i18n_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Language package tests |
| `qatlas-cli/internal/projectpath/projectpath.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Project path resolution |
| `qatlas-cli/internal/projectpath/projectpath_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Project path tests |
| `qatlas-cli/internal/filelock/doc.go` | Copyright 2026 castrowithcee | AGPL-3.0 | File lock package documentation |
| `qatlas-cli/internal/filelock/lock_unix.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Advisory file locking on non-Windows systems |
| `qatlas-cli/internal/filelock/lock_windows.go` | Copyright 2026 castrowithcee | AGPL-3.0 | File locking on Windows |
| `qatlas-cli/internal/fileretry/fileretry.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Bounded retry for transient file errors |
| `qatlas-cli/internal/fileretry/fileretry_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | File retry tests |
| `qatlas-cli/internal/fileretry/transient_other.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Transient file error classification on non-Windows systems |
| `qatlas-cli/internal/fileretry/transient_windows.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Transient Windows file error classification |
| `qatlas-cli/internal/vaultproc/vaultproc.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Local channel endpoint, socket path and peer checks (`localipc/localipc.go`, `localipc/endpoint_unix.go`) |
| `qatlas-cli/internal/vaultproc/dial_socket.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Unix socket dialing (`localipc/endpoint_unix.go`) |
| `qatlas-cli/internal/vaultproc/listen_unix.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Unix socket listener with single-instance lock and successor handover (`localipc/listen_unix.go`, `localipc/endpoint_unix.go`) |
| `qatlas-cli/internal/vaultproc/runtimedir_linux.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Linux runtime directory (`localipc/runtime_linux.go`) |
| `qatlas-cli/internal/vaultproc/socketdir_darwin.go` | Copyright 2026 castrowithcee | AGPL-3.0 | macOS socket directory (`localipc/runtime_darwin.go`) |
| `qatlas-cli/internal/vaultproc/peer_linux.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Linux peer verification, user check of a hardened server, replaced program detection, and hardening (`localipc/peer_linux.go`) |
| `qatlas-cli/internal/vaultproc/peer_darwin.go` | Copyright 2026 castrowithcee | AGPL-3.0 | macOS peer verification, replaced program detection, and hardening (`localipc/peer_darwin.go`) |
| `qatlas-cli/internal/vaultproc/peer_windows.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Windows peer verification, replaced program detection, and hardening (`localipc/peer_windows.go`) |
| `qatlas-cli/internal/vaultproc/pipe_windows.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Windows named pipe (`localipc/pipe_windows.go`, `localipc/endpoint_windows.go`) |
| `qatlas-cli/internal/vaultproc/unix_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Unix channel tests (`localipc/localipc_unix_test.go`, `localipc/localipc_linux_test.go`) |
| `qatlas-cli/internal/vaultproc/peer_darwin_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | macOS channel tests (`localipc/peer_darwin_test.go`) |
| `qatlas-cli/internal/vaultproc/socketdir_darwin_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | macOS socket directory tests (`localipc/peer_darwin_test.go`) |
| `qatlas-cli/internal/vaultproc/harden_darwin_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | macOS hardening tests (`localipc/peer_darwin_test.go`) |
| `qatlas-cli/internal/vaultproc/windows_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Windows channel tests (`localipc/localipc_windows_test.go`) |
| `qatlas-cli/internal/vaultproc/harden_windows_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Windows hardening tests (`localipc/localipc_windows_test.go`) |
| `qatlas-cli/internal/vaultproc/client.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Server check before the challenge and peer process id in refusals (`localipc/localipc.go`) |
| `qatlas-cli/internal/vaultproc/handover.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Successor process handle (`background/background.go`) |
| `qatlas-cli/internal/vaultproc/handover_unix_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Handover tests (`localipc/channel_unix_test.go`) |
| `qatlas-sysmin/internal/daemon/listen.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Service socket mode (`localipc/service_linux.go`) |
| `qatlas-sysmin/internal/daemon/peer.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Root or group admission of service clients (`localipc/service_linux.go`) |
| `qatlas-sysmin/internal/client/client.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Service user check of the server (`localipc/service_linux.go`) |
| `qatlas-connect/internal/cli/mcp.go` | Copyright 2026 castrowithcee | AGPL-3.0 | MCP server over standard input and output: message loop, version negotiation, tool calls and cancellation (`mcpserver/server.go`, `mcpserver/protocol.go`, `mcpserver/call.go`) |
| `qatlas-connect/internal/cli/mcp_id_scan.go` | Copyright 2026 castrowithcee | AGPL-3.0 | ID of an oversized message in fixed memory (`mcpserver/idscan.go`) |
| `qatlas-cli/internal/vaultproc/serve.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Report words and start timeout (`background/background.go`, `background/start.go`) |
| `qatlas-cli/internal/vaultproc/serve_unix.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Detached process start with handover and report pipes on Linux and macOS (`background/start_unix.go`, `background/child.go`) |
| `qatlas-cli/internal/vaultproc/serve_windows.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Detached process start with handover and report pipes on Windows (`background/start_windows.go`) |
| `qatlas-cli/internal/vaultproc/serve_other.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Unsupported platform start (`background/unsupported.go`) |
| `qatlas-cli/internal/vaultproc/serve_unix_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Process start tests (`background/background_test.go`) |
| `qatlas-cli/internal/cli/vaultproc_unix.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Inherited descriptors on Linux and macOS (`background/start_unix.go`) |
| `qatlas-cli/internal/cli/vaultproc_windows.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Inherited standard streams on Windows (`background/start_windows.go`) |
| `qatlas-cli/internal/cli/vaultproc_serve.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Handover reading and report handling (`background/child.go`) |
| `qatlas-cli/internal/cli/vaultproc_linux.go` | Copyright 2026 castrowithcee | AGPL-3.0 | systemd-logind KillUserProcesses detection (`background/logind_linux.go`) |
| `qatlas-cli/internal/cli/vaultproc_linux_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | logind detection tests (`background/logind_linux_test.go`) |
| `qatlas-cli/internal/cli/vaultproc_darwin.go` | Copyright 2026 castrowithcee | AGPL-3.0 | macOS logout behavior (`background/logind_other.go`) |
| `qatlas-cli/internal/cli/vaultproc_other.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Logout behavior on other systems (`background/logind_other.go`) |
| `qatlas-cli` | Copyright 2026 castrowithcee | AGPL-3.0 | CLI output formats and TOON encoder; error and confirmation handling; help topics and manpage helpers |
| `qatlas-cli/internal/application/compact.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Dropping null members, empty lists, and empty objects (`output/empty.go`) |
| `qatlas-cli/internal/application/original.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Redacting and bounding an external answer (`cli/external.go`) |
| `qatlas-cli/internal/cli/errors.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Next step per route and external answer block (`cli/errors.go`, `cli/external.go`) |
| `qatlas-cli/internal/cli/cli.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Global output and agent flags, format resolution, version template, syntax errors with usage, and help topic commands (`cobracli/cobracli.go`) |
| `qatlas-cli/internal/cli/config.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Rejection of unexpected positional arguments (`cobracli/cobracli.go`) |
| `qatlas-sysmin/internal/cli/cli.go`, `qatlas-sysmin/internal/cli/errors.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Root command conventions and syntax errors (`cobracli/cobracli.go`) |
| `qatlas-cli/cmd/gen-man/main.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Help topics section of the manpage (`manpage/manpage.go`) |
| `qatlas-cli/internal/config/config.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Configuration path precedence |
| `qatlas-cli/internal/config/store.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Configuration write preparation and atomic replacement |
| `qatlas-cli/internal/config/store_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Atomic replacement, symlink, and permission tests |
| `qatlas-cli/internal/config/store_windows_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Windows lock and backup ACL tests |
| `qatlas-cli/internal/config/fileio.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Retried file reads and store observer |
| `qatlas-cli/internal/config/backup_other.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Private Unix file and directory modes |
| `qatlas-cli/internal/config/backup_windows.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Private Windows file, directory, and lock ACLs |
| `qatlas-cli/internal/config/transaction.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Configuration revisions, stable lock files, transactions, and revision of a saved value |
| `qatlas-cli/internal/config/transaction_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Transaction and concurrent update tests |
| `qatlas-cli/internal/config/backup.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Configuration backups, first hand version, rotation, and backup copies |
| `qatlas-cli/internal/config/restore.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Backup listing, reading, snapshot, restore, and undo |
| `qatlas-cli/internal/config/backup_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Backup behavior tests |
| `qatlas-cli/internal/config/restore_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Restore behavior tests |
| `qatlas-cli/internal/config/newfile.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Exclusive creation of private files |
| `qatlas-cli/internal/release/release.go` | Copyright 2026 castrowithcee | AGPL-3.0 | SSH signature, checksum and program hash verification (`release/release.go`, `release/program.go`) |
| `qatlas-cli/internal/release/release_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Signature verification tests |
| `qatlas-cli/internal/release/releasetest/releasetest.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Test signing helper (`release/releasetest/releasetest.go`) |
| `qatlas-cli/internal/release/releasetest/server.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Test release server (`release/releasetest/server.go`) |
| `qatlas-cli/internal/selfupdate/semver.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Release version comparison |
| `qatlas-cli/internal/selfupdate/releases.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Release listing and selection |
| `qatlas-cli/internal/selfupdate/selfupdate.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Verified release download, archive extraction, one-step update, token, progress, replacement hooks and release files |
| `qatlas-cli/internal/selfupdate/configcheck.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Isolated configuration check of a prepared program (`selfupdate/configcheck.go`) |
| `qatlas-cli/internal/selfupdate/consequences.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Installation consequences data (`selfupdate/consequences.go`) |
| `qatlas-cli/internal/selfupdate/consequences_linux.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Process count through /proc (`selfupdate/consequences_linux.go`, `selfupdate/consequences_other.go`) |
| `qatlas-sysmin/internal/selfupdate/selfupdate.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Companion file replacement, directory sync and missing release status (`selfupdate/install.go`, `selfupdate/selfupdate.go`) |
| `qatlas-cli/internal/selfupdate/replace.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Staged executable replacement and Windows retry |
| `qatlas-cli/internal/tui/text.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Catalog lookup, key placeholders and language preference resolution (`tui/text.go`, `uiprefs/language.go`) |
| `qatlas-cli/internal/tui/keymap.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Key placeholder replacement, key table, levels, rebinding and key labels (`tui/text.go`, `tui/keymap.go`, `tui/keyrules.go`) |
| `qatlas-cli/internal/tui/keys.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Text input before keys and shifted function key names (`tui/keymap.go`) |
| `qatlas-cli/internal/uiprefs/keys.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Rules of a binding and fallback of colliding bindings (`tui/keyrules.go`) |
| `qatlas-cli/internal/tui/text_en.go` | Copyright 2026 castrowithcee | AGPL-3.0 | General English texts (`tui/catalog.go`) |
| `qatlas-cli/internal/tui/text_de.go` | Copyright 2026 castrowithcee | AGPL-3.0 | General German texts (`tui/catalog.go`) |
| `qatlas-cli/internal/tui/text_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Catalog key, format verb and fallback tests (`tui/text_test.go`, `uiprefs/language_test.go`) |
| `qatlas-cli/internal/tui/text_catalog_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Declared ID and placeholder tests (`tui/text_test.go`) |
| `qatlas-cli/internal/uiprefs/uiprefs.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Language preference values, preferences file, load fallbacks and save (`uiprefs/language.go`, `uiprefs/uiprefs.go`) |
| `qatlas-cli/internal/invokelog/invokelog.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Day files, hash chain, retention cut, tail reading and locked append (`auditlog/auditlog.go`) |
| `qatlas-cli/internal/invokelog/mac.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Log key derivation, check values and checker (`auditlog/key.go`) |
| `qatlas-cli/internal/invokelog/verify.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Chain and check value verification with line results (`auditlog/verify.go`) |
| `qatlas-cli/internal/invokelog/summary.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Day ranges in a location (`auditlog/read.go`) |
| `qatlas-cli/internal/invokelog/activity.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Daily activity (`auditlog/read.go`) |
| `qatlas-cli/internal/invokelog/invokelog_test.go`, `lastline_test.go`, `mac_test.go`, `lines_test.go`, `activity_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Chain, retention, concurrency, check value and line result tests (`auditlog/*_test.go`) |
| `qatlas-cli/internal/invokelog` | Copyright 2026 castrowithcee | AGPL-3.0 | Compatibility test data written by the original logger with invented values (`auditlog/testdata/compat`) |
| `qatlas-sysmin/internal/tui/text.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Catalog lookup (`tui/text.go`) |
| `qatlas-sysmin/internal/tui/text_en.go` | Copyright 2026 castrowithcee | AGPL-3.0 | General English texts (`tui/catalog.go`) |
| `qatlas-sysmin/internal/tui/text_de.go` | Copyright 2026 castrowithcee | AGPL-3.0 | General German texts (`tui/catalog.go`) |
| `qatlas-sysmin/internal/tui/text_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Catalog key, format verb and fallback tests (`tui/text_test.go`) |
| `qatlas-cli/internal/redact/redact.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Redaction of registered values (`redact/redact.go`, `redact/doc.go`) |
| `qatlas-cli/internal/redact/redact_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Redaction tests (`redact/redact_test.go`) |
| `qatlas-sysmin/internal/redact/redact.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Redaction of registered values (`redact/redact.go`) |
| `qatlas-cli/internal/provider/ratelimit/ratelimit.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Per-key request spacing and registry (`ratelimit/ratelimit.go`, `ratelimit/doc.go`) |
| `qatlas-cli/internal/provider/ratelimit/ratelimit_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Rate limit tests (`ratelimit/ratelimit_test.go`) |
| `qatlas-cli/internal/provider/transport.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Client without redirects and Retry-After (`httpx/transport.go`) |
| `qatlas-cli/internal/provider/cursor.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Request-bound cursors (`httpx/cursor.go`) |
| `qatlas-cli/internal/provider/status.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Status classification and bounded JSON reading (`httpx/status.go`) |
| `qatlas-cli/internal/provider/provider.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Error classes and answer types (`httpx/status.go`, `httpx/original.go`) |
| `qatlas-cli/internal/provider/original.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Bounded error answer reading (`httpx/original.go`) |
| `qatlas-cli/internal/provider/transport_test.go`, `cursor_test.go`, `status_test.go`, `original_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | HTTP mechanics tests (`httpx/*_test.go`) |
| `qatlas-cli/internal/application/schema.go` | Copyright 2026 castrowithcee | AGPL-3.0 | JSON Schema subset validation (`jsonschema/jsonschema.go`) |
| `qatlas-cli/internal/application/application_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Schema validation tests (`jsonschema/jsonschema_test.go`) |
| `qatlas-cli/internal/cli/architecture_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | File walk, import and qualified identifier checks, name matching and shrinking exception list (`archtest/archtest.go`, `archtest/checks.go`) |
| `qatlas-cli/internal/provider/sdk_guard_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Declaration, construction and literal checks (`archtest/checks.go`) |
| `qatlas-cli/internal/tui/keymap_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Key literal check, key table, collision, label and rebinding tests (`archtest/checks.go`, `tui/keymap_test.go`, `tui/keyliterals_test.go`) |
| `qatlas-cli/internal/tui/keybinding_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Extra key, capture and stored key name tests (`tui/keymap_test.go`) |
| `qatlas-cli/internal/uiprefs/keys_test.go`, `uiprefs_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Rule, fallback and preferences file tests (`tui/keymap_test.go`, `uiprefs/uiprefs_test.go`) |
| `qatlas-cli/internal/tui/color_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Colour constructor check (`archtest/checks.go`) |
| `qatlas-cli/internal/tui/text_catalog_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Declared text ID check (`archtest/catalog.go`) |
| `qatlas-sysmin/internal/cli/architecture_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Surface import and store handle checks (`archtest/checks.go`) |
| `qatlas-sysmin/internal/tui/keymap_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Key literal check (`archtest/checks.go`) |
| `qatlas-sysmin/internal/tui/keytable_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Keys terminals and multiplexers take and their second ways (`tui/keyrules.go`, `tui/keymap_test.go`) |
| `qatlas-sysmin/internal/tui/keymap.go`, `qatlas-sysmin/internal/uiprefs/keys.go`, `qatlas-sysmin/internal/uiprefs/uiprefs.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Key table and preferences, compared with the CLI (`tui/keymap.go`, `uiprefs/uiprefs.go`) |
| `qatlas-cli/internal/vault/vault.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Vault states and file layout (`vault/vault.go`) |
| `qatlas-cli/internal/vault/crypto.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Key wrapping with scrypt and age encryption (`vault/crypto.go`) |
| `qatlas-cli/internal/vault/format.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Permission error, permission-checked reads and atomic private writes (`vault/file.go`) |
| `qatlas-cli/internal/vault/operations.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Unlock, document reads and writes (`vault/operations.go`) |
| `qatlas-cli/internal/vault/pending.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Pending entries and their merge (`vault/pending.go`) |
| `qatlas-cli/internal/vault/switch.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Encrypt, decrypt, passphrase change and verification (`vault/switch.go`) |
| `qatlas-cli/internal/vault/checkpoint.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Checkpoint and restore (`vault/checkpoint.go`) |
| `qatlas-cli/internal/vault/snapshot.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Snapshot and recipient (`vault/snapshot.go`) |
| `qatlas-cli/internal/vault/status.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Vault status (`vault/vault.go`) |
| `qatlas-cli/internal/vault/settings.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Key derivation and check values from the vault key (`vault/sealed.go`) |
| `qatlas-cli/internal/vault/workfactor.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Work factor limited to test binaries (`vault/vault.go`) |
| `qatlas-cli/internal/vault/terminal.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Passphrase from the controlling terminal (`vault/terminal.go`) |
| `qatlas-cli/internal/vault/terminal_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Non-interactive prompt test (`vault/terminal_test.go`) |
| `qatlas-connect/internal/vault/terminal.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Hidden line input that ends with a context (`vault/terminal.go`) |
| `qatlas-cli/internal/vault/mode_other.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Private Unix file modes (`vault/perm_other.go`) |
| `qatlas-cli/internal/vault/mode_windows.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Windows ACL check and private ACLs (`vault/perm_windows.go`) |
| `qatlas-cli/internal/vault/mode_windows_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Windows ACL tests (`vault/perm_windows_test.go`) |
| `qatlas-cli/internal/vault/vault_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Vault behavior tests (`vault/vault_test.go`) |
| `qatlas-sysmin/internal/vault/operations.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Create with the key file written last, kept documents on failed writes (`vault/operations.go`) |
| `qatlas-sysmin/internal/vault/crypto.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Refusal of an empty passphrase on unlock (`vault/crypto.go`) |
| `qatlas-sysmin/internal/vault/snapshot.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Opening with the vault key alone (`vault/snapshot.go`) |
| `qatlas-sysmin/internal/vault/vault.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Concurrency-safe vault value (`vault/vault.go`) |
| `qatlas-sysmin/internal/vault/vault_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Vault rejection tests (`vault/vault_test.go`) |
| `qatlas-connect/internal/vault/replace.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Write lock across processes taken once at the outermost call (`vault/lock.go`) |
| `qatlas-connect/internal/vault/write.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Writes on the document read under the lock, undo of one write that keeps another writer's change (`vault/lock.go`, `vault/update.go`, `vault/undo.go`) |
| `qatlas-connect/internal/vault/checkpoint.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Checkpoint journal of this value's writes and queued entries, removal of a directory holding only the lock file (`vault/journal.go`, `vault/checkpoint.go`) |
| `qatlas-connect/internal/vault/fileio.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Retry of transient file failures on stat, read and replace (`vault/retry.go`) |
| `qatlas-connect/internal/vault/concurrent_test.go`, `replace_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Concurrent write, undo and restore tests (`vault/lock_test.go`, `vault/revert_test.go`) |
| `qatlas-cli/internal/vault/approval.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Labelled SHA-256 fingerprint over canonical JSON, approval record with state and time (`approval/fingerprint.go`, `approval/store.go`) |
| `qatlas-cli/internal/approval/approval.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Open changes between approved and current state (`approval/store.go`, `approval/diff.go`) |
| `qatlas-cli/internal/cli/admin.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Admin check with terminal and passphrase before an approval (`approval/admin.go`) |
| `qatlas-sysmin/internal/approval/approval.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Approval bound to the fingerprint of the state that was shown, integrity check of approved states (`approval/store.go`) |
| `qatlas-sysmin/internal/approval/diff.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Path diff of canonical documents (`approval/diff.go`) |
| `qatlas-cli/internal/tui/theme.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Palette roles, hand-picked dark and light palettes, theme registry and text styles (`tui/palette.go`, `tui/theme.go`, `tui/styles.go`) |
| `qatlas-cli/internal/tui/colorprofile.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Colour profile detection and NO_COLOR handling (`tui/color.go`) |
| `qatlas-cli/internal/tui/termtheme.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Contrast, mixed terminal palette, plain palette and 256-colour stepping (`tui/color.go`, `tui/palette.go`, `tui/theme.go`) |
| `qatlas-cli/internal/tui/themes_builtin.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Built-in scheme themes (`tui/theme.go`) |
| `qatlas-cli/internal/tui/canvas.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Painting every cell with the ground colour (`tui/styles.go`) |
| `qatlas-cli/internal/tui/widgets.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Panel, tab strip, status mark, button and category mark (`tui/widgets.go`) |
| `qatlas-cli/internal/tui/render.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Cell clipping, truncation, wrapping, padding and selected rows (`tui/widgets.go`, `tui/styles.go`) |
| `qatlas-cli/internal/tui/layout.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Frame order, header layout and tab line narrowing (`tui/frame.go`) |
| `qatlas-cli/internal/tui/areas.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Areas with sub-tabs and the sub-tab line (`tui/frame.go`) |
| `qatlas-cli/internal/tui/footer.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Footer groups, ranks, dropping and shortening (`tui/footer.go`) |
| `qatlas-cli/internal/tui/uniformkeys_test.go`, `qatlas-cli/internal/tui/keymap_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Zone order, tab wrap-around and footer key tests (`tui/frame_test.go`) |
| `qatlas-sysmin/internal/tui/layout.go`, `qatlas-sysmin/internal/tui/areas.go`, `qatlas-sysmin/internal/tui/footer.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Header levels, bar focus mark and tab shrinking, compared with the CLI (`tui/frame.go`, `tui/footer.go`) |
| `qatlas-sysmin/internal/tui/frame_bars_test.go`, `qatlas-sysmin/internal/tui/header_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Frame order, focus mark, narrow tab line and header tests (`tui/frame_test.go`) |
| `qatlas-cli/internal/tui/mouse.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Click targets with zones below elements, left click and wheel only, merged wheel notches and the filter of split mouse reports (`tui/mouse.go`, `tui/input.go`) |
| `qatlas-cli/internal/tui/keys.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Linux console function keys and typed text keys (`tui/input.go`) |
| `qatlas-cli/internal/tui/commandline.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Command register, matching by name and alias, refusal with reason, scrolling list with keys in force (`tui/commandline.go`) |
| `qatlas-cli/internal/tui/mouse_test.go`, `qatlas-cli/internal/tui/mouse_input_test.go`, `qatlas-cli/internal/tui/mouse_zone_test.go`, `qatlas-cli/internal/tui/commandline_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Click, zone, wheel, split report and command line tests (`tui/mouse_test.go`, `tui/input_test.go`, `tui/commandline_test.go`) |
| `qatlas-sysmin/internal/tui/mouse.go`, `qatlas-sysmin/internal/tui/commandline.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Wheel under the pointer that stops at the ends, exact names first, normalized typed names and the position line, compared with the CLI (`tui/mouse.go`, `tui/commandline.go`) |
| `qatlas-sysmin/internal/tui/mouse_test.go`, `qatlas-sysmin/internal/tui/mouse_input_test.go`, `qatlas-sysmin/internal/tui/commandline_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Button, wheel, split report and command line tests (`tui/mouse_test.go`, `tui/input_test.go`, `tui/commandline_test.go`) |
| `qatlas-cli/internal/tui/list.go`, `qatlas-cli/internal/tui/listgroups.go`, `qatlas-cli/internal/tui/listbar.go`, `qatlas-cli/internal/tui/dropdown.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Filtered list with selection by name, scroll window, table layout, groups with fold state, filter bar with value list and search field, and row clicks that mark before they open (`tui/list.go`, `tui/filterbar.go`) |
| `qatlas-cli/internal/tui/list_test.go`, `qatlas-cli/internal/tui/listgroups_test.go`, `qatlas-cli/internal/tui/listbar_test.go`, `qatlas-cli/internal/tui/uniformkeys_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Selection, filter, window, group, position, filter bar and end-of-list tests (`tui/list_test.go`, `tui/filterbar_test.go`) |
| `qatlas-sysmin/internal/tui/list.go`, `qatlas-sysmin/internal/tui/listgroups.go`, `qatlas-sysmin/internal/tui/listview.go` | Copyright 2026 castrowithcee | AGPL-3.0 | List, groups without a fixed key and list frame, compared with the CLI (`tui/list.go`) |
| `qatlas-cli/internal/tui/formview.go`, `qatlas-cli/internal/tui/sections.go`, `qatlas-cli/internal/tui/problems.go`, `qatlas-cli/internal/tui/render.go`, `qatlas-cli/internal/tui/textinput.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Form rows with label column and framed or one-line fields, section list and headings, closed advanced sections, problems under their rows, masked and stored secrets, and the fallbacks that keep the focus in view (`tui/form.go`, `tui/formview.go`, `tui/textline.go`) |
| `qatlas-cli/internal/tui/modal.go`, `qatlas-cli/internal/tui/dialogpanel.go`, `qatlas-cli/internal/tui/dialogbuttons.go`, `qatlas-cli/internal/tui/inputmodal.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Question shape, dimmed overlay, buttons from the answers with default and danger, input dialog with its notes, and the workspace fallback (`tui/dialog.go`) |
| `qatlas-cli/internal/tui/formstyle_test.go`, `qatlas-cli/internal/tui/formkeys_test.go`, `qatlas-cli/internal/tui/german_forms_test.go`, `qatlas-cli/internal/tui/modal_test.go`, `qatlas-cli/internal/tui/dialogbuttons_test.go`, `qatlas-cli/internal/tui/inputmodal_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Form size, save key, masked field, centred dialog, button and input dialog tests (`tui/form_test.go`, `tui/dialog_test.go`) |
| `qatlas-sysmin/internal/tui/form.go`, `qatlas-sysmin/internal/tui/confirm.go`, `qatlas-sysmin/internal/tui/modal.go`, `qatlas-sysmin/internal/tui/inputmodal.go`, `qatlas-sysmin/internal/tui/dialogbuttons.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Choices that step in place, ticks under a cursor, a wheel that stops at the ends, answers only by their keys, compared with the CLI (`tui/form.go`, `tui/dialog.go`) |
| `qatlas-cli/internal/tui/titleline.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Title line (`tui/widgets.go`) |
| `qatlas-cli/internal/tui/pickerbox.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Tick box (`tui/widgets.go`) |
| `qatlas-cli/internal/tui/icons.go` | Copyright 2026 castrowithcee | AGPL-3.0 | UTF-8 terminal detection (`tui/color.go`) |
| `qatlas-cli/internal/tui/icons_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Icon width rules (`tui/icon.go`, `tui/icon_test.go`) |
| `qatlas-cli/internal/tui/theme_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Theme, contrast, terminal theme and painting tests (`tui/theme_test.go`, `tui/widgets_test.go`) |
| `qatlas-cli/internal/tui/themes_builtin_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Built-in theme tests (`tui/themes_builtin_test.go`) |
| `qatlas-cli/scripts/gen_tui_themes.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Theme generator (`scripts/gen_tui_themes.go`) |
| `qatlas-cli/scripts/gen_tui_themes_notices.txt` | Copyright 2026 castrowithcee | AGPL-3.0 | Scheme selection and upstream copyright notices (`scripts/gen_tui_themes_schemes.txt`) |
| `qatlas-sysmin/internal/tui/theme.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Palette roles and text styles, compared with the CLI (`tui/palette.go`, `tui/styles.go`) |
| `qatlas-sysmin/internal/tui/colorprofile.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Colour profile detection, compared with the CLI (`tui/color.go`) |
| `qatlas-sysmin/internal/tui/widgets.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Widgets, compared with the CLI (`tui/widgets.go`) |
| `qatlas-cli/internal/tui/help.go`, `qatlas-cli/internal/tui/info.go`, `qatlas-cli/internal/tui/doclink.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Help with topic tabs, headings and the key list in force, over the screen or in the workspace, and the explanation with its term and documentation address shown in full and linked, over the screen or in a pane (`tui/help.go`, `tui/explanation.go`) |
| `qatlas-cli/internal/helptopics/terms.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Terms with stable IDs (`helptopics/terms.go`) |
| `qatlas-cli/internal/tui/help_test.go`, `qatlas-cli/internal/tui/info_test.go`, `qatlas-cli/internal/helptopics/helptopics_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Help, explanation and term tests (`tui/help_test.go`, `tui/explanation_test.go`, `helptopics/helptopics_test.go`) |
| `qatlas-sysmin/internal/tui/popup.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Keys of this screen and of every screen in the help, and a topic strip that keeps the shown topic, compared with the CLI (`tui/help.go`) |
| `qatlas-sysmin/internal/auditlog/auditlog.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Damaged-line markers and the chain end behind a damaged line (`auditlog/auditlog.go`) |
| `qatlas-sysmin/internal/auditlog/verify.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Problem kinds and lines, documented damage and signature state (`auditlog/verify.go`) |
| `qatlas-sysmin/internal/auditlog/read.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Filtered, paged reading (`auditlog/read.go`) |
| `qatlas-sysmin/internal/auditlog/auditlog_test.go`, `damage_test.go`, `key_test.go`, `read_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Chain, damage, check value and reading tests (`auditlog/*_test.go`) |
| `qatlas-cli/e2e_pty_linux_test.go`, `qatlas-cli/e2e_pty_darwin_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Pseudo-terminal opening and echo state on Linux and macOS (`ptytest/pty_linux.go`, `ptytest/pty_darwin.go`, `ptytest/terminal_unix.go`) |
| `qatlas-cli/e2e_terminal_unix_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Program start at a controlling terminal, output collection and process checks on Linux and macOS (`ptytest/ptytest.go`, `ptytest/terminal_unix.go`) |
| `qatlas-cli/e2e_terminal_windows_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Pseudo console start, environment block and process checks on Windows (`ptytest/terminal_windows.go`) |
| `qatlas-sysmin/internal/cli/projects_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Linux pseudo-terminal unlock through x/sys (`ptytest/pty_linux.go`) |
| `qatlas-cli/scripts/release.sh` | Copyright 2026 castrowithcee | AGPL-3.0 | SemVer check, target matrix, build flags, archive layout and checksums (`release/releasebuild/build.go`, `release/releasebuild/archive.go`) |
| `qatlas-sysmin/scripts/release.sh` | Copyright 2026 castrowithcee | AGPL-3.0 | Reproducible archives with fixed order, owner, time and modes (`release/releasebuild/archive.go`) |
| `qatlas-cli/scripts/install.sh` | Copyright 2026 castrowithcee | AGPL-3.0 | Installer for Linux, macOS and WSL (`release/installer/install.sh.tmpl`) |
| `qatlas-sysmin/scripts/install.sh` | Copyright 2026 castrowithcee | AGPL-3.0 | Mandatory signature check before any change (`release/installer/install.sh.tmpl`) |
| `qatlas-cli/scripts/install.ps1` | Copyright 2026 castrowithcee | AGPL-3.0 | Installer for Windows (`release/installer/install.ps1.tmpl`) |
| `qatlas-cli/scripts/install_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Installer tests for Linux and macOS (`release/installer/install_sh_test.go`, `release/installer/installer_test.go`) |
| `qatlas-cli/scripts/install_ps1_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Installer tests for Windows (`release/installer/install_ps1_test.go`) |
| `qatlas-cli/.github/workflows/release.yml` | Copyright 2026 castrowithcee | AGPL-3.0 | Release workflow with an isolated signing job (`.github/workflows/release.yml`) |
| `qatlas-sysmin/.github/workflows/release.yml` | Copyright 2026 castrowithcee | AGPL-3.0 | Format check before the release build (`.github/workflows/release.yml`) |
| `qatlas-cli/internal/vaultproc/protocol.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Bounded JSON lines, challenge and proof, fixed answer codes (`vaultproc/protocol.go`, `vaultproc/errors.go`) |
| `qatlas-cli/internal/vaultproc/server.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Vault process server with idle and maximum unlock time, requests in flight and lock on a replaced program (`vaultproc/server.go`) |
| `qatlas-cli/internal/vaultproc/client.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Vault process client with challenge, retry on a replaced process and handover phases (`vaultproc/client.go`) |
| `qatlas-cli/internal/vaultproc/handover.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Handover prepare and commit, release and program verification (`vaultproc/handover.go`) |
| `qatlas-cli/internal/vaultproc/vaultproc.go`, `serve.go`, `serve_unix.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Socket name from the vault path, start and wait for the vault process (`vaultproc/run.go`) |
| `qatlas-cli/internal/cli/vaultproc_serve.go`, `vaultproc_unix.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Hardening before the handover is read, successor wait, stop signals and socket watch (`vaultproc/run.go`, `vaultproc/server.go`) |
| `qatlas-cli/internal/cli/update.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Vault process handover around the program replacement (`vaultproc/replace.go`) |
| `qatlas-cli/internal/vaultproc/server_test.go`, `protocol_test.go`, `handover_unix_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Vault process tests (`vaultproc/*_test.go`) |
| `qatlas-sysmin/internal/daemon/server.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Registered operations, fixed error codes and recovery from a failing handler (`vaultproc/server.go`) |
| `qatlas-sysmin/internal/cli/run.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Hardening before the vault is opened (`vaultproc/run.go`) |
| `qatlas-sysmin/internal/notify/notify.go`, `http.go`, `smtp.go`, `event.go`, `credential.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Delivery over webhook, Slack, Telegram and SMTP with retries, redaction before cutting, cleaned texts, https-only addresses and encrypted SMTP login (`notify/notify.go`, `notify/http.go`, `notify/smtp.go`) |
| `qatlas-sysmin/internal/notify/notify_test.go`, `fake_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Delivery tests and local SMTP test server (`notify/http_test.go`, `notify/smtp_test.go`) |
| `qatlas-sysmin/internal/webhook/webhook.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Constant-time check of an HMAC-SHA256 webhook signature (`notify/verify.go`) |
| `qatlas-sysmin/internal/adopt/stacks.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Compose project labels, grouping by project and working directory and splitting of the config file list (`docker/group.go`) |
| `qatlas-sysmin/internal/hostchange/stackcheck.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Container use of a path through mount sources and the working directory, with a separator boundary (`docker/container.go`) |
| `qatlas-sysmin/internal/execute/check.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Container name without the leading slash and health "none" as no health check (`docker/container.go`) |
| `qatlas-connect/internal/vaultproc/client.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Asking again on not running after a replaced answer (`vaultproc/client.go`) |
| `qatlas-connect/internal/vaultproc/handover_unix_test.go` | Copyright 2026 castrowithcee | AGPL-3.0 | Handover test of a client queued at the old listener, with a gate at the accept loop (`vaultproc/handover_unix_test.go`) |

## Built-in TUI themes

The colour values and names of the built-in themes in `tui/themes_builtin_gen.go` come from the
[iTerm2-Color-Schemes](https://github.com/mbadolato/iTerm2-Color-Schemes) collection (MIT, Copyright (c) 2011
to Present Mark Badolato). Each scheme is licensed by its creators under the MIT licence; the licence text of
the collection and the credit and copyright notice of every scheme are in `tui/themes_builtin_licenses.txt`.

## Embedded SQLite driver

The `sqlite` package links the pure Go SQLite driver and the components it compiles in. Each keeps its own
license; the license texts ship with the respective module.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite) | Copyright (c) 2017 The Sqlite Authors | BSD-3-Clause | Go driver for `database/sql` |
| SQLite (translated into Go by the driver) | The authors of SQLite | Public domain | Database engine |
| sqlite-vec (part of the driver) | Copyright (c) 2024 Alex Garcia | MIT | Vector search extension compiled into the driver |
| [`modernc.org/libc`](https://pkg.go.dev/modernc.org/libc) | Copyright (c) 2017 The Libc Authors | BSD-3-Clause | C runtime for the translated engine; its `LICENSE-3RD-PARTY.md` lists further notices |
| [`modernc.org/mathutil`](https://pkg.go.dev/modernc.org/mathutil) | Copyright (c) 2014 The mathutil Authors | BSD-3-Clause | Integer and math helpers |
| [`modernc.org/memory`](https://pkg.go.dev/modernc.org/memory) | Copyright (c) 2017 The Memory Authors | BSD-3-Clause | Memory allocator |
| [`github.com/remyoudompheng/bigfft`](https://pkg.go.dev/github.com/remyoudompheng/bigfft) | Copyright (c) 2012 The Go Authors | BSD-3-Clause | Large integer multiplication |
| [`github.com/google/uuid`](https://pkg.go.dev/github.com/google/uuid) | Copyright (c) 2009,2014 Google Inc. | BSD-3-Clause | UUID generation |
| [`github.com/dustin/go-humanize`](https://pkg.go.dev/github.com/dustin/go-humanize) | Copyright (c) 2005-2008 Dustin Sallings | MIT | Size formatting |
| [`github.com/mattn/go-isatty`](https://pkg.go.dev/github.com/mattn/go-isatty) | Copyright (c) Yasuhiro MATSUMOTO | MIT | Terminal detection (macOS and Windows builds) |
| [`github.com/ncruces/go-strftime`](https://pkg.go.dev/github.com/ncruces/go-strftime) | Copyright (c) 2022 Nuno Cruces | MIT | Time formatting (macOS and Windows builds) |

## WebSocket

The `web` package links a WebSocket library. It keeps its own license; the license text ships with the module.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| [`github.com/coder/websocket`](https://pkg.go.dev/github.com/coder/websocket) | Copyright (c) 2025 Coder | ISC | WebSocket handshake and framing (RFC 6455) |

## Directory walk

The `projectpath` package links a parallel directory walker. It keeps its own license; the license text ships
with the module.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| [`github.com/charlievieth/fastwalk`](https://pkg.go.dev/github.com/charlievieth/fastwalk) | Copyright (c) 2022 Charlie Vieth | MIT | Parallel directory walk of a search |

## Syntax highlighting

The `highlight/code` package links the lexers of chroma and the regular expression engine they use. Only an
application that imports this package contains them. Each keeps its own license; the license texts ship with
the modules.

| Component | Copyright | License | Role |
| --- | --- | --- | --- |
| [`github.com/alecthomas/chroma/v2`](https://pkg.go.dev/github.com/alecthomas/chroma/v2) | Copyright (C) 2017 Alec Thomas | MIT | Lexers of the programming languages |
| [`github.com/dlclark/regexp2/v2`](https://pkg.go.dev/github.com/dlclark/regexp2/v2) | Copyright (c) Doug Clark | MIT | Regular expressions of the lexers |

## Icon set of the TUI

`tui/icons` embeds pictures made from SVG files of [Tabler Icons](https://github.com/tabler/tabler-icons) `v3.59.0`,
variant `filled`, Copyright (c) 2020-2026 Paweł Kuna, under the MIT License. The unchanged originals and the license
are in `tui/icons/svg`; the PNG files in `tui/icons/png` are scaled from them and reduced to their opacity. The
Nerd Font glyphs of the icons are code points of Nerd Fonts `v3.4.0` (`glyphnames.json`); no font data is included.

## Logos of services

`tui/logos` embeds pictures of 128 pixels made from SVG files of three collections. The unchanged originals and the
license of each collection are in `tui/logos/svg`. The PNG files in `tui/logos/png` are scaled from them. Infomaniak
is reduced to its opacity, so it takes the color of the text. Make is drawn in black and in white from its opacity.
Lexware and SeaTable are rendered from the SVG files unchanged in color.

| Collection | Version | Copyright | License |
| --- | --- | --- | --- |
| [Simple Icons](https://github.com/simple-icons/simple-icons) | `16.41.0` | Simple Icons contributors | CC0-1.0 |
| [Dashboard Icons](https://github.com/homarr-labs/dashboard-icons) | commit `a3b1928ca23eb004d33577c7473474aeb0d58bef` | Copyright (c) 2024 Bjorn Lammers, Meier Lukas, Thomas Camlong and Homarr Labs | Apache-2.0 |
| [selfh.st Icons](https://github.com/selfhst/icons) | commit `2d67cb84b54ff8282ff4914a0599b57a71c2009a` | none stated in the collection | CC BY 4.0 |

The Lexware logo is from selfh.st Icons, file `svg/lexware.svg`, available at https://github.com/selfhst/icons under
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). It was scaled to a PNG of 128 pixels, which is a change.
The collection comes without a warranty.

The names and logos are trademarks of their owners. The logos only name the service. They imply no connection with
the owners and no endorsement by them. The license of a collection does not include the trademark right, which is
checked for each logo. The result of the check, with the policy of the owner where the owner has published one:

| Logo | Source | License | Result of the trademark check |
| --- | --- | --- | --- |
| GitHub, dark form on a light ground and light form on a dark ground | Dashboard Icons, `github`, `github-light` | Apache-2.0 | [Logo policy](https://brand.github.com/foundations/logo) allows a permitted logo to show that a project integrates with GitHub, in black or white, unaltered, with no suggestion of being GitHub. |
| Telegram | Dashboard Icons, `telegram` | Apache-2.0 | [Telegram](https://telegram.org/tour/screenshots) allows its logos for illustrations and buttons, if people understand the use is not an official representation of Telegram. |
| Todoist | Dashboard Icons, `todoist` | Apache-2.0 | no published guideline found |
| n8n | Dashboard Icons, `n8n` | Apache-2.0 | no published guideline for third parties found; the [logo guidelines](https://guidelines.n8n.design/logo) cover the own use of the logo only |
| BookStack | Dashboard Icons, `bookstack` | Apache-2.0 | no published guideline found; [BookStack](https://www.bookstackapp.com/about/) is a registered trademark |
| Matomo | Dashboard Icons, `matomo` | Apache-2.0 | [Trademark policy](https://matomo.org/trademark/) allows the mark for software meant for use with Matomo, in its official colors and proportions, with no suggestion of approval, sponsoring or affiliation. |
| Infomaniak, one color | Simple Icons, `infomaniak` | CC0-1.0 | no published guideline found |
| Make, black on a light and white on a dark ground | Simple Icons, `make` | CC0-1.0 | [Brand guidelines](https://www.make.com/brand-guidelines.pdf) ask for black or white with the most contrast outside the own context, at least 96 pixels wide, with clear space, and not recolored or redrawn. The picture is the one of Simple Icons, not the file Make provides. |
| Lexware | selfh.st Icons, `lexware` | CC BY 4.0 | no brand guideline found; the [press page](https://www.lexware.de/presse/news-pressemitteilungen/pressematerialien) offers the logo for work and reporting about Lexware |
| SeaTable | Dashboard Icons, `seatable` | Apache-2.0 | no published guideline found |

The logos of AWS and Google Analytics are not included. The trademark guidelines of AWS allow third parties its name
in plain text only, and those of Google Analytics allow only the logos Google provides, in a minimum size and with a
link to the service.
