# ui_mihoyo_clone

This subproject replicates the UI from backup project `MiHoYoStarterGo/frontend`.

## Purpose

- Preserve and run the same Vue UI independently.
- Keep runtime dependencies in the project folder.
- Support standalone browser mode via mock Wails bridge.

## Local dependency policy

- Local Node runtime: `.local/tools/node`
- npm cache: `.local/npm/cache`
- npm global prefix: `.local/npm/global`
- Project deps: `subprojects/ui_mihoyo_clone/node_modules`

## Install dependencies

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\install-ui-mihoyo-clone-env.ps1 -CopySystemNode
```

## Run dev server

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\run-ui-mihoyo-clone.ps1 -Mode dev
```

Default dev URL:
- `http://127.0.0.1:5174`

## Build

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\run-ui-mihoyo-clone.ps1 -Mode build
```

## Notes

- In Wails host, generated bridge `wailsjs/go/main/App.js` calls backend directly.
- In standalone browser mode, this clone falls back to local mock data/events.
- Mock state persists in browser localStorage key `ui_mihoyo_clone_mock_state_v1`.
