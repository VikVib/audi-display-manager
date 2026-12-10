#!/usr/bin/env python3
"""Apply the cockpit update to an existing Audi E5 mod ZIP."""

import argparse
import copy
from pathlib import Path
from zipfile import ZIP_DEFLATED, BadZipFile, ZipFile


VEHICLE = "vehicles/audie5/"
OLD_RELAY_FILES = {
    VEHICLE + "cockpit/youtube-relay.js",
    "lua/ge/extensions/audie5YouTubeRelay.lua",
}


def apply_update(source: Path, destination: Path) -> None:
    overlay = Path(__file__).resolve().parent / "mod"
    files = {path.relative_to(overlay).as_posix(): path
             for path in overlay.rglob("*") if path.is_file()}
    if not files:
        raise ValueError("Keep the mod folder beside apply-cockpit.py.")

    with ZipFile(source) as original:
        names = set(original.namelist())
        required = {VEHICLE + "info.json", VEHICLE + "cockpit/main.html"}
        if not required <= names:
            raise ValueError("This ZIP does not contain the supported Audi E5 cockpit.")

        with destination.open("xb") as stream:
            try:
                with ZipFile(stream, "w", compression=ZIP_DEFLATED) as updated:
                    updated.comment = original.comment
                    for entry in original.infolist():
                        if entry.filename in OLD_RELAY_FILES:
                            continue
                        replacement = files.get(entry.filename)
                        data = replacement.read_bytes() if replacement else original.read(entry)
                        updated.writestr(copy.copy(entry), data)
                    for name in sorted(files.keys() - names):
                        updated.write(files[name], name)
            except Exception:
                stream.close()
                destination.unlink()
                raise


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="existing Audi E5 ZIP")
    parser.add_argument("destination", type=Path, help="new ZIP to create")
    args = parser.parse_args()
    try:
        apply_update(args.source, args.destination)
    except (OSError, ValueError, BadZipFile) as error:
        parser.exit(1, f"{error}\n")


if __name__ == "__main__":
    main()
