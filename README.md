# Audi Display Manager

Desktop companion for the Audi E5 Sportback mod for BeamNG.drive. It adds a browser to the driver’s display and plays local music files in the car. The Audi E5 vehicle mod is by Poppukorn and is distributed separately.

## Downloads

Use the [latest release](https://github.com/VikVib/audi-display-manager/releases/latest) for Windows and Linux.

| Platform | Setup |
| --- | --- |
| Windows x64 | Run the installer. **Start with BeamNG** is enabled on a fresh install and can be turned off in Settings. |
| Linux x64 | Extract the archive and run `./audi-display-manager`. The app opens in a dedicated browser window. |

Install Chrome, Chromium, or Edge if your system has no compatible browser. The manager uses a temporary guest profile and binds its relay to localhost. Local tracks are copied for the session.

## Audi E5 integration

The release includes the cockpit update. If your Audi version already has the **Browser** and **Display Manager** tiles, you can skip the update. Otherwise, extract the cockpit update and run this with Python 3:

```sh
python apply-cockpit.py "audie5_cdc.zip" "audie5_cdc_updated.zip"
```

Use the updated ZIP in BeamNG’s Mods folder and disable the older copy. Keep the original ZIP as a backup.

Open **Apps → Browser** in the Audi to enter a public HTTPS address or search. YouTube and Bilibili have their own tiles. To play a local track, select the file in the desktop app and open **Apps → Display Manager** in the car.

## Build from source

Use Go 1.24 or newer. On Windows, run `pwsh -File build-native.ps1`. On Linux, run `sh build-linux.sh`. Build output goes to `release/`.

The desktop source is under `relay/` and the cockpit integration under `mod/`. See [LICENSE](LICENSE) and [third-party notices](THIRD-PARTY-NOTICES.txt) for the manager source and its dependencies.
