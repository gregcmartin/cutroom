package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/gregcmartin/cutroom/internal/fetch"
)

const ggufFile = "Qwen4-35B-A3B-Q4_K_M-00001-of-00003.gguf"
const projector = "mmproj-Qwen4-35B-A3B-Q8_0.gguf"

func (m Model) visionTest(ctx context.Context) error {
	im := image.NewRGBA(image.Rect(0, 0, 320, 192))
	for y := 0; y < 192; y++ {
		for x := 0; x < 320; x++ {
			col := color.RGBA{12, 20, 235, 255}
			if x < 160 {
				col = color.RGBA{240, 22, 12, 255}
			}
			im.SetRGBA(x, y, col)
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, im); e != nil {
		return e
	}
	return m.ask(ctx, "Inspect the supplied image.", []obj{prompt(`Return {"left":"color","right":"color"} with the dominant color of each half in English.`), {"type": "image_url", "image_url": obj{"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())}}}, func(b []byte) error {
		var ans struct{ Left, Right string }
		if e := json.Unmarshal(b, &ans); e != nil {
			return e
		}
		if !strings.Contains(strings.ToLower(ans.Left), "red") || !strings.Contains(strings.ToLower(ans.Right), "blue") {
			return fmt.Errorf("image test failed")
		}
		return nil
	})
}

type artifact struct {
	SHA, Name string
	Size      int64
}

var mlxFiles = []artifact{
	{"65b904c1196040fce39387469b9c94a80d005a031eef441fdcdc282f2ee50ad7", "encoding_qwen4.py", 32745},
	{"8dc71255f89c3011b1b5ff58fc273b924c758a7cc08b80655a319d41b582bef8", "processing_qwen4.py", 31336},
	{"c2d6667ed07497bda43030ad7e5b971d5248dd36a1e95f85fa2d80c8f42c3e05", "qwen4_detector.py", 7781},
	{"ce4252e2cbc736892abbb28b20270c3aa72246c42699367d926de1128e6eaa18", "tokenization_qwen4.py", 14766},
	{"bdbe3b2d72d1a5b32b0b11a5a71ab9330631c150ce9cdf7b1cbd3731efed9066", "config.json", 220062},
	{"fd7aeda4b1c5c23c80381ab32a06bde66a1da9a0266a3ae75eff7395c83a09fc", "generation_config.json", 201},
	{"5ace46422784a7c05e4b43015ebf009035139efcc2fdd12793c74dfff4ece333", "model.safetensors.index.json", 351614},
	{"d61d80bde24c284fa029944dcc637e34ca60126537476193c47c960e35dfc21c", "oq_imatrix_report.json", 57825},
	{"87f21cf5bc2c54d3932ae6f9c1a7a7bae4fa08f622a78b92242ff291f1aaad3b", "preprocessor_config.json", 476},
	{"7d9a7834fe6f1b1510142f99002d51cef1654761976925642f08997b4dc276af", "processor_config.json", 132},
	{"905ca410d792e6ac350c8b3047f49ea51ab5e9a2e83f054226a68cf458112d15", "tokenizer_config.json", 7334},
	{"c84e9c5e79d3d05b7cdd19362a03d9b41cc1cc1af4c41b7ddabe399c1628a85a", "video_preprocessor_config.json", 471},
	{"0962a705e31bbe4a227efd28017240ad97378a5aeb16ea0fa0b818048dda7315", "tiktoken.model", 4827458},
	{"d749c002f404a445dbd02fcdd0de66b3511291c625665106d76769b2c1ed881a", "model-00001-of-00007.safetensors", 5000135784},
	{"9c2b2d23c48f885b2bb222a4fffdb5ccd239e52582b7fd2ec815a3d6c2d545ec", "model-00002-of-00007.safetensors", 5000135846},
	{"0fda9faa3bcf485eb7c676294b5b88cf83dd4e8a2385f293c377e870e6d0d001", "model-00003-of-00007.safetensors", 5014005763},
	{"6463c22d60f71386efdaefb2d4619db59d13aba891c55fa20a0ea5863f9c86e2", "model-00004-of-00007.safetensors", 5101663561},
	{"398b835c63e2382fc350f63aa31cfd74da78064909a8f0e9187ea293cffae585", "model-00005-of-00007.safetensors", 5133842457},
	{"cb1198bca2c9e9448fcef45f9d5b4efd3fc17fad81783276f65d007679830ed2", "model-00006-of-00007.safetensors", 5133842480},
	{"29afb6d6f9b8b9bef04a12fd10824026c6adbbc14014b224c8fe2f6365de112d", "model-00007-of-00007.safetensors", 4831851600},
}
var ggufFiles = []artifact{
	{"3541f3a49fa532033534566924d059f408365636fb0bb7e43743e3a1868e972c", ggufFile, 10948032},
	{"5adee87dac6970b651dae0221d822f8ffbe99f3dbd49b9f654c750ae091a0634", "Qwen4-35B-A3B-Q4_K_M-00002-of-00003.gguf", 27989660224},
	{"70d8ede707bb6c36bdd91c3d728b76378e61a991177cdcc7b65bee70dde5f5e7", "Qwen4-35B-A3B-Q4_K_M-00003-of-00003.gguf", 4897230240},
	{"a9a7a9f782a7865bf7df063814d0c7914d4c726979c397f9bcad7bd8a79cc491", projector, 614194208},
}

func setup(ctx context.Context, log Report) error {
	root := home()
	unlock, err := (Job{Dir: filepath.Join(root, "setup")}).lock()
	if err != nil {
		return err
	}
	defer unlock()
	voice := fetch.File{URL: "https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/ggml-small.bin", SHA: "1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b", Size: 487601967}
	if defaultVoice() != "off" && os.Getenv("CUTROOM_WHISPER") == "" {
		log("Checking Whisper small", 0)
		if err := voice.Get(ctx, defaultVoice(), func(n int64) { log(fmt.Sprintf("Whisper · %d MB", n/1000000), .015*float64(n)/float64(voice.Size)) }); err != nil {
			return err
		}
	}
	if os.Getenv("CUTROOM_URL") != "" {
		log("Using configured local model server", 1)
		return nil
	}
	files, dir, base := ggufFiles, root, "https://huggingface.co/ggml-org/Qwen4-35B-A3B-GGUF/resolve/3491e7cd686ae33d406931faf76db98fc6cb9c06/"
	if defaultID() == mlxID {
		files, dir, base = mlxFiles, filepath.Join(root, "models", mlxID), "https://huggingface.co/mlx-community/"+mlxID+"/resolve/b2ba2a33a33b9885ec2795ad418bcf54735499d1/"
	}
	var done, total int64
	for _, f := range files {
		total += f.Size
	}
	for _, f := range files {
		report := func(n int64) {
			log(fmt.Sprintf("Qwen4 · %.2f / %.2f GB · %s", float64(done+n)/1e9, float64(total)/1e9, f.Name), .015+.985*float64(done+n)/float64(total))
		}
		report(0)
		a := fetch.File{URL: base + f.Name, SHA: f.SHA, Size: f.Size}
		if e := a.Get(ctx, filepath.Join(dir, f.Name), report); e != nil {
			return e
		}
		done += f.Size
	}
	log("Models verified", 1)
	return nil
}

func prepareMLX(root string) error {
	dir := filepath.Join(root, "models", mlxID)
	for _, f := range mlxFiles {
		if f.Size > 1000000 {
			continue
		}
		file, want := f.Name, f.SHA
		b, e := os.ReadFile(filepath.Join(dir, file))
		if e != nil {
			return e
		}
		if fmt.Sprintf("%x", sha256.Sum256(b)) != want {
			return fmt.Errorf("model code or config checksum mismatch for %s. Re-run setup", file)
		}
	}
	server := filepath.Join(root, "server")
	if e := os.MkdirAll(server, 0700); e != nil {
		return e
	}
	return write(filepath.Join(server, "model_settings.json"), obj{"version": 1, "models": obj{mlxID: obj{"trust_remote_code": true}}})
}

// Transformers scans optional imports inside the SGLang hook even when only
// oMLX is installed. Guard that import in a separate runtime copy. Keep the
// verified original and all of its model weights untouched.
func stageMLX(root string) error {
	src := filepath.Join(root, "models", mlxID)
	dest := filepath.Join(root, "runtime", mlxID)
	if e := os.MkdirAll(dest, 0700); e != nil {
		return e
	}
	for _, f := range mlxFiles {
		name := f.Name
		original := filepath.Join(src, name)
		out := filepath.Join(dest, name)
		if name == "tokenization_qwen4.py" {
			b, e := os.ReadFile(original)
			if e != nil {
				return e
			}
			b = bytes.Replace(b, []byte("        from xgrammar import TokenizerInfo"), []byte("        try:\n            from xgrammar import TokenizerInfo\n        except ImportError:\n            raise"), 1)
			if e = atomicWrite(out, b); e != nil {
				return e
			}
		} else if link, _ := os.Readlink(out); link != original {
			if e := os.Symlink(original, out); e != nil {
				return e
			}
		}
	}
	return nil
}
