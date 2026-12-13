# Changelog

All notable changes to this project are documented in this file.

## v0.11.4 - 2026-12-13

### Added
- **Optional space-efficient ZIP extraction via HatchZip** (`organize.smartUnzip`,
  Docker `ARIAFLOW_SMART_UNZIP`, default `false`). When enabled, `.zip` archives
  are extracted with [HatchZip](https://github.com/xevrion/hatchzip), which
  unpacks in place — consuming the source archive as it extracts — so the disk
  usage is close to the output size rather than output plus archive. Only ZIPs
  are affected; every other format keeps the built-in backends. A missing or
  failing HatchZip is reported as an extraction failure — it never silently
  falls back to ordinary extraction. The executable path can be overridden with
  `organize.hatchzipBin` (Docker `ARIAFLOW_HATCHZIP_BIN`, default `hatchzip`).
- **Docker:** the bot image now pins HatchZip **v0.1.14** (SHA-256 verified)
  and exposes the two env vars. Existing deployments are unaffected while smart
  unzip stays disabled.

## v0.11.3 - 2026-11-07

### Changed
- **Version is now baked into the source** (`internal/version`, default
  `v0.11.3`, bumped on each release). Docker builds report the correct
  version with **zero configuration** — the `VERSION` build-arg /
  `ARIAFLOW_VERSION` env is now an optional override instead of a
  requirement.
- `/start` version line can also append the short VCS commit when available
  (local/git builds).

## v0.11.2 - 2026-11-07

### Added
- **Bot version in the `/start` welcome message** — shows the build version
  (injected via `-ldflags "-X ariaflow/internal/version.Version=…"`),
  host uptime, storage free/total, and aria2 active/stopped counts. Docker
  builds accept `VERSION` build-arg (compose: `ARIAFLOW_VERSION`).

## v0.11.1 - 2026-11-07

### Added
- **Recovery for interrupted Telegram-forwarded downloads.** If the bot dies
  after the local Bot API server finished fetching a forwarded file but
  before it was staged/organized, startup recovery now finishes it: it
  matches leftover server temp files to the task by exact expected size
  (persisted at registration time) and a stable age of ≥2 minutes, then
  stages + organizes them. Partial or size-unknown downloads are never
  touched.

### Fixed
- **Blank line between GID and the system footer in yt-dlp live messages** —
  the CPU/DISK/RAM + DL/UL footer now sits one empty line below the task
  block, exactly like the aria2 task list.

## v0.11.0 - 2026-11-07

### Changed
- **Unified live download message structure.** Telegram-forwarded files and
  yt-dlp downloads now render the exact same progress frame as normal direct
  URLs in the aria2 task list:
  `Filename` → progress bar + percent → `Downloaded` → `Speed` → `ETA` →
  `GID`, followed by the CPU/DISK/RAM + DL/UL system line.
  - Telegram-forwarded files (local engine) use the frame in the "Downloading"
    view, including the system footer when no aria2 tasks are shown.
  - yt-dlp live messages now use the same frame (previously a free-form
    "⬇️ Downloading / bar / URL" block), rendered with Markdown like the
    aria2 list, with the source URL as the Filename and the task GID shown.
  - Processing stage shows the same envelope with a Status line.
- **System-info footer is cached for 5 s** (`cpu.Percent` samples for 1 s;
  recomputing every tick would stall progress updates).

## v0.10.0 - 2026-11-07

### Fixed
- **Magnet `.torrent` metadata files are now cleaned up reliably.** aria2
  writes `<infohash>.torrent` into the download folder
  (`--bt-save-metadata`); cleanup previously depended on the in-memory task
  record surviving, so after a restart the file lingered forever even with
  `keepTorrent=false`. Cleanup now falls back to aria2's own `infoHash`, and
  startup recovery sweeps orphaned `<infohash>.torrent` files for completed
  downloads.
- **Task store is now actually persisted** (`tasks.json`) — `persist()` was
  a no-op, so ownership, links and download history vanished on every
  restart. Tasks now survive restarts (atomic temp+rename writes).
- **`monitor` can no longer panic the bot** — `GetDiskPercent` dereferenced
  a nil `disk.Usage` result (e.g. USB/NAS mount hiccup) and
  `GetCpuPercent` indexed an empty slice; both now return 0 safely.
- **`TMAllowDownloads` map race fixed** — the torrent file-selection map was
  written from the Telegram handler and read from the `testTMStop`
  goroutine without a lock; Go maps are not concurrent-safe and could fatal
  with "concurrent map read and map write". Now mutex-guarded.
- **Websocket RPC write errors are surfaced** — a failed `WriteJSON` now
  triggers the reconnect loop instead of silently waiting out timeouts.
- **Removed dead `tool/controller` code** — legacy `CopyFiles`/`RemoveFiles`
  (panic-on-error, weak path guard) were referenced by nothing.
- **`runOrganizeDual` deletes its "Download completed" messages when
  organizing is disabled** instead of leaving them in the chat.
- **Vet-clean RPC client** — `Call` value receivers containing `sync.Once`
  flagged `copylocks`; switched to pointer receivers.

## v0.9.0 - 2026-11-07

### Fixed
- **Bot no longer crashes on transient aria2 RPC timeouts** — the 5-second
  live progress poll used to `panic` on any RPC error (e.g. aria2 busy
  finalising a large file on a slow disk), killing the whole bot. RPC/data
  errors are now logged and the view degrades gracefully instead.
- **Crash-recovery now covers all completed downloads, not just archives** —
  if the bot dies after a download completes but before the organize pipeline
  moves it, the startup recovery re-runs the media pipeline for every
  completed aria2 task whose files are still in the download folder (torrent
  folders included), with a 7-day recency guard so old intentional leftovers
  are never touched.
- **BitTorrent completion now triggers the organize pipeline** — previously
  only `onDownloadComplete` did, so a torrent that finished and stopped
  seeding (e.g. `seed-time=0`) would silently stay in the download folder.
- **Deduplicated organize runs** — `onDownloadComplete`/`onBtDownloadComplete`
  and startup recovery can no longer process the same download twice.
- **Release-group folder naming follows the media pipeline** — movie release
  directories with site/group prefixes (`www.Site.org - Title ...`) now land
  in `Movies/Title (Year)/Title (Year).ext` derived from the video file,
  instead of polluting the folder name with the prefix.
- **Log rendering of fatal errors fixed** — `%w` is not supported by zap;
  panics now log a readable message instead of `%!w(....)`.
- **Torrent upload failures are non-fatal** — a failed fetch of an uploaded
  `.torrent` file logs and skips instead of killing the process.

## v0.8.0 - 2026-11-04

### Added
- **Jellyfin/Plex library refresh** — after organizing a download into a
  media-library category (`movies`/`series`/`anime`/`music`), the bot can now
  optionally trigger an on-demand rescan on Jellyfin and/or Plex so the new
  content appears immediately instead of waiting for the periodic scan. Both
  targets run concurrently with a short timeout; the outcome (success or
  failure) is shown on the final "All done!" summary. Configure via
  `organize.refreshJellyfin`/`jellyfinUrl`/`jellyfinApiKey` and
  `organize.refreshPlex`/`plexUrl`/`plexToken` (env: `REFRESH_JELLYFIN`,
  `JELLYFIN_*`, `REFRESH_PLEX`, `PLEX_*`).

## v0.7.0 - 2026-11-03

### Added
- **Docker Compose deployment** — now the recommended path. A
  `docker-compose.yml` plus `docker/` stack runs the bot, an `aria2c`
  daemon, and an optional local Bot API server as containers sharing one
  media volume; no manual binary or dependency installation.
- **Project renamed to AriaFlow**: the Go module, binary, and release
  artifacts are now `ariaflow` (`ariaflow-linux-amd64` / `-arm64`), and the
  GitHub repository moved to `spaulll/AriaFlow`.
- Docker image bundles the full runtime toolset, including `unrar` (non-free)
  alongside yt-dlp, ffmpeg/ffprobe, 7z and unzip.

### Changed
- README restructured to lead with the Docker quick start; the prebuilt-binary
  path is documented as the alternative.
- Containerized build no longer silently drops `unrar` (non-free repo enabled).

## v0.6.1 - 2026-10-07

### Fixed
- Percent-encoded filenames (e.g. `%20` for spaces) are URL-decoded before
  media routing: previously the trailing `20` of an encoded space could glue
  to the `x264`/`x265` codec tag, faking an episode marker and mis-sorting a
  movie into `Series/.../Season 20`. Codec tags never count as episode
  markers now, and cleaned movie names carry no percent-escapes.

## v0.6.0 - 2026-10-03

### Added
- **Disk guard**: links whose size is known via HEAD are refused up front
  with `⚠️ Not enough disk space` when they provably don't fit the download
  filesystem. Unknown sizes (magnets, torrents) always allowed.
- **Orphan sweeper**: startup + hourly scan of the download folder deletes
  stale `*.aria2` debris and their partials (no referencing task, older than
  30 min). Directories, lone data files, and anything live are never touched.
- **Duplicate guard**: warns before re-downloading — same link already active,
  or normalized show+season / episode / movie already in the library — with
  override buttons (never blocks: quality upgrades are legit). Opaque links
  (e.g. googleusercontent) are re-checked once the real filename arrives;
  on a hit the download pauses and asks to keep or stop+delete.

## v0.5.3 - 2026-10-02

### Fixed
- "Download started/paused/error" notices no longer show the opaque URL
  basename for links like googleusercontent (at that point headers may not
  have arrived, so the real filename is unknowable): they are plain one-line
  notices again. The live progress view right after still shows the real
  filename, and stop notices keep the real name snapshotted at remove time.

## v0.5.2 - 2026-10-02

### Fixed
- `.aria2` control files sometimes survived task removal: aria2 can flush
  its control file after `forceRemove` returns, winning the race against the
  immediate delete. Removal now logs the outcome and re-sweeps lingering
  `.aria2` files once after 5s (skipped when the main target exists again,
  e.g. the same link was re-added).
- Stop notices for links with opaque URL basenames (e.g. googleusercontent)
  now show aria2's real filename (Content-Disposition aware, same as the
  remove picker): the filename is snapshotted at remove-press time, when RPC
  is safe, instead of relying on the URL.

## v0.5.1 - 2026-10-02

### Fixed
- **Slow responses after v0.5.0 (~30s gaps)**: v0.5.0 resolved display names
  with a synchronous aria2 RPC inside notifier callbacks, which run on the
  websocket recv loop — a self-deadlock that only cleared on the 30s RPC
  timeout, stalling every other response. Names are now recorded at task
  add-time (URL basename / magnet `dn=`), so notifiers never block on RPC.
- **Remove-task leftovers**: the same deadlock starved `ForceRemove`'s
  pre-removal path lookup, so partial files and `.aria2` control files were
  never deleted. Removal now logs resolved targets and failures.
- "Download started/stopped" notices show the short task name instead of the
  full link or raw event formatting.

## v0.5.0 - 2026-10-02

### Added
- Clean movie folder/file names to `Title (Year)` form.
- Strip edition tags (IMAX, director's cut, etc.) from movie names.
- Final summaries show total download-to-done time (download + extract +
  organize), not just the organize step.

### Fixed
- Series/anime archives are now deleted after successful extract + organize
  instead of piling up 8-9 GB duplicates in `archives/`. Other categories
  still respect `organize.deleteArchive`.
- **❌ Remove task** now deletes the partial files and `.aria2` control files
  from the download folder and clears the aria2 stopped entry. The task
  record is forgotten so it no longer lingers.
- "Download stopped" notice no longer shows raw
  `Download stopped!%!(EXTRA []rpc.Event=...)` formatting — it shows the
  plain message plus the task name.
- Library directories are created group-writable so companions like Jellyfin
  can write NFOs/artwork next to bot-managed files.

## v0.4.0 - 2026-09-14

### Added
- **Forward/send Telegram files** to the bot (documents, video, audio, GIF,
  voice notes, video notes, photos). They ride the exact same pipeline as
  links: owner + admin progress, then automatic organizing by file type.
- **Local Bot API server integration** — `output.telegram.api-id`,
  `api-hash`, `api-base`, `api-dir`, a portable `run-tg-api.sh` launcher and
  a `tg-bot-api.service` unit. This raises the forwarded-file limit from
  Telegram's **20 MB** bot cap to **2 GB**.
- **Real byte-level progress** for forwarded-file fetches (percent, speed,
  ETA), read from the API server's temp store. Attribution is strict — a
  fetch only shows numbers when exactly one file is growing — so concurrent
  downloads never display each other's bytes (worst case: an honest spinner).
- **One-shot setup script** `setup.sh` with an interactive mode (`-i`):
  installs dependencies, writes `config.json`, creates folders, installs and
  enables systemd units, and can build/install the Bot API server. The local
  API server is **off by default** and enabled via a `[N/y]` prompt.

### Changed
- Progress views now refresh every **5 seconds** (was every second).
- **❌ Remove task** lists only *active* (removable) tasks; finished downloads
  remain in **✅ Finished/Stopped** history.
- Telegram API errors (including rate-limit `429`) are **non-fatal** — the bot
  backs off using the server's retry hint instead of exiting.
- Downloaded copies of forwarded files are removed from the API server cache
  after staging, so large files no longer occupy disk twice.
- `output.telegram.user-id` must be a single numeric id (enforced at startup).

### Fixed
- Forwarded files showed a stuck `0 %` bar, or no progress at all.
- `getFile` blocks until the local server finishes downloading a file; the
  call now runs in the background so live progress can drive the bar.
- Bot could crash with `429 Too Many Requests` during heavy progress updates.
- Duplicate/parallel live progress messages for a single download.
- Markdown escaping: usernames containing `_` and filenames inside code spans
  are handled correctly (no more rejected messages).
- Stale temp copies left behind by interrupted fetches.
- Stored admin roles from older configs are demoted to approved at startup, so
  the **👥 Users** list shows everyone and revoke works.

### Removed
- **All prebuilt targets except `linux/amd64` and `linux/arm64`.**
  Dropped: `linux/armv7`, `linux/386`, `windows/amd64`, `darwin/amd64`,
  `darwin/arm64`.
  **Why:** this bot is built for Linux servers and NAS boxes — it drives
  `aria2` over RPC, runs under `systemd`, and (for files over 20 MB) runs the
  Linux `tdlib` Bot API server alongside it. The other targets were compiled
  by CI but never supported or tested, so shipping them was misleading. CI now
  builds only the two targets the project actually targets. (`windows/arm64`
  was already impossible: the vendored `go-ole` via `gopsutil` supports only
  `windows/386` and `windows/amd64`.)

## v0.3.0 - 2026-09-14

### Added
- Live download/organize progress is mirrored to both the task owner and the
  admin (previously admin-only)
- Torrent/magnet file picker is shown to the owner plus all admins
- Admin **👥 Users** button: lists approved users with a per-user Remove
  button that revokes access (re-request via `/start` still works)
- Personal live view: the **⬇️ Downloading** button shows regular users only
  their own tasks, admins see everything
- Pause-all / resume-all for regular users now affects only their own tasks

### Fixed
- Users adding a link saw no feedback at all (every reply went to the admin
  chat); start/pause/error notices now reach the task owner too
- Crash-safe in-flight message tracking now supports multiple chats
- Uploaded `.torrent` files use per-user temp files and record ownership, so
  concurrent uploads no longer clash

## v0.2.1 - 2026-09-04

### Removed
- **Delete files from the download folder** button
- **Move files in the download folder** button (and all unused file-control plumbing)

### Changed
- Releases now include this changelog

## v0.2.0 - 2026-09-04

### Added
- Torrent releases are grouped into a dedicated folder inside their category
  (`Movies/Title (Year)/` for movies, existing series/anime layout for shows)
- `.torrent` files sent to the bot are stored in a dedicated torrents folder
- `organize.torrents` config key (default `<downloadFolder>/torrents`)
- `organize.keepTorrent` config key: keep (default) or delete the `.torrent`
  file after its content is organized
- Sidecar files (subtitles, `.nfo`, artwork, release notes) now follow their
  video instead of being sorted away
- Release-file support: no-year names produce `Title` folders

### Fixed
- Torrent file-picker no longer crashes on single-file torrents, empty
  metadata or stale buttons
- Magnet metadata pseudo-downloads no longer spam "Download completed" +
  "Organize failed" messages
- Torrent picker auto-pause no longer sends a "paused" notification
- `.torrent` files generated by magnet links no longer linger in the download
  folder root
- Per-user task tracking works for magnet / .torrent-URL spawned downloads

## v0.1.1

- Initial tagged release of the English-only remod
- Aria2 control, media organization, archive extraction, yt-dlp support,
  multi-user admin approval, history with timestamps
