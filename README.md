# Audi Display Manager

Desktop companion for Poppukorn’s Audi E5 Sportback mod for BeamNG.drive.
It adds an in-car browser and a music library. The base vehicle is distributed
separately.

## Install

| Platform | Setup |
| --- | --- |
| Windows x64 | Run the setup EXE. **Start with BeamNG** can be changed in setup or Settings. |
| Linux x64 | Extract the archive and run `./audi-display-manager`. The app opens in a dedicated browser window. |

Install a desktop package of Chrome, Chromium, or Edge if needed. The manager
uses a temporary guest profile and listens only on localhost. Windows setup
can ask to recycle older Audi ZIPs when it finds multiple copies. It shows
which copy it will keep and waits for confirmation.

## Update Display Manager on Windows

Installed copies of v1.0.2 and later check GitHub for a newer stable release when the app opens.
Use **Settings → Check for updates** to check manually. When an update is available, choose
**Download and install**. The app checks the installer against GitHub’s SHA-256 digest and
reopens after the update. Install v1.0.2 manually if you’re using an earlier release.

To publish an update, create a stable GitHub release with a higher `vMAJOR.MINOR.PATCH` tag
and attach `Audi-Display-Manager-Windows-x64-Setup.exe`. Set it as the latest release.
Keep the app, installer, and manifest version in sync when building it.

## Update the Audi cockpit

Extract the cockpit update and run this with Python 3:

```sh
python apply-cockpit.py "audie5_cdc.zip" "audie5_cdc_updated.zip"
```

The source filename can be anything. Use the resulting ZIP in BeamNG’s Mods
folder. Keep the original ZIP as a backup and enable only one copy in BeamNG.

## Browser and music

Open **Apps → Browser** on the Audi’s screen. Use **Address** for a public HTTPS
URL. Tap a text box on a page to open the keyboard. YouTube and Bilibili still
have separate tiles. Use YouTube’s fullscreen control to fill the in-car viewer.
Website sound plays through the desktop app on your computer’s audio device.

In the desktop app’s **Music** tab you can import files or a folder, edit track
titles, add JPEG or PNG covers, and remove entries. Open **Apps → Display
Manager** on the dash to browse and play the library. The manager identifies
the Audi by the contents of its ZIP, so renaming it is fine. If you have moved
your BeamNG user folder, set `BEAMNG_USERFOLDER` to its root before launching
the manager.

Imported tracks are stored in the manager’s library. Removing an imported
track deletes that copy. Removing a bundled Audi track hides it in the
manager’s library. The vehicle ZIP and the original audio files stay intact.

## Build from source

Use Go 1.24 or newer. On Windows, run `pwsh -File build-native.ps1`. On Linux,
run `sh build-linux.sh`. Output goes to `release/`.

The desktop source is under `relay/` and the cockpit integration under
`mod/`. See [LICENSE](LICENSE) and [third-party notices](THIRD-PARTY-NOTICES.txt)
for the manager source and its dependencies.
