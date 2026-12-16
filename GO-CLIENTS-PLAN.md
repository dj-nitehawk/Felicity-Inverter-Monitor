# InverterMon for Linux and Android

Build two installable apps with Go and [Fyne](https://fyne.io/). Match the existing InverterMon web UI on desktop and phone. Use the existing server API and keep the Blazor app working alongside both clients.

## Starting point

The Blazor project has already moved to [src/Clients/Web](src/Clients/Web). Its project name and namespace remain `InverterMon.Client`. The server still hosts it. Leave the .NET solution, the Windows wrapper in `src/InverterMonWindow`, and the server release workflow intact. The Go clients have yet to be created.

Use the Razor pages and CSS as the visual and behavioral reference. The deployed site is [InverterMon](http://inverter.djnitehawk.com/). Treat the live system as read-only during development and testing. **One GET endpoint changes real inverter settings.** Exercise all writes against a mock server.

## Proposed layout

Use one Go module rooted at `src/Clients`. Both launchers import the same application package. Keep platform-specific code limited to setup, packaging and any required OS integration.

```text
src/Clients/
  Web/             existing Blazor WASM project
  go.mod
  go.sum
  Linux/main.go    Linux launcher
  Android/main.go  Android launcher
  internal/
    api/           HTTP client, wire models and stream decoding
    ui/            app lifecycle, shared theme, navigation and screens
```

Keep the .NET models in [src/Shared/Models](src/Shared/Models) as the wire format reference. Map only fields the Go apps need. Use [src/Server/Endpoints](src/Server/Endpoints) and the web client to check JSON names, enum values, formatting, units and error responses.

## Implementation order

1. **Prove the build on both platforms.** Create the module, pin Fyne v2 and start both launchers with the same themed screen. Build Linux and package a test APK early. Check for a working C compiler, Linux graphics development libraries, Fyne CLI, JDK, Android SDK and NDK. At planning time the configured Android SDK had no NDK installed. See [Fyne setup](https://docs.fyne.io/started/quick/) and [Android packaging](https://docs.fyne.io/started/mobile/). Use the existing [app icon](src/Clients/Web/wwwroot/icon-512.png). Choose a stable application ID before distribution.
2. **Connect Live Stats end to end.** Provide an editable, persisted server base URL, initially pointing to the existing site. Handle a trailing slash. Verify the current HTTP URL on an Android device as well as Linux. Prefer HTTPS when available. Test with a local fixture server first.
3. **Add JK BMS and PV Generation.** Reuse the connection and layout code. Implement local display preferences and the area chart. Check the result at desktop and phone sizes before adding settings.
4. **Port Settings.** Start with the read view. Match the existing tabs, validation, allowed choices and save behavior. Keep local display preferences separate from server settings. Only send changes on an explicit user action. Surface failures and refresh values after a successful save.
5. **Verify and document distribution.** Record exact build, package and run commands, dependency versions, Linux binary location and APK location. Keep generated binaries and signing credentials out of version control.

## HTTP behavior

| Screen | Request | Behavior to preserve |
| --- | --- | --- |
| [Live Stats](src/Clients/Web/Pages/Index.razor) | `GET /api/status` | Streaming JSON array of `InverterStatus` objects, roughly every 2 seconds. |
| [JK BMS](src/Clients/Web/Pages/BMS.razor) | `GET /api/bms-status` | Streaming JSON array of `BMSStatus` objects, roughly every second. HTTP 404 means the BMS is disconnected. |
| [PV Generation](src/Clients/Web/Pages/PVGenForDay.razor) | `GET /api/pv-log/get-pv-for-day/{DayNumber}` | A `PVDay` with watt peaks, graph range, tick count, day label and total kWh. Handle 404 for missing days. |
| [Settings](src/Clients/Web/Pages/Settings.razor) | `GET /api/settings/get-setting-values` | Read `CurrentSettings`. |
| Save one setting | `GET /api/settings/set-setting/{Setting}/{Value}` | **Writes to the inverter.** Check for the success response `true`. Never prefetch or automatically retry this request. |
| Save system specifications | `POST /api/settings/set-system-spec` | Send `SystemSpec` as JSON. Follow the server validator and report errors. |

- Use `net/http` with cancellable contexts. For each live stream, consume the opening array token with `json.Decoder.Token()`, then use `More()` and `Decode()` to display each object immediately. Waiting for the entire response will stall the dashboard.
- Apply connection and response-header timeouts. Keep healthy streams open. Cancel the active stream on navigation, backgrounding, URL change or exit. Reconnect with bounded backoff on interruption and show stale or disconnected status. Run network work outside the UI loop and dispatch widget updates with [fyne.Do](https://docs.fyne.io/started/goroutines/).
- PV day numbers count calendar days since 0001-01-01, with 1970-01-01 equal to 719162. Use the selected local calendar date and UTC calendar arithmetic. Test leap days and time zone boundaries. Avoid subtracting year 1 from today with a Go duration, which overflows.

## Visual acceptance criteria

Use [app.css](src/Clients/Web/wwwroot/css/app.css), [MainLayout.razor.css](src/Clients/Web/Shared/MainLayout.razor.css) and [NavMenu.razor.css](src/Clients/Web/Shared/NavMenu.razor.css) as the source of truth. Recreate the styling with a shared Fyne theme, custom layouts and canvas drawing.

- Match the `#191919` background, `#093259` headers and vertical gradient from `#052767` at 0% to `#160a19` at 70%. Preserve the large color-coded readings, compact units, thin progress bars, icons and active navigation highlight.
- At 1280 × 820, show the 250 px sidebar, Output Load and Solar Power side by side, and Battery below. At 390 × 844, stack the cards under the compact top navigation. Base the layout on available width, including when resizing Linux or rotating Android. The web sidebar changes at 641 CSS pixels.
- For JK BMS, preserve the capacity and time toggles from [ClientSettings](src/Clients/Web/AppState/AppState.cs), temperatures, cell statistics and numbered cell grid. Render the cells returned by the server. Check the 16-cell case at phone width.
- For PV Generation, reproduce the blue line, shaded area, axis labels, previous and next day controls and total kWh. Redraw on resize. Keep date controls usable with long labels.

## Verification checklist

- [ ] Use `httptest.Server` to flush multiple readings without closing the JSON array. Verify that the first reading renders immediately. Cover disconnects, malformed responses, missing data, cancellation and reconnects without duplicate streams.
- [ ] Cover date conversion, display formatting, settings validation and both save requests with fixtures. Confirm that ordinary navigation sends no writes.
- [ ] Run `go test ./...`, `go vet ./...` and `go build -o /tmp/invertermon ./Linux` from `src/Clients`. Package the APK from `src/Clients/Android` and test it on a device or emulator.
- [ ] Compare all four screens against the web UI at both reference sizes. Check loading, failure and recovery, Android pause and resume, navigation, resizing and persisted preferences.
- [ ] Confirm that publishing `src/Server/InverterMon.Server.csproj` still includes the Blazor app. Report any untested platform or behavior explicitly.
