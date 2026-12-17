# Cutroom

**Turn one long recording into a first cut you can change.** Give Cutroom a movie, a brief and a target length. It listens for complete thoughts, looks for visual changes and uses local Qwen4-35B to assemble a story. Open the timeline to see why each clip made the cut.

[![Cutroom on macOS playing the exported Moon tour, with seven clips on the timeline and the source browser and inspector open](docs/cutroom.png)](docs/cutroom.png)

*Cutroom playing a 54.3-second edit of [Tour of the Moon 4K Redux](https://svs.gsfc.nasa.gov/4619/). The original runs 4 minutes 57 seconds. Lunar imagery courtesy of NASA’s Scientific Visualization Studio.*

[Install](#install) · [Build from source](#build-from-source) · [Make a cut](#make-a-cut) · [Command line](#command-line) · [How it works](docs/design.md) · [MIT license](LICENSE)

## Install

Download **one file** for your computer. The installer includes the desktop app and checks for existing tools. Confirm in the terminal to install missing dependencies, download the models and test Qwen with an image. Cutroom opens after the test passes. You can run the same installer again to resume a download or repair the app.

| Download | How to run it |
| --- | --- |
| [macOS · Apple silicon](https://github.com/gregcmartin/cutroom/releases/download/v1.0.0/Cutroom-macOS-arm64.zip) | Unzip and double-click **Install Cutroom**. The installer offers to install Homebrew if needed. Find the app in your home folder under **Applications**. |
| [Windows · x64](https://github.com/gregcmartin/cutroom/releases/download/v1.0.0/Cutroom-Setup-Windows-x64.exe) | Run the EXE on Windows 11 with WebView2. Open **Cutroom** from Start after installation. |
| [Ubuntu Linux · x64](https://github.com/gregcmartin/cutroom/releases/download/v1.0.0/Cutroom-Setup-Linux-x64.run) | On Ubuntu 24.04, open a terminal in Downloads and run `chmod +x Cutroom-Setup-Linux-x64.run && ./Cutroom-Setup-Linux-x64.run`. Missing system packages use `sudo apt-get`. |

The first setup needs an internet connection and **40 GB of free space** for the tools and models, plus room for footage and exports. Expect about 36 GB of model downloads on Apple silicon or 34 GB on Linux and Windows. Plan for 48 GB or more of available memory. The included setup uses Apple silicon acceleration on Mac and downloads CPU builds of llama.cpp on Linux and Windows if `llama-server` is missing.

These are community builds. The Mac installer is ad hoc signed and unnotarized. The Windows installer is unsigned. Your operating system may ask you to approve opening the file. Compare the download with [SHA256SUMS](https://github.com/gregcmartin/cutroom/releases/download/v1.0.0/SHA256SUMS) or [build from source](#build-from-source).

## Make a cut

1. Choose **New cut** and select a movie. Describe what belongs in the edit. Leave the length blank for an automatic target or enter seconds.
2. Play the **Sequence**. Search the source by spoken words or visual description. Click an unused moment to audition it, then use **+** to insert it after the selected clip.
3. Drag clips to reorder them. Set in and out points in seconds, choose the original frame, portrait or square, and adjust the focal point for each crop. Add a soundtrack if you have one.
4. Choose **Export**. Cutroom mixes audio, renders an MP4 and decodes it to check the result. The folder button reveals the export on disk. Earlier versions stay in their own folders.

Try a brief like this one.

> Start with the first successful takeoff. Keep the explanation of what went wrong on the previous attempt. End on the landing and the team's reaction. Skip repeated preflight checks.

The desktop app uses [Wails](https://wails.io/) with the system webview, native file dialogs and embedded interface assets. The Go CLI runs the same editing pipeline. Editing runs on your machine. Setup downloads the models once.

## Build from source

Install **Go 1.26 or newer**, FFmpeg with libx264 and AAC, and [whisper.cpp](https://github.com/ggml-org/whisper.cpp). Check that `ffmpeg`, `ffprobe` and `whisper-cli` are on your PATH. Model setup downloads directly from Hugging Face and verifies SHA-256 digests.

```sh
git clone https://github.com/gregcmartin/cutroom.git
cd cutroom
```

### macOS on Apple silicon

Install Xcode Command Line Tools and Homebrew first. Cutroom uses [oMLX](https://github.com/jundot/omlx) for the [MLX vision checkpoint](https://huggingface.co/mlx-community/Qwen4-35B-A3B-oQ4e-mtp).

```sh
brew install go ffmpeg whisper.cpp jundot/omlx/omlx
./scripts/package-mac.sh
./bin/Cutroom.app/Contents/MacOS/Cutroom setup
./bin/Cutroom.app/Contents/MacOS/Cutroom doctor
open bin/Cutroom.app
```

The bundle is ad hoc signed for local use. The app starts its own loopback oMLX process when needed. See [model setup](docs/design.md#model-setup) for the tokenizer code and runtime settings.

### Linux

For Ubuntu 24.04, install the native window and playback dependencies below. Install `whisper-cli` and a [llama.cpp](https://github.com/ggml-org/llama.cpp/releases) build with Qwen4 vision support and `llama-server` on your PATH.

```sh
sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev \
  ffmpeg gstreamer1.0-libav gstreamer1.0-plugins-good gstreamer1.0-plugins-bad
go build -trimpath -tags production -o cutroom .
./cutroom setup
./cutroom doctor
./cutroom
```

### Windows

Use PowerShell with Go, WebView2, the media tools above and a Qwen4-capable `llama-server.exe` on your PATH. Linux and Windows use the [GGUF Q4_K_M checkpoint and its vision projector](https://huggingface.co/ggml-org/Qwen4-35B-A3B-GGUF).

```powershell
go build -trimpath -tags production -o cutroom-cli.exe .
.\cutroom-cli.exe setup
.\cutroom-cli.exe doctor
go build -trimpath -tags production -ldflags="-H windowsgui" -o Cutroom.exe .
.\Cutroom.exe
```

**Already serving Qwen4 locally?** Set `CUTROOM_URL` to your HTTP loopback API base such as `http://127.0.0.1:8080/v1` and `CUTROOM_MODEL` to its exact Qwen4-35B model ID. Point `CUTROOM_WHISPER` at the speech model or use `off` for visual-only edits. Skip setup and run `doctor` to test real image input.

### Build an installer

Run `./scripts/bundle.sh` in Bash on the target platform. The installer lands in `bin/release`. For a noninteractive install, pass `-yes -no-launch` to the executable. System package managers may still request authentication. The installer verifies the new app before moving the previous version aside. It leaves your projects in place.

## Command line

Build a terminal binary with `go build -tags production -o cutroom .` or use the executable inside the Mac bundle. Put flags before the movie or project path.

```sh
# Plan and render in one run
./cutroom edit -seconds 55 -out ./flight \
  -brief "Explain the failed launch, then show the successful flight." flight.mov

# Reopen the edit or render another version without calling Qwen again
./cutroom studio ./flight
./cutroom render -format portrait -music score.wav ./flight

# Stop after planning so you can review the timeline first
./cutroom plan -seconds 30 -whisper off -out ./surf surf.mp4
```

By default, projects live in a **Cutroom** folder beside the movie. Keep the original in place. Cutroom stores the source path, timed words, frame stills, waveform, decisions and settings locally. Each dated export contains `cut.mp4`, the edit and finish settings, a quality report and optional SRT captions. The MP4 also carries a selectable subtitle track when captions are enabled.

| Shortcut | Action |
| --- | --- |
| Space / M | Play or pause / mute preview |
| ← / → | Step one frame |
| Shift + ← / → | Previous or next clip |
| S / Delete | Split at the playhead / remove the selected clip |
| ⌘ or Ctrl + Z / Shift + Z | Undo / redo |
| ⌘ or Ctrl + O / N / E | Open / new cut / export |

## What to check before publishing

Cutroom edits a single SDR video and the first audio stream. Sequence playback uses the original sound. Check the final mix in the **Export** view. Review names, technical terms, sentence boundaries and crop placement. A length target is approximate because the editor prefers whole phrases. Very fast action can fall between samples.

The [design notes](docs/design.md) cover model revisions, memory use, timing, repeatable tests and current limits. [Security notes](SECURITY.md) describe local files and model trust.

## License

Cutroom’s source code is available under the [MIT license](LICENSE). Model weights, runtimes, input media and imagery retain their respective terms. The screenshot illustrates the software using [NASA imagery](https://www.nasa.gov/nasa-brand-center/images-and-media/). NASA does not endorse Cutroom.
