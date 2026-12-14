<p align="center">
  <img src="docs/logo-light.svg#gh-light-mode-only" alt="RadLog" width="300">
  <img src="docs/logo-dark.svg#gh-dark-mode-only" alt="RadLog" width="300">
</p>

<p align="center"><b>English</b> · <a href="README.pt-BR.md">Português (Brasil)</a></p>

RadLog is a desktop app that logs ionizing radiation from two devices: the
**GQ GMC-800** Geiger counter and the **Radiacode 102** dosimeter and gamma
spectrometer. It runs on Windows and Linux, works with one device or both,
and is available in English and Brazilian Portuguese. Since 3.0 there is
also an Android app for the Radiacode 102, over Bluetooth.

It reads the devices over USB (the Radiacode 102 also over Bluetooth; a GQ
RadonScan radon detector can be added too), keeps
one reading per minute and shows everything in µSv/h: live readings, charts,
dose, alerts, spectra, weather × radiation, object measurements and PDF
reports. All data stays on your own devices.

Current version: see [Releases](../../releases) and the
[changelog](CHANGELOG.md) (in Portuguese, and also in English from 2.70.1 on).

> Up to 1.x it was called **GMC Monitor**. From 3.0 on the app no longer
> reads 1.x data or backups: anyone still on 1.x installs a 2.x first, which
> moves the data to the new folder.

![The Now screen, with the GQ GMC-800 and the Radiacode 102 side by side](docs/prints/en-agora.png)

## Purpose

RadLog is a study project. It was built to learn radiation protection and how
these two devices work, and it is shared in case it helps someone learning
the same things.

It is not a professional tool. Its readings and doses are estimates from
consumer devices, it has not been certified or validated by anyone, and it
does not replace a calibrated instrument, an official dosimeter or a
radiation protection professional. In a real emergency, follow the local
authorities.

## Download and update

Ready-to-run files are on the **[Releases](../../releases)** page:

- **Windows**: `RadLog-vX.Y.Z.exe`. No installation needed; WebView2 already
  ships with Windows 10/11.
- **Linux**: `RadLog-vX.Y.Z-x86_64.AppImage`, or
  `radlog-vX.Y.Z-linux-x86_64.tar.gz` with the binary and `install.sh`.
  Requires WebKitGTK 4.1 (`sudo apt install libwebkit2gtk-4.1-0`).
- **Android** (10 or newer, 64-bit): `RadLog-vX.Y.Z.apk`, for the Radiacode
  102 over Bluetooth (the GMC-800 only works over a cable, on the PC).
  Download it on the phone and open it: Android asks to allow the install,
  and Play Protect may warn that it doesn't know the app ("Install anyway").
  The phone doesn't look for new versions by itself: to update, install the
  new APK over it (the data stays). To see on the PC what the phone
  recorded, turn the cloud on in both.

On the PC, the app checks for a new version when it opens and once a day. Before
installing, it verifies the SHA-256 of the download and the **Ed25519
signature** of the checksum list (`SHA256SUMS.txt.sig`); a version without a
valid signature is refused. You can also update by hand: open the new version
while the old one is running, and the old one closes and hands over.
Updates from the app always land with a fixed name in the versions folder
(`RadLog.exe` on Windows, `radlog` on Linux), so shortcuts keep working.

## How it works

Each device has a role. By default the GMC-800 is the **home monitor**: it
stays in one place and measures the background where you live. The Radiacode
102 is your **personal dosimeter**: it goes with you, and its readings make
up your dose. Any stretch of time can be marked differently: you took the
Geiger with you, you left the Radiacode at home, or a device was out of the
calculation. Those stretches still count toward your dose but stay out of
the home background.

## Screens

- **Now**: both devices side by side, each with a dial, a level (safe,
  attention, alarm, danger, always shown by color **and** shape), a sentence
  saying whether the reading is normal, the last hour and the day strip.
  The µSv/h value also shows in mrem/h. The dial ring can blink with every
  count.
- **Charts**: over time (drag to zoom), by hour of day, patterns, **trend**
  (daily background in µSv/h and slow background rise) and the **year
  calendar** (home background or your dose, day by day).
- **Summary**: Day, Week or Month with arrows to move through time, one
  sentence with what matters, your dose compared with a chest X-ray, time at
  home and away, a chart with the day strip and the trips in the period.
  It can also compare two days and create the **PDF report**.
- **ALARA**: where your dose comes from, and time, distance and shielding
  tests.
- **Alerts**: one list for both devices, with the details alongside (chart,
  duration, peak). Each alert says whether the other device **confirmed**
  the rise (cross-check), and the **"Why did it rise?"** panel checks the
  usual causes (chance, the other device, rain, radon, pressure, an object,
  a trip) against your data.
- **Measure object**: background and object over the same time, the
  difference with its margin of error, a verdict and the dose compared with
  familiar things.
- **Away from home**: the stretches when a device left its usual place.
  You can plan a trip ahead; when the device comes back, the app finds the
  time from what it measured and asks before marking it.
  Each trip shows the device you took, and the app asks "Are you back home?" when
  the readings match home again. The **trip summary** has the times, dose,
  peak, chart, the trip spectrum against the home spectrum and what the
  device logged (battery, temperature, warnings).
- **Weather**: rain (RainViewer radar and the Open-Meteo model) and
  pressure × radon. Optional; the city is stored only in this PC's settings.
- **GQ GMC-800**: **Now** (reading, the counter's memory history, clock,
  device settings and calibration, including writing the
  cross-calibration factor with the Radiacode 102 into the counter itself)
  and **Tube health** (whether the Geiger tube is counting as it should).
- **Radiacode 102**: reading, **Device screen** (the spectrum the device
  shows, which Start over clears) and **Device's accumulated** (the
  long-term spectrum, read only), both with isotopes and peak zoom;
  **Spectrogram** (spectrum over time), search, activity (Bq), log, device
  settings and alarms, and the history it recorded away from the PC. Each
  card explains itself under "How it works".
- **GQ RadonScan** (optional): radon in the air, in Bq/m³. The four averages
  the device keeps (1 hour, 1 day, 1 week, long term), the last week chart,
  which room it is in (living room, bedroom, other or rooms you create,
  with "since when" and stretches you can fix later) and each room's radon
  next to the GMC-800 background. Read only; not part of the dose.
- **Settings**: app alarms and levels, window and display (size, density,
  number on the tray icon, count blink), data, backup and cloud.

| Summary | Alerts |
|---|---|
| ![Summary of the day](docs/prints/en-resumo.png) | ![Alerts with the details alongside](docs/prints/en-alertas.png) |
| **Radiacode 102** | **Away from home** |
| ![Radiacode 102 tab](docs/prints/en-radiacode.png) | ![Trips away from home](docs/prints/en-fora.png) |

Screenshots are from demo mode, with made-up data.

Quick search with **Ctrl+K**. The logo button lets you add a note, mark that
you left home and measure an object.

## Dose

Your dose comes from the device you carry, normally the Radiacode 102. The
main value is the **device's own dose counter**; next to it the app shows its
own sum of the minute-by-minute readings, as a cross-check. The home monitor
measures the place, not you.

## PDF report

The **Report (PDF)** button opens a dialog to choose **Full** or **Summary
only**, and whether to include notes and settings (the app remembers your
choice):

1. **Summary**: one sentence, four numbers, a chart of both devices with the
   trips marked, and the day strip. Your dose is compared with what you would
   have received staying home: normal, above normal or high.
2. **By day**: home background, your dose, peak and alerts for each day;
   the alert list (confirmed or not by the other device), trips,
   measurements, rain and notes.
3. **Spectrum**: the Radiacode 102 spectrum for the period and for each
   trip, against the home spectrum, with the isotopes found.
4. **Technical appendix** (A1 to A8): statistics, days, background,
   episodes, time above the limits, gaps, settings and limitations.

The PDF never includes GPS or place names.

<p align="center"><img src="docs/prints/en-pdf.png" alt="Page 1 of the PDF report" width="420"></p>

## Alarms

- App levels in µSv/h (attention, alarm and danger), per device. **Danger**
  can't be turned off, only silenced for a while.
- The Radiacode 102 can also use the device's own alarms.
- Warnings for a saturated Geiger tube, an off-scale reading and a **slow
  background rise** (when the home background creeps up over weeks).
- Retroactive alerts: anything that crossed a limit while the app was closed
  becomes an alert with the right time once the history is downloaded.
- Tray icon with the reading in the level color; alarm and danger bring the
  window to the front.

## Where the data lives

Windows: `%AppData%\RadLog\`. Linux: `~/.config/RadLog/`. The "data folder"
button opens it. File names are in Portuguese:

- `leituras/YYYY-MM.csv`: one line per minute per device (opens in Excel);
- `historico/` and `configuracao/`: raw copies of the counter's memory and
  configuration;
- `alertas.csv`, `eventos.csv`, `medicoes.json`, `fora-de-casa.json`,
  `anotacoes.json`: alerts (kept forever), events (the last 5,000),
  measurements, trips and notes;
- `radiacode/`: the Radiacode 102 minutes, dose, spectra per minute and
  activity measurements;
- `alertas-detalhe/`: the second-by-second readings around each alert;
- `medicoes-anexos/`: photos and files attached to measurements;
- `chuva*.json`: rain and pressure (when Weather is on);
- `config.json`: settings; `log.txt` and `diagnostico.txt`: technical log;

On the phone, the data lives in the app's private folder, which other apps
can't read, and reaches the PC through the cloud. Android's own backup is
off for RadLog.

A **backup** (.zip) only adds what is missing when imported, so it also moves
data from one PC to another, Windows or Linux. It also carries the settings
that make sense on any PC (alarm, levels, sound, tray, language); on import
the app asks before using them. Location and city never go into a PDF,
report or backup, and attached photos lose their location and camera data
when attached.

## What goes to the internet

RadLog works without internet. Only three things go out, and each can be
turned off in Settings:

- **Update check** (GitHub): on start and once a day it asks GitHub for the
  latest release; the request carries the app version. Turn off "Check for a
  new version when opening and once a day" in Settings › Updates and about.
- **Weather** (Open-Meteo): the city search sends what you type, and the
  rain and pressure requests send the city's approximate position. Off by
  default; it only runs with Weather on.
- **Rain radar** (RainViewer): the map tile around the city (about 300 km
  across, so it doesn't pin down where you are). Also only with Weather on.

To bring together the data of more than one PC (or the phone), use the
**cloud** (Google Drive, experimental, off by default): each device uploads
its own data to a RadLog folder in your Drive, encrypted with the recovery
code. Sync over the local network was removed in 2.85.0.

On the phone, only the cloud uses the internet (when it is on): there is no
update check, weather or radar there. In Settings you can keep the cloud on
Wi-Fi only, or hourly on mobile data.

## Building

Requires [Go](https://go.dev/dl/) 1.26 or newer (the CI uses 1.27). No Wails CLI or Node needed:
the interface is plain HTML, CSS and JS in `frontend/dist/`.

Windows (needs WebView2, which ships with Windows 10/11):

```
scripts\build.bat
```

Linux:

```
sudo apt install golang libgtk-3-dev libwebkit2gtk-4.1-dev   # Debian/Ubuntu
./scripts/build-linux.sh
```

To read the devices without root on Linux, your user must be in the
`dialout` group (`sudo usermod -aG dialout $USER`, then log in again).

The interface also opens straight in a browser (`frontend/dist/index.html`)
in **demo mode**, with fake data from both devices.

The Android app (`android/`, with the Go engine from `mobile/`) is built by
the `.github/actions/android-apk` action: gomobile makes the engine's `.aar`
and Gradle builds the APK. Its screen also opens in a browser
(`android/app/src/main/assets/www/index.html?cena=agora`), with fake data.

### Releases

GitHub Actions (`.github/workflows/release.yml`) builds the `.exe`, the
AppImage, the `.tar.gz` and the `.apk` (signed with the Android app key)
when the version in `internal/app/version.go` changes on `main`, signs
`SHA256SUMS.txt` (with all four) and publishes the release with that
version's changelog entry. When the `NOTION_TOKEN` secret exists, one
more step records the version on the project board in Notion.

## Tests

```
go test ./internal/...
```

The GMC-800 tests use responses recorded from a real device.

## Layout

```
main.go                 embeds the interface and starts the app
internal/app/           the app (App's exported methods are what the interface calls)
internal/gmc/           GQ GMC-800 protocol (serial, calibration, history)
internal/radiacode/     Radiacode 102 protocol (USB and Bluetooth)
internal/core/          pure math: alerts, dose, cross-calibration, levels, statistics
internal/store/         readings in monthly CSV files
internal/pdf/           minimal PDF writer, no dependencies
internal/i18n/          translation (en.tsv)
internal/updsig/        public key that verifies updates
frontend/dist/          interface (one .js file per screen)
build/                  icon, .exe manifest and Linux files
scripts/                build and translation tools
```

## Notes on the GMC-800

The GMC-800 claims to follow GQ-RFC1201, but in practice it differs: CPM and
CPS come in 4 bytes, the configuration is 512 bytes with its own layout, and
`SPIR` sometimes sends one extra byte. The configuration is written with
`ECFG`, `WCFG[high address][low address][value]` and `CFGUPDATE`. The details
were checked against the [PyGMC](https://pypi.org/project/pygmc) project.

## License

Code under the MIT license (see [LICENSE](LICENSE)). IBM Plex fonts under the
SIL Open Font License (`frontend/dist/fonts/OFL-IBM-Plex.txt`). The notices of
the third-party libraries inside the app are in
[frontend/dist/licencas.txt](frontend/dist/licencas.txt) and under Settings ›
Updates and about. To report a security problem, see [SECURITY.md](SECURITY.md). Privacy policy:
[PRIVACY.md](PRIVACY.md).

Not a product of GQ Electronics or Radiacode. "GMC" and "GQ" are trademarks of
GQ Electronics; "Radiacode" is a trademark of Radiacode. The app only talks to
the devices through their protocols.
