# InverterMon for Linux and Android

Both launchers use the same Fyne UI and HTTP client. They connect to an existing InverterMon server. The Blazor client in `Web/` still ships with the .NET server.

The first launch opens Live Stats at `http://inverter.djnitehawk.com`. Use **Settings > Server URL** to connect to your own server, even if the current server is offline. Enter the base URL without `/api`. Use HTTPS when available. The client accepts a trailing slash and does not follow redirects.

**Save**, **Update** and the priority buttons write to the selected server immediately. The single-setting GET changes the inverter. Use a mock server for write tests. If a connection fails during a save, read the settings again before deciding whether to retry.

On JK BMS, tap capacity to switch between kWh and Ah. Tap the time to switch between remaining time and the expected end time in UTC+05:30. These choices and the server URL are local preferences. PV Generation starts on the device's local calendar day.

## Toolchain

The module requires Go 1.24 or later. The verified Linux x86-64 build used Go 1.27.4, GCC 16.2.1, Fyne v2.8.1 and Fyne CLI v1.7.5. Install the development files for OpenGL, X11, Xcursor, Xrandr, Xinerama, Xi and Wayland. The dependency versions are pinned in `go.mod` and `go.sum`.

Android packaging also used OpenJDK 21, Android SDK platform android-37.2, build tools 36.0.0, NDK 30.0.16248370 and ADB 37. Set `ANDROID_HOME` to the SDK directory. Keep the application ID `com.djnitehawk.invertermon` for updates.

Run these commands from the repository root.

```sh
cd src/Clients
go install fyne.io/tools/cmd/fyne@v1.7.5
export PATH="$(go env GOPATH)/bin:$PATH"
go mod download
go test ./...
go vet ./...
go test -race -tags ci ./internal/...
```

## Linux

**Minimize** and **Close** hide the window to the system tray and pause live inverter and BMS readings. Left-click the tray icon to restore the window and resume streaming. Right-click the icon and choose **Quit** to exit, even when the window is hidden. Switching windows keeps readings live.

The app uses X11 or XWayland to detect minimization. On native Wayland, only **Close** hides to the tray. If the tray or session D-Bus is unavailable, **Minimize** works normally and **Close** exits.

From `src/Clients`, build and run the standalone binary.

```sh
go build -o /tmp/invertermon ./Linux
/tmp/invertermon
```

Package the same binary and install the desktop entry, icon and executable for the current user.

```sh
cd Linux
fyne package -os linux -executable /tmp/invertermon -name InverterMon \
  -app-id com.djnitehawk.invertermon -icon ../Icon.png \
  -app-version 1.0.0 -app-build 1
dest=$(mktemp -d)
tar -xf InverterMon.tar.xz -C "$dest"
make -C "$dest/invertermon" user-install
"$HOME/.local/bin/invertermon"
```

The archive is `src/Clients/Linux/InverterMon.tar.xz`. Run `make -C "$dest/invertermon" user-uninstall` to uninstall.

## Android

From `src/Clients`, build the universal debug APK for ARM, ARM64, x86 and x86-64.

```sh
cd Android
export ANDROID_NDK_HOME="$ANDROID_HOME/ndk/30.0.16248370"
fyne package -os android -name InverterMon \
  -app-id com.djnitehawk.invertermon -icon ../Icon.png \
  -app-version 1.0.0 -app-build 1
"$ANDROID_HOME/build-tools/36.0.0/apksigner" verify InverterMon.apk
adb devices
adb -d install -r InverterMon.apk
adb -d shell am start -W -n com.djnitehawk.invertermon/org.golang.app.GoNativeActivity
```

The APK is `src/Clients/Android/InverterMon.apk`. Use `adb -e` for a single running emulator. For an ARM64-only test build, use `-os android/arm64`. The packaging command produces a development build. Use a private release signing key for distribution and keep signing material outside this repository.

## Server publish check

From the repository root, verify that the server still includes the web application.

```sh
dotnet publish src/Server/InverterMon.Server.csproj -c Release -o /tmp/invertermon-publish
test -f /tmp/invertermon-publish/wwwroot/index.html
test -f /tmp/invertermon-publish/wwwroot/_framework/InverterMon.Client.dll
```
