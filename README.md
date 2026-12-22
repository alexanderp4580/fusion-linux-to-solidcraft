# fusion-linux-to-solidcraft

Move Autodesk Fusion designs to SolidCraft on Linux, and run Fusion on a Steam Deck to get the data out.

This is a best-effort tool, not a finished product.

## What you get

| Part | What it does |
|---|---|
| `converter/` | `fusion2sc`, written in Go. Replays a Fusion timeline in SolidCraft step by step and checks each step. |
| `fusion/extract-timeline.patch` | Makes the upstream export script record what the converter needs. |
| `fusion/addin/`, `tools/fusion_job.py` | Runs Fusion scripts from the terminal, without dialogs. |
| `fusion/scripts/Leftovers/` | Exports mesh bodies and hidden bodies. |
| `tools/compare.py` | Compares a SolidCraft file with Fusion's STEP export. |
| [`docs/fusion-on-steam-deck.md`](docs/fusion-on-steam-deck.md) | How Fusion runs on the Deck. |

## What to expect

One real library of 119 designs gave this result:

- 48 designs were complete. 39 of them had no history in Fusion, so only the shape had to match.
- 9 designs had a complete, checked history.
- 71 designs were best effort: the shape is usable, but history is partial or missing.

Importing Fusion's STEP file gives you the shape. The converter is for editable history, and it often stops partway. Common reasons:

- SolidCraft refuses some chamfers, fillets and other operations that Fusion accepts.
- Components, joints and sweeps are not rebuilt.
- Some sketch links, constraints or driving dimensions do not carry over.

The converter reports every such loss. It does not call a design complete when something is missing.

"Complete" does not cover colours, names, or behaviour after you change parameters.

## Quick start

Requirements: Linux, SolidCraft (tested with 0.68.0, Flatpak), Podman for the Go build, Python 3.

```sh
converter/run go build -o /workspace/converter/bin/fusion2sc ./cmd/fusion2sc

converter/bin/fusion2sc -timeline data/timeline/Part.timeline.json \
  -out-dir data/out -cli "$PWD/bin/solidcraft-cli"

python3 tools/compare.py data/out/Part.sc data/backup/Part.step
```

The converter writes the SolidCraft file and a report that lists every step.

| Exit code | Meaning |
|---|---|
| 0 | Every step matches. |
| 1 | A step failed or is not supported. |
| 2 | Input or tool error. |
| 3 | Shapes match, but some steps were not rebuilt. |
| 4 | Some steps use Fusion's own geometry. |
| 5 | Some steps differ by a small amount. |
| 6 | Shapes match, but sketch items are missing. |

## Getting data out of Fusion

1. Clone the upstream scripts and apply the patch.

   ```sh
   git clone https://github.com/kreuzhofer/fusion-to-solidcraft
   git -C fusion-to-solidcraft checkout ab6bd5a
   git -C fusion-to-solidcraft apply "$PWD/fusion/extract-timeline.patch"
   ```

2. Install `ExportAllDesigns` and `ExtractTimeline` in Fusion, as the upstream README explains.
3. Run `ExportAllDesigns` to get STEP and F3D backups.
4. Run `ExtractTimeline` to get one `.timeline.json` per design.

Keep the STEP and F3D files. They are your backup.

## Development

```sh
converter/run go test ./...
```

## Credits

- [fusion-to-solidcraft](https://github.com/kreuzhofer/fusion-to-solidcraft) by kreuzhofer: the export scripts this project extends.
- [Autodesk-Fusion-360-on-Linux](https://codeberg.org/cryinkfly/Autodesk-Fusion-360-on-Linux) by cryinkfly: the Fusion installer.

Licence: Apache-2.0. See `LICENSE` and `NOTICE`. No Autodesk files are included.
