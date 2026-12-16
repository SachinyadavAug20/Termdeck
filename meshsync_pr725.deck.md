---
format: 0.1
title: MeshSync PR #725
author: Sachin Yadav
theme: tokyo-night
align: left
---

# MeshSync PR #725

**Guard nil `Log`, `Config`, and `MeshsyncConfig` in watch-list handling**

- Fixes **#724** (`meshery/meshsync#725`)
- **5 files changed** (`+109 / -33`)
- Zero breaking changes for valid CR watch-list flows

---

# Problem: 3 Nil Gaps in `watchlist.go`

- **Nil `h.Log`** — Direct `h.Log.Debug/Warnf/Info/Error` calls panic when logger is `nil`
- **Typed-nil CR** — `event.Object.(*unstructured.Unstructured)` returns `ok == true` for typed `nil`, falling through to `reloadWatchList(nil)`
- **Nil `newCfg` / `h.Config`** — `applyWatchList` dereferences both without guards; `reloadWatchList` also double-wraps errors in `ErrSetObject`

---

# Fix 1 & 2: Nil-Safe Logs + Typed-Nil Guard

- Added `Handler.logInfo(...)` in `meshsync/logstream.go`
- Routed all watch-list logs through `logDebugf` / `logWarnf` / `logInfo` / `logError`
- Split out explicit `cr == nil` guard in `handleMeshsyncCREvent`

```diff
  cr, ok := event.Object.(*unstructured.Unstructured)
  if !ok {
-     h.Log.Debugf("unexpected object type %T, skipping", event.Object)
+     h.logDebugf("unexpected object type %T, skipping", event.Object)
+     return nil
+ }
+ if cr == nil {
+     h.logDebugf("nil MeshSync CR object, skipping")
      return nil
  }
- h.Log.Info("MeshSync watch-list changed; resyncing informers")
+ h.logInfo("MeshSync watch-list changed; resyncing informers")

```

---

# Fix 3: Config Guards & Error Code `1032`

:::columns

### Changes

* Added `ErrNilWatchListConfig` (`1032`) in `meshsync/error.go`
* Bumped `next_error_code` → `1033` in `helpers/component_info.json`
* Guarded `newCfg == nil` and `h.Config == nil`
* Extracted `buildWatchListResourcesLocked` for lint complexity
* Removed duplicate `ErrSetObject` wrap in `reloadWatchList`
:::col

```go
func (h *Handler) applyWatchList(
    newCfg *config.MeshsyncConfig,
) (bool, error) {
    if newCfg == nil {
        return false, ErrReloadWatchList(
            ErrNilWatchListConfig(),
        )
    }
    h.configMu.Lock()
    defer h.configMu.Unlock()

    if h.Config == nil {
        return false, ErrSetObject(ErrNilConfig())
    }
    res := h.buildWatchListResourcesLocked(newCfg)
    if err := h.Config.SetObject(
        config.ResourcesKey, res,
    ); err != nil {
        return false, ErrSetObject(err)
    }
    h.BlackList = newCfg.BlackList
    h.watchList = newCfg
    return true, nil
}

```

:::

---

# Verification

Added 2 regression tests in `meshsync/watchlist_test.go`:

* **`TestHandleMeshsyncCREventNilLogDoesNotPanic`** — Runs Deleted, `*metav1.Status`, typed-nil CR, invalid CR, unchanged CR, and valid update with `h.Log = nil`
* **`TestApplyWatchListNilGuardsReturnErrorsWithoutPanic`** — Asserts `ErrReloadWatchListCode` (`1021`) for nil `newCfg` and `ErrSetObjectCode` (`1023`) for nil `h.Config`
* [x] `golangci-lint run ./meshsync/...` — 0 issues
* [x] `go test -race ./meshsync/...` — PASS (`25.6s`)
* [x] `github.com/meshery/meshsync/pull/725` — Ready for review
