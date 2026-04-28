# img_store Restoration Design Document

**Date:** 2026-04-28
**Topic:** Restoration of deleted image storage service source code.
**Status:** Approved by User

## 1. Overview
High-performance image storage service built with Go and BadgerDB. Designed for low-latency writes via asynchronous queuing and efficient retrieval of Base64 encoded images.

## 2. Technical Stack
- **Language:** Go 1.23+
- **Web Framework:** Gin
- **Database:** BadgerDB v3
- **Logging:** Standard log or Zerolog (implied by binary analysis)
- **Dependency Management:** Go Modules

## 3. Architecture & Data Flow

### 3.1 Components
- **HTTP Server (Gin):** Handles API requests.
- **Task Queue (Channel):** Buffered channel for asynchronous write operations.
- **Storage Engine (BadgerDB):** Persistent Key-Value store.
- **Worker Pool:** Background goroutines that consume tasks from the channel and write to BadgerDB.

### 3.2 Data Flow (Upload)
1. Request arrives at `/upload`.
2. Body parsed into `Image` struct.
3. Task created and pushed to `UploadQueue`.
4. API immediately returns `{"status": "queued"}`.
5. Background Worker picks up task and executes `db.Update(...)`.

## 4. API Specification

### 4.1 POST `/upload`
- **Body:** `{"name": "string", "base64": "string", "project": "string"}`
- **Response:** `{"status": "queued"}`

### 4.2 POST `/upload/batch`
- **Body:** `{"images": [{"name": "string", "base64": "string", "project": "string"}]}`
- **Response:** `{"status": "ok", "queued_count": N}`

### 4.3 GET `/image/:name`
- **Response:** Raw Base64 string (text/plain) or 404.

### 4.4 POST `/delete`
- **Body:** `{"names": ["string"], "projects": ["string"]}`
- **Behavior:**
    - Deletes specific image keys.
    - If `projects` provided, scans `idx:{project}:*` and deletes all referenced images and the index entries.

## 5. Storage Schema (BadgerDB)

| Key Prefix | Value | Description |
|---|---|---|
| `img:{name}` | `base64_string` | Actual image data. |
| `idx:{project}:{name}` | `[]byte{1}` | Project-to-image index for bulk deletion. |
| `meta:{name}` | `project_id` | Back-reference from image to project. |

## 6. Implementation Plan Highlights
- Implement `Storage` wrapper with `BadgerDB` and a background `Worker`.
- Configure `Gin` with appropriate middleware (Logger, Recovery).
- Ensure Graceful Shutdown (close DB, wait for queue to drain).
- Add support for environment variables like `DB_PATH`, `PORT`, `MAX_MEMORY_MB`.

## 7. Testing Strategy
- Unit tests for storage operations.
- Integration tests using a temporary Badger directory.
- Verify against the provided Python client.
