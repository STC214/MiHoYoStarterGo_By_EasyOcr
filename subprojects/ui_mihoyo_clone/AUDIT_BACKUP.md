# Backup Audit Report (MiHoYoStarterGo)

Scope:
- Target backup project: `MiHoYoStarterGo`
- Focus: UI (`frontend`) with quick backend buildability checks
- Audit date: 2026-02-26

## Findings

1. `HIGH` Backend build is blocked by missing embedded frontend artifacts.
- Evidence: `MiHoYoStarterGo/main.go:16` embeds `all:frontend/dist`.
- Result: `go build ./...` and `go test ./...` fail when `frontend/dist` does not exist.
- Impact: CI/build cannot pass from clean checkout unless frontend build is pre-run.

2. `MEDIUM` UI async flows lack centralized error handling; runtime failures can surface as unhandled promise rejections.
- Evidence: multiple direct `await` calls without `try/catch`, e.g. `MiHoYoStarterGo/frontend/src/App.vue:157`, `MiHoYoStarterGo/frontend/src/App.vue:220`, `MiHoYoStarterGo/frontend/src/App.vue:263`, `MiHoYoStarterGo/frontend/src/App.vue:374`.
- Impact: backend bridge exceptions may leave modal/status state inconsistent and produce silent UI failures.

3. `MEDIUM` Event listeners are registered but never unsubscribed.
- Evidence: `EventsOn(...)` registrations in `MiHoYoStarterGo/frontend/src/App.vue:161`, `MiHoYoStarterGo/frontend/src/App.vue:165`, `MiHoYoStarterGo/frontend/src/App.vue:172`.
- Impact: in remount/HMR scenarios, duplicated handlers can cause repeated status updates and duplicated side effects.

4. `MEDIUM` Clipboard write path has no rejection handling.
- Evidence: `navigator.clipboard.writeText(text)` in `MiHoYoStarterGo/frontend/src/App.vue:434`.
- Impact: denied clipboard permission throws unhandled promise rejection and gives no UX feedback.

5. `LOW` Child component mutates parent object prop directly.
- Evidence: `props.newAcc[key] = value` in `MiHoYoStarterGo/frontend/src/components/Modals.vue:232`.
- Impact: tight coupling and reduced maintainability; refactor risk when introducing strict prop constraints.

6. `LOW` Source encoding corruption (mojibake) exists in comments/strings.
- Evidence: garbled comments and title text in `MiHoYoStarterGo/main.go:4`, `MiHoYoStarterGo/main.go:38`; garbled comments in `MiHoYoStarterGo/frontend/src/style.css:1`.
- Impact: readability and potential UI text integrity issues across environments.

## Quick checks run

- `go build ./...` in `MiHoYoStarterGo`: failed (`frontend/dist` missing)
- `go test ./...` in `MiHoYoStarterGo`: failed for same reason

## UI replication project created

- New subproject: `subprojects/ui_mihoyo_clone`
- Includes standalone mock bridge/runtime so UI can run without Wails backend.
- Local dependency scripts:
  - `scripts/install-ui-mihoyo-clone-env.ps1`
  - `scripts/run-ui-mihoyo-clone.ps1`
