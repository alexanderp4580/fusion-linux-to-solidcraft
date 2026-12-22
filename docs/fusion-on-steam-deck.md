# Fusion on a Steam Deck

Fusion runs under Wine inside a Distrobox container, so SteamOS stays unchanged.

These are the settings of one working setup. The steps were not repeated on a clean Deck, so expect to adjust them.

## Tested setup

| Item | Value |
|---|---|
| Container | Distrobox, image `ubuntu:24.04`, name `fusion` |
| Wine | 10.11 Staging from WineHQ, held |
| Installer | cryinkfly, commit `53b0203` |
| Disk | About 20 GB |
| Memory | Fusion used up to about 6 GB on top of the system |

## Install

1. Create a container with its own home folder.

   ```sh
   distrobox create --name fusion --image ubuntu:24.04 --home "$HOME/fusion-home"
   distrobox enter fusion
   ```

2. Get the installer and pin the tested commit.

   ```sh
   git clone https://codeberg.org/cryinkfly/Autodesk-Fusion-360-on-Linux
   git -C Autodesk-Fusion-360-on-Linux checkout 53b0203
   ```

3. Read the installer's README, then run it.

   ```sh
   ./Autodesk-Fusion-360-on-Linux/files/setup/autodesk_fusion_installer_x86-64.sh --install --default
   ```

   The Deck is slow here. I raised the installer's timeouts to 90 and 30 minutes.

4. Hold the Wine version that works. A newer one was offered and not tested.

   ```sh
   sudo apt-mark hold winehq-staging wine-staging wine-staging-amd64 wine-staging-i386:i386
   ```

## Start Fusion

Run this inside the container, in Desktop Mode:

```sh
export DISPLAY=:0
export XAUTHORITY=$(ls /run/host/run/user/$(id -u)/xauth_* | head -1)
export WINEPREFIX=$HOME/.autodesk_fusion/wineprefixes/default
export WINEDLLOVERRIDES="mscoree,mshtml="
wine "$(find "$WINEPREFIX" -name Fusion360.exe | head -1)"
```

`tools/fusion_start.sh` does the same from outside the container.

## Run scripts without the mouse

1. Copy `fusion/addin/FusionJobs` to Fusion's `API/AddIns` folder. Copy the export scripts and `fusion/scripts/Leftovers` to `API/Scripts`. Both folders are under:

   ```
   $WINEPREFIX/drive_c/users/<you>/AppData/Roaming/Autodesk/Autodesk Fusion 360/
   ```

2. Fusion writes only inside drive C. Link a folder on C to this project's `data`:

   ```sh
   ln -s /path/to/fusion-linux-to-solidcraft/data "$WINEPREFIX/drive_c/users/$USER/cad"
   ```

3. Start Fusion, then submit a job:

   ```sh
   python3 tools/fusion_job.py ExportAllDesigns --set OUT_DIR=C:/users/<you>/cad/backup --wait 7200
   python3 tools/fusion_job.py ExtractTimeline --set OUT_DIR=C:/users/<you>/cad/timeline --wait 7200
   ```

Submit one job at a time.

## Problems seen

| Problem | What helped |
|---|---|
| A Mono dialog blocks the first Wine start | Set `WINEDLLOVERRIDES="mscoree,mshtml="`. |
| Sign-in does not return to Fusion | Keep the sign-in link and open it in the container's browser handler. |
| Clicks do nothing after Fusion was killed | A ghost window takes them. Stop all Wine processes, or restart the container. |
| A dialog blocks all input | Press Return or Escape. |
| Fusion closes by itself on large designs | Start it again. The cause is unknown. |
| Large designs export slowly | Fusion needs 30 to 110 seconds for some history steps. |
| Little free memory | `podman stop fusion` when you finish. |
