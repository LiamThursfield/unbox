<div align="center">
  <h1 style="border-bottom: none; text-decoration: none; display: inline-block; margin-right: 8px; margin-bottom: 10px; line-height: 1.2;">unbox</h1><img src="./logo.png" alt="unbox logo" width="auto" height=30px" style="vertical-align: super; position: relative; top: -0.25em;">

### Display your Rekordbox, Serato, Traktor, VirtualDJ, Mixxx, DJUCED, Denon, and djay Pro tracks to your viewers on Twitch

</div>
<p align="center">
  <img  src="preview.png" width="75%" height="75%" />
</p>

## **Overview**

Unbox is a lightweight Go-based poller that runs in the background, monitoring your DJ software. Unbox aims to be efficient and smaller than many alternatives: while typical Electron-based DJ tracking tools reach 300MB, Unbox is ~20MB. This poller exposes a WebSocket API, allowing you to connect your own custom frontend or integrate with other tools. The TUI (Terminal User Interface) application helps you configure and start this poller. For the easiest integration with your streaming setup, we have a set of [Premium Overlays](#premium-overlays).

## **Our Supporters**

<p align="center">
  <a href="https://www.twitch.tv/djaramistv"> <img src="https://static-cdn.jtvnw.net/jtv_user_pictures/93f54a41-ec11-459a-885f-bb5ce4550aa9-profile_image-300x300.png" width="80" height="80" /></a>
  <a href="https://www.twitch.tv/reorderdj"> <img src="https://static-cdn.jtvnw.net/jtv_user_pictures/7716d257-49e5-41ec-8404-2a4883507b2a-profile_image-70x70.png" width="80" height="80" /></a>
  <a href="https://www.twitch.tv/hybrid_blak/"> <img src="https://static-cdn.jtvnw.net/jtv_user_pictures/5596fc47-d7aa-4082-ae88-b4cc07ceb032-profile_image-300x300.png" width="80" height="80" /></a>
  <a href="https://www.twitch.tv/djrexy"> <img src="https://static-cdn.jtvnw.net/jtv_user_pictures/djrexy-profile_image-de773f4e44dcdeca-70x70.jpeg" width="80" height="80" /></a>
  <a href="https://www.twitch.tv/eddieselnyc"> <img src="https://static-cdn.jtvnw.net/jtv_user_pictures/4a8de8cf-13c7-4c41-880f-25bac2620470-profile_image-70x70.png" width="80" height="80" /></a>
</p>

## **Setup**

Unbox is designed to be simple to use while providing the most accurate track metadata software. Download the app, unzip, launch, pick your mode, and copy the URLs into OBS. If you encounter any issues, please create an issue here, and we'll respond ASAP.

1. **Download and install the Unbox lightweight app** (around 20MB). Here's the [Mac version](https://github.com/erikrichardlarson/unbox/releases/download/12/Unbox.zip) and the [Windows version](https://github.com/erikrichardlarson/unbox/releases/download/12/unbox.exe.zip) and the [Linux verion](https://github.com/erikrichardlarson/unbox/releases/download/12/unbox-linux.zip).

2. **Launch the app**. You'll be greeted with a Terminal User Interface (TUI).

3. **Select Your DJ Software Mode**:
    *   Use the **Up/Down arrow keys** (or `k`/`j`) to navigate the list of supported DJ software.
    *   Press **Enter** or **Spacebar** to select your desired mode and start monitoring.
    *   If you select **Serato** and haven't set your Serato User ID, you'll be prompted. You can also press `s` while Serato mode is highlighted (before starting) to set or update your User ID.

4. **For VirtualDJ or Traktor users, we have plugins that allow Unbox to follow the master channel**. This step is performed *after* selecting the respective mode in the TUI and starting the monitoring.

    *   For Traktor, download this [D2 file](https://github.com/erikrichardlarson/unbox/releases/download/12/D2.zip), extract it, and place it in your CSI folder located at `C:\Program Files\Native Instruments\Traktor Pro 3\Resources64\qml\CSI` on Windows or `/Applications/Native Instruments/Traktor Pro 3/Traktor.app/Contents/Resources/qml/CSI` on Mac. Then, open Traktor and select D2 as your controller: `Traktor > Settings > Controller Manager > Select D2 from dropdown`.

    *   For VirtualDJ, download our [Windows plugin](https://github.com/erikrichardlarson/unbox/releases/download/11/UnboxPlugin.zip) or [Mac plugin](https://github.com/erikrichardlarson/unbox/releases/download/11/UnboxPlugin.bundle.zip), extract it, and place it in your `SoundEffect Plugins` folder. This is located at `C:\Users\YOUR_USERNAME\Documents\VirtualDJ\Plugins64\SoundEffect` on Windows or `/Users/<USER>/Library/Application Support/VirtualDJ/PluginsMacArm` on Mac. This plugin will be available in the `Sound Effects` dropdown in VirtualDJ as "WindowsUnboxPlugin" or "MacUnboxPlugin". Select the plugin in the dropdown:

<p align="center">
  <img src="virtualdj_plugin_dropdown.png" width="25%" height="25%" />
</p>

## **Usage**

- **WebSocket API for Custom Frontends**: For developers wanting to build custom frontends or integrations, the Go poller exposes a WebSocket endpoint at `ws://localhost:8080/ws`. See the "Developer API" section below for more details. This is the primary way to integrate Unbox with your streaming setup if you are not using our [Premium Overlays](#premium-overlays).

- **Viewing Logs**: You can access a log viewer directly within the TUI by pressing the `l` key. This view displays real-time logs from the application, which can be helpful for troubleshooting or understanding its behavior.
    - Press `l` or `Esc` to exit the log view and return to the main screen.
    - While in the log view, you can scroll using the **Up/Down arrow keys**.
    - Press `g` to go to the top of the logs, and `G` to go to the bottom.
    - Press `q` or `Ctrl+C` to quit the application from the log view.

- **Other Keybindings**:
    - Use **Up/Down arrow keys** (or `k`/`j`) to navigate modes before starting.
    - Press **Enter** or **Spacebar** to start/stop monitoring.
    - Press `s` to set your Serato User ID (when Serato mode is highlighted).
    - Press `c` to clear the recent tracks list.
    - Press `h` or `?` to toggle the help display.
    - Press `q` or `Ctrl+C` to quit the application.

## **Premium Overlays**

We are working on a set of premium, customized overlays designed to offer enhanced visual experiences for your streams. If you're interested in early access, have specific design requests, or want to learn more about pricing and availability, please contact us at erikrichardlarson@gmail.com. These overlays are the easiest way to get started with Unbox and help fund the project's continued development.

<p align="center" style="margin-top: 15px;">
  <img src="premium.png" alt="Premium Overlay Style 1" width="250" style="margin: 5px;" />
  <img src="premium1.png" alt="Premium Overlay Style 2" width="250" style="margin: 5px;" />
  <img src="premium2.png" alt="Premium Overlay Style 3" width="250" style="margin: 5px;" />
  <img src="premium3.png" alt="Premium Overlay Style 4" width="250" style="margin: 5px;" />
  <img src="premium4.png" alt="Premium Overlay Style 5" width="250" style="margin: 5px;" />
</p>

## **Developer API: WebSocket Integration**

You can connect to the Unbox Go poller via a WebSocket connection to receive real-time track updates.

-   **Endpoint**: `ws://localhost:8080/ws`
-   **Message Format**: JSON

When a new track is detected or track information is updated, the poller will send a JSON message to all connected WebSocket clients. The message will have the following structure:

```json
{
  "id": "Track ID in rekordbox (optional)",
  "artist": "Artist Name",
  "track": "Track Title",
  "label": "Label Name (optional)",
  "remix": "Remixer Name (optional)",
  "artwork": "base64_encoded_image_data (optional)",
  "bpm": "128.0 (optional)",
  "key": "C#m (optional)",
  "genre": "Techno (optional)",
  "album": "Album Name (optional)",
  "comments": "Comments (optional)",
  "date": "Release Date String (optional)"
}
```
## **Rekordbox database key**

Rekordbox stores its track history in an encrypted SQLite (SQLCipher) database, so unbox needs the decryption key to read it. **The key is not bundled with unbox — you supply your own.** It is applied as a SQLCipher passphrase, the same way [`pyrekordbox`](https://github.com/dylanljones/pyrekordbox) reads the database.

Provide the key by whichever of these you prefer (checked in this order):

1. `rekordboxDbKey` in `~/.unbox/config.json`
2. the `RB_KEY` environment variable
3. a key embedded at build time via `-ldflags "-X main.embeddedRBKey=<key>"`

For example, in `~/.unbox/config.json`:

```json
{ "rekordboxDbKey": "<your key>" }
```

or via the environment:

```bash
export RB_KEY="<your key>"
```

If no key is supplied, rekordbox mode reports that one is required rather than failing silently. The database is opened read-only, so unbox never interferes with rekordbox, and a wrong key fails with a clear "could not decrypt database" message. After setting the key, press `r` in the TUI to reload, or restart.

## **Developer API: Outbound Webhooks**

As well as serving WebSocket clients, Unbox can POST each new track straight to one or more HTTP endpoints. This removes the need to run a second long-lived process just to sit on the WebSocket and forward events.

Webhooks fire on exactly the same trigger as WebSocket broadcasts — a newly detected track — and they fire **whether or not any overlay is connected**, so Unbox can run fully headless.

### Configuration

Create `~/.unbox/config.json` (override the location with the `UNBOX_CONFIG` environment variable):

```json
{
  "seratoUserId": "",
  "rekordboxDbKey": "",
  "webhooks": [
    {
      "name": "my-bot",
      "url": "https://example.com/nowplaying",
      "headers": { "Authorization": "Bearer YOUR_TOKEN" }
    },
    {
      "name": "discord",
      "url": "https://discord.com/api/webhooks/...",
      "bodyTemplate": "{\"content\":\"🎧 {{esc .Artist}} — {{esc .Track}}\"}"
    }
  ]
}
```

Press `r` in the TUI to reload the config without restarting — live endpoints are swapped in place, so connected overlays stay connected. The file is written with `0600` permissions because webhook headers commonly carry API tokens.

### Webhook fields

| Field | Default | Notes |
| --- | --- | --- |
| `name` | the URL | Label shown in the TUI and logs |
| `url` | *required* | Must be `http` or `https` |
| `method` | `POST` | `POST`, `PUT`, `PATCH` or `GET` |
| `headers` | none | Values are never written to the log |
| `contentType` | `application/json` | Only used with `bodyTemplate` |
| `bodyTemplate` | none | Go `text/template`; omit for the default JSON payload |
| `includeArtwork` | `false` | See below |
| `timeoutSeconds` | `10` | Per attempt |
| `maxAttempts` | `3` | Exponential backoff: 1s, 2s, 4s … |
| `disabled` | `false` | Keep an entry in the file without running it |

With no `bodyTemplate`, the body is the same JSON object the WebSocket API sends.

### Body templates

Templates receive the track, so `{{.Artist}}`, `{{.Track}}`, `{{.Label}}`, `{{.BPM}}`, `{{.Key}}`, `{{.Genre}}`, `{{.Album}}`, `{{.Remix}}` and `{{.ID}}` (the track's ID in rekordbox) are all available. Three helpers are provided:

- `{{esc .Artist}}` — escaped for use **inside** a JSON string (what you usually want)
- `{{json .Artist}}` — a complete JSON value, quotes included
- `{{upper .Artist}}` / `{{lower .Artist}}`

Always use `esc` or `json` rather than interpolating raw — track titles routinely contain quotes and backslashes that would otherwise produce invalid JSON.

### Delivery behaviour

- **Never blocks the poller.** Delivery happens on a worker goroutine per endpoint.
- **Latest track wins.** Each endpoint holds a single pending slot. If a new track arrives while a delivery is still in flight, the older undelivered track is dropped rather than queued — "now playing" is a last-write-wins value, and delivering a stale track after a fresh one is worse than skipping it. A retry is likewise abandoned as soon as a newer track appears.
- **Artwork is stripped by default.** `artwork` is a base64 data URL of the full cover image, frequently several hundred kilobytes. That is fine over a localhost WebSocket and wasteful to POST to a remote endpoint on every track. Set `includeArtwork: true` if you genuinely need it.
- **TLS is verified.** Webhooks use their own HTTP client, separate from the one Unbox uses for scraping.

Per-endpoint delivery status is shown in the TUI while monitoring is running, and full detail is in the log viewer (`l`).
