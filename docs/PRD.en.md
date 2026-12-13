# 2fa-desktop PRD

> Version v1.0 · 2026-12-13 · Status: approved, pending implementation
>
> Audience: implementers and future maintainers. Chinese version: [PRD.md](./PRD.md).

---

## 1. One-liner

A local-first desktop 2FA authenticator: scan once, live in the tray, grab codes in one keystroke. Secrets are encrypted with your master password and never leave the machine.

## 2. Background and goals

### 2.1 The problem

Existing 2FA options each have a compromise: phone apps need camera permission and live apart from your desktop; browser extensions are limited by the browser trust model; CLI tools have no GUI and cannot show every code at a glance.

### 2.2 Target users

Developers and power users — people already on TOTP who want a **desktop-resident, zero-config client that shows every code at once**.

### 2.3 Goals

| # | Goal | Measured by |
|---|---|---|
| G1 | Add an account in ≤ 10 s | Scan → stored → visible, with no manual secret entry |
| G2 | Fetch a code in ≤ 1 keystroke | Global shortcut → pick → already copied |
| G3 | Zero secret leakage | The master password never leaves the process; secrets never reach the frontend JS heap or the IPC payloads |
| G4 | Zero network dependency | No outbound traffic except an explicit user-triggered update check |
| G5 | Single-file distribution | One Windows exe plus an installer, under 20 MB |

### 2.4 Non-goals (explicitly out of scope)

- ❌ Cloud sync, accounts, multi-device roaming
- ❌ Browser extension, desktop autofill
- ❌ Passkey / WebAuthn (a different threat model; separate project)
- ❌ Full HOTP support (see §5.4 for how it is handled)
- ❌ macOS / Linux packaging (architecture is reserved; first release targets Windows only)

## 3. Tech choices and rationale

| Layer | Choice | Why |
|---|---|---|
| Framework | **Wails 3.1** | A Go backend reuses the crypto code directly; tray, global shortcuts, single instance and updater are all built in; a Vue template ships with it |
| Language | Go 1.27 | The standard library already ships `crypto/mlkem` and `crypto/mldsa`, reserving a path for the post-quantum work in §8 |
| Frontend | Vue 3 + TypeScript | Mature component ecosystem; only `vue` and `pinia`, no UI component library, to keep the dependency tree small |
| Storage | SQLite (`modernc.org/sqlite`, pure Go) | No cgo, so cross-compilation and CI stay simple |
| QR decoding | `makiuchi-d/gozxing` | A pure-Go ZXing port with no cgo or system dependencies |
| OTP parsing | `pquerna/otp` | Parses `otpauth://` URIs, supports TOTP and HOTP, ships standard test vectors |
| Keyring | `zalando/go-keyring` | Cross-platform system keyring: Windows DPAPI, macOS Keychain, Linux Secret Service |

> Rejected: Electron (bundle size and memory), Tauri (Rust barrier, no direct Go reuse), MyGo (1.0 not final, unstable API, weaker long-term ecosystem and career value).

## 4. Architecture

```
2fa-desktop/
├── main.go                 # Wails entry point: wires app + services
├── app.go                  # Lifecycle, window, tray, global shortcuts
├── internal/
│   ├── core/               # Pure logic, zero framework deps, unit-testable
│   │   ├── crypto.go       # Argon2id / AES-256-GCM / HKDF / constant-time compare
│   │   ├── store.go        # SQLite keychain: schema and migrations
│   │   ├── vault.go        # Unlock, keyring cache, lock
│   │   ├── otp.go          # TOTP computation and otpauth:// parsing
│   │   ├── qrcode.go       # QR decoding
│   │   └── backup.go       # Encrypted backup export/import
│   ├── service/            # Wails bindings: the API exposed to the frontend
│   │   ├── vault_service.go
│   │   ├── entry_service.go
│   │   └── backup_service.go
│   └── platform/           # Platform glue: tray, shortcuts, lock-screen events
├── frontend/               # Vue 3 + TS
└── docs/PRD.md
```

### 4.1 Layering rules

- `internal/core` **imports no Wails types**, only the standard library and pure-Go libraries. All security logic lives here and is independently unit-testable.
- `internal/service` is the single place that exposes core capabilities to the frontend. **No method ever carries a plaintext secret** in its parameters or return values (see §6.2).
- `internal/platform` isolates platform differences; the core layer stays unaware of them.

## 5. Functional requirements

### 5.1 Account management

| ID | Requirement | Priority |
|---|---|---|
| F1.1 | Scan to add: screen region capture, drag-and-drop image, or file picker → detect the QR automatically | P0 |
| F1.2 | Add manually by pasting an `otpauth://` URI | P0 |
| F1.3 | Bulk import: paste many URIs (newline separated) or pick a standard JSON export file | P0 |
| F1.4 | List view: name, account, current code, circular remaining-time indicator | P0 |
| F1.5 | Search: filter instantly by name, account or issuer | P0 |
| F1.6 | Tags: free-form tags per account, used for grouping | P1 |
| F1.7 | Edit, delete and rename accounts | P0 |
| F1.8 | Click to copy; clipboard auto-cleared after 30 s if unchanged | P0 |

### 5.2 Residency and shortcuts

| ID | Requirement | Priority |
|---|---|---|
| F2.1 | Tray icon always present; right-click menu: show window, lock, quit | P0 |
| F2.2 | Global shortcut (default `Ctrl+Shift+2`) opens a topmost quick-pick panel | P0 |
| F2.3 | Shortcut to copy the most recently used code (configurable as `Ctrl+Shift+C`) | P1 |
| F2.4 | Single instance: a second launch focuses the existing window instead of spawning a process | P0 |
| F2.5 | Closing the window hides it to the tray; quitting happens from the tray menu | P0 |

### 5.3 Security

| ID | Requirement | Priority |
|---|---|---|
| F3.1 | First run sets a master password (≥ 8 chars); Argon2id derives the KEK | P0 |
| F3.2 | Hybrid master-password + keyring: the keyring caches an unlock token so no password is needed for N days | P0 |
| F3.3 | Lock: manual lock or a system lock-screen event → hide all codes, wipe secrets from memory, clear the clipboard | P0 |
| F3.4 | Auto-lock after N idle minutes (default 10, configurable) | P1 |
| F3.5 | Encrypted backup export: the whole vault encrypted with a passphrase into `.2fabak`, importable again | P0 |
| F3.6 | Zero network traffic, except a user-initiated update check | P0 |
| F3.7 | Secrets never reach the frontend: the frontend only receives `name/account/code/remain/tags` | P0 |

### 5.4 How HOTP is handled

TOTP is the core of this release. HOTP (counter-based) URIs keep their `counter` field intact through export/import, but **the UI offers no way to advance the counter** — very few real services still use HOTP. When an HOTP URI is encountered, the app explains that counter-based accounts are not yet supported for display.

### 5.5 Import and export formats

- **Export**: `.2fabak` = header `2FABAK1` + salt + Argon2id(passphrase)-derived key + AES-256-GCM encrypted JSON. The JSON holds the account array including secrets.
- **Import**: accepts `.2fabak` (password required) and newline-separated `otpauth://` text. Standard JSON exports (Google Authenticator and friends) are P1.

## 6. Security design

### 6.1 Key hierarchy

```
master password ──Argon2id(64B)──> master
                                 ├─ [0:32] verifier   stored in db (verify only)
                                 └─ [32:64] seed ──HKDF──> KEK (never stored)

KEK ──AES-256-GCM──> wrapped DEK        stored in db
DEK ──AES-256-GCM──> every secret        the actual data protection
```

Key points:

- **Verifier and KEK are separated**: leaking the db file does not leak the key. Argon2id output is a PRF, so persisting only one half cannot be reversed into the other.
- **Nonces must be random**: every ciphertext gets its own random 12-byte nonce. Reusing a nonce under GCM is catastrophic.
- **AAD binds purpose**: master key, session token and secret use different AAD values, so a ciphertext cannot be moved between roles.

### 6.2 IPC boundary

- The frontend **never receives a secret**. The DTO returned by `EntryService` holds only `id / name / account / issuer / code / remain / tags / type`.
- `code` is the current 6-digit code, invalid after 30 s; the frontend persists nothing.
- The frontend calls `CopyCode(id)`, never `GetSecret(id)` — the copy happens in Go.

### 6.3 Memory hygiene

- After unlocking, secrets live in memory only; nothing plaintext is written to disk caches.
- On lock or quit: wipe the DEK, wipe the in-memory secret slices, clear the clipboard, hide the window.

### 6.4 Dependency security

- Keep the dependency tree short; no UI component library.
- Commit `go.sum`; run `govulncheck` in CI.
- Policy: a disclosed vulnerability is fixed before the next release.

## 7. Non-functional requirements

| Category | Requirement |
|---|---|
| Performance | Cold start to interactive under 1.5 s; code refresh stays smooth with 100 accounts |
| Memory | Resident (tray + hidden window) under 150 MB |
| Size | Windows installer under 20 MB, single exe under 15 MB |
| Usability | The global shortcut works from any application; clicking the tray never flashes a window |
| Accessibility | Keyboard reachable; follows the system dark mode; codes in a monospace font |
| i18n | Simplified Chinese and English copy for this release (i18n scaffolding reserved) |

## 8. Roadmap (not in this release)

- **R1 Post-quantum update signatures**: sign update artifacts with Go 1.27's standard-library `crypto/mldsa`, in parallel with Ed25519, so a break of one algorithm does not stop updates. Rationale: the update public key is baked into the binary and cannot be rotated without shipping an update, so it has to survive the quantum timeline.
- **R2 Multi-device key migration**: use `crypto/mlkem` for device-to-device key agreement instead of passing a passphrase around.
- **R3 Passkey / WebAuthn**.
- **R4 macOS / Linux packaging**.

## 9. Definition of done

1. `go build ./...` and `go vet ./...` pass; `vue-tsc --noEmit` passes in `frontend`.
2. Unit tests for `internal/core` all pass, covering:
   - Argon2id derivation and verification (correct password accepted, wrong password rejected)
   - AES-GCM round trip; **encrypting the same plaintext twice yields different ciphertexts** (nonce randomness regression test)
   - A tampered GCM ciphertext fails to decrypt without panicking
   - `otpauth://` parsing (standard cases plus invalid input)
   - TOTP computation matching the RFC 6238 official test vectors
   - QR decoding (given a PNG, expect the URI)
   - Backup export → import round trip
3. Smoke test: set a master password → scan an account → tray resident → shortcut opens the panel → copy a code → clipboard clears after 30 s → codes invisible after locking.
4. One command produces a Windows installer.

## 10. Risks and mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| The Wails 3.1 ecosystem is still evolving | Upgrades may break APIs | Pin `v3.1.0`; the core layer does not depend on the framework, so migration stays cheap |
| Linux WebView differences | Inconsistent rendering across platforms | First release is Windows only; macOS and Linux wait for R4 |
| Forgetting the master password | Data cannot be recovered | State clearly that it is unrecoverable; offer encrypted backup export; encourage regular backups |
| Dependency supply-chain poisoning | Compromised build | Minimal dependency tree, `go.sum` verification, `govulncheck` in CI |
| Keyring unavailable (no DBus, etc.) | Cannot unlock without a password | Fall back to asking for the master password each launch; no feature breaks |
