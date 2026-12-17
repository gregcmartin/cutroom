# How Cutroom makes a cut

Cutroom separates judgments about the footage from decisions that require precise arithmetic. The model can choose a moment by ID and explain why. Go owns the source times, duration budget, file paths, FFmpeg arguments and output checks.

## From recording to sequence

1. **Find boundaries.** FFprobe reads the first video stream, rotation, duration and frame rate. FFmpeg makes a mono 16 kHz analysis track. [whisper.cpp](https://github.com/ggml-org/whisper.cpp) supplies word timestamps. Go groups short phrases with their neighbors and looks for low energy within 340 ms of each join. Simultaneous words share a cue. Long utterances can be split at punctuation, pauses or a time limit.
2. **Look across the recording.** The scanner samples three low-resolution frames per second. A grid of luminance values estimates change and contrast. In stretches without speech, large changes help place boundaries. For each candidate, Cutroom chooses a representative frame and adds a second one if the image changes enough. This avoids sending a long run of nearly identical frames to the model. [LongVU](https://arxiv.org/abs/2410.17434) and [Adaptive Keyframe Sampling](https://openaccess.thecvf.com/content/CVPR2025/papers/Tang_Adaptive_Keyframe_Sampling_for_Long_Video_Understanding_CVPR_2025_paper.pdf) informed this lightweight heuristic.
3. **Use the brief twice.** [QVHighlights](https://arxiv.org/abs/2107.09609) treats relevance to a query and highlight quality as related tasks. Here, Qwen4-35B sees the brief, dialogue and frames in groups of six. It describes each candidate, rates its value and estimates horizontal focus. A second pass constructs a rough sequence from these notes. Above 144 candidates, the director sees the four highest-rated moments from each of 36 consecutive groups. Every group gets a chance, including the end of a long shoot.
4. **Budget whole moments.** A bounded dynamic program keeps up to four paths per duration bin, rewarding useful footage, adjacent moments and the proposed opening and ending. If the draft is short, the editor reconsiders the wider shortlist. Qwen reviews up to ten timed options for context and chooses one. The editor rejects nonexistent IDs, overlaps and invalid times. For very short targets, a single complete phrase can exceed the budget.
5. **Render once per clip.** FFmpeg seeks to each original range. The renderer rounds cumulative edit positions to the output frame grid to avoid accumulating fractional-frame errors. Temporary MOV files hold H.264 and PCM. The final MP4 copies that video, with one AAC encode. Captions follow the new timeline. The optional music bed loops with fades and ducks against the program audio using [sidechain compression](https://ffmpeg.org/ffmpeg-filters.html#sidechaincompress).
6. **Check the file.** [Two-pass loudness normalization](https://ffmpeg.org/ffmpeg-filters.html#loudnorm) targets −16 LUFS and −1.5 dBTP before AAC encoding. These are product defaults. Cutroom decodes the encoded video and audio, measures the result and checks dimensions, duration and audio presence. It reports prolonged black or frozen frames, silence, high peaks and runtime misses. Verification checks the media file. A person should still check the story.

The source file remains in place. On interruption, retry the same command with the same project directory to reuse completed scans and validated batches. If planning completed, use **render**. A successful export is published by renaming its temporary directory. A second export gets a fresh dated folder.

## Model setup

[Qwen4-35B-A3B](https://huggingface.co/Qwen/Qwen4-35B-A3B) handles images, logging, selection and final review. Whisper small handles speech recognition. There is no second planning model.

| Runtime | Checkpoint selected by setup | Notes |
| --- | --- | --- |
| Apple silicon with oMLX | [MLX oQ4e MTP, b2ba2a3](https://huggingface.co/mlx-community/Qwen4-35B-A3B-oQ4e-mtp/tree/b2ba2a33a33b9885ec2795ad418bcf54735499d1) | The checkpoint includes a vision encoder. The name describes the weights. Cutroom does not force speculative decoding. |
| Linux, Windows and Intel Mac with llama.cpp | [GGUF, 3491e7c](https://huggingface.co/ggml-org/Qwen4-35B-A3B-GGUF/tree/3491e7cd686ae33d406931faf76db98fc6cb9c06) | Three Q4_K_M shards, Q8_0 vision projector, one slot and 32K context. |

The MLX tokenizer and image processor require model-supplied Python code. Cutroom checks its SHA-256 digests against the pinned revision, then enables it for that model inside its own oMLX settings. A runtime copy guards an optional SGLang-only XGrammar import that otherwise stops Transformers during startup. Original downloads and system oMLX settings stay separate. This is model runtime code. The editor is built in Go with embedded HTML, CSS and JavaScript.

| Environment variable | Purpose |
| --- | --- |
| `CUTROOM_HOME` | Model files, recent project list and server data. Defaults to `~/.cache/cutroom`. |
| `CUTROOM_URL` | Existing OpenAI-compatible loopback base URL ending in `/v1`. Setting it disables managed startup. Use a literal IP. |
| `CUTROOM_MODEL` | Exact model ID advertised by the server, containing Qwen4 and 35B. |
| `CUTROOM_KEY` | Optional bearer token for your own local endpoint. |
| `CUTROOM_WHISPER` | Custom whisper.cpp weight file or `off`. |

Without an override Cutroom checks `127.0.0.1:18841` and launches a server when needed. A server it starts is stopped after planning or the doctor check. It leaves an existing server running. On model failure, check `model.log` in the Cutroom home. If a movie can be decoded by FFmpeg but the webview cannot play it, use **Make playback copy**. Renders always read the original.

## Reproduce the sample

Download the narrated 1080p MP4 from [NASA’s Tour of the Moon 4K Redux](https://svs.gsfc.nasa.gov/4619/) and name it `tour.mp4`. With the models set up, run the following commands.

```sh
./cutroom edit -out ./moon -seconds 55 \
  -brief "A short lunar tour, highlighting Tycho crater and the Apollo 17 site. Keep the spoken narration coherent. Open on the Moon, explain each discovery completely, then close on one memorable human detail." tour.mp4
./cutroom studio ./moon
```

On the reference Apple silicon Mac, oMLX 0.8.6rc2, whisper.cpp 1.9.6 and FFmpeg 9.1 produced 45 candidates and a seven-clip cut. The source ran 296.97 seconds. The export ran 54.33 seconds at 1920 × 1080 and 30 fps, with −15.99 LUFS integrated loudness and −1.43 dBTP measured after encoding. Choices can vary between runs. The README shows the desktop app playing this file with the selected-moments filter on.

## Development

Run `go test -race ./...`, `go vet ./...` and `go mod verify`. The media tests generate temporary video and audio with FFmpeg. A local HTTP fixture exercises image requests, invalid model output, retry, caching and byte-range playback. No model download is needed for the tests. FFmpeg-dependent tests skip when the executable is missing.

The model sees sampled frames. It can miss quick events, misread text or misinterpret a scene. Focus is a static horizontal position per clip. Very long recordings take substantial time and scratch space. PQ and HLG movies need SDR conversion first.

## Installation and updates

The [release script](../scripts/bundle.sh) embeds an application built from this tree with its license notices. macOS uses a ZIP to preserve executable permissions. Windows installs the GUI and a separate console entry point under `%LOCALAPPDATA%\Cutroom`. Ubuntu installs under `~/.local/share/cutroom`. Mac bundles live in `~/Applications`.

The [installer](../installer/main.go) uses Homebrew on Mac and APT for Linux window and playback packages. Missing Windows and Linux inference binaries come from the upstream llama.cpp and whisper.cpp releases. Windows FFmpeg comes from Gyan’s essentials build. Private tools go under `tools` in the Cutroom cache. The two Linux inference runtimes use separate library paths because their ggml libraries can differ.

The downloader resumes partial files when the host supports ranges, hashes each artifact, then renames it into place. Setup rechecks cached downloads. If it reports a checksum error on an existing file, move that file aside and rerun setup. The installer runs the staged app's media and vision checks before switching versions. A successful update keeps a dated backup of the previous app beside the new install.

Hosted CI uses a loopback model fixture for installation and failed-update tests. Linux and Windows also extract and launch the pinned tool archives. A real model test requires running `doctor` on a machine with the weights and enough memory.
