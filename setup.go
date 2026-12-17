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
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
func setup(ctx context.Context, log Report) error {
	if _, e := exec.LookPath("hf"); e != nil {
		return fmt.Errorf("install the Hugging Face CLI (hf) for setup")
	}
	root := home()
	repo, rev, dir, include := "ggml-org/Qwen4-35B-A3B-GGUF", "3491e7cd686ae33d406931faf76db98fc6cb9c06", root, []string{ggufFile, strings.Replace(ggufFile, "00001", "00002", 1), strings.Replace(ggufFile, "00001", "00003", 1), projector}
	if defaultID() == mlxID {
		repo = "mlx-community/" + mlxID
		rev = "b2ba2a33a33b9885ec2795ad418bcf54735499d1"
		dir = filepath.Join(root, "models", mlxID)
		include = nil
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	log("Downloading local speech model", .03)
	if _, e := cmd(ctx, "hf", "download", "ggerganov/whisper.cpp", "ggml-small.bin", "--local-dir", root); e != nil {
		return e
	}
	f, e := os.Open(filepath.Join(root, "ggml-small.bin"))
	if e != nil {
		return e
	}
	digest := sha256.New()
	_, e = io.Copy(digest, f)
	f.Close()
	if e != nil || fmt.Sprintf("%x", digest.Sum(nil)) != "1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b" {
		return fmt.Errorf("speech model checksum failed")
	}
	log("Fetching "+repo, .08)
	_, e = cmd(ctx, "hf", append(append([]string{"download", repo}, include...), "--revision", rev, "--local-dir", dir)...)
	if e != nil {
		return e
	}
	log("Models installed", 1)
	return nil
}

func prepareMLX(root string) error {
	dir := filepath.Join(root, "models", mlxID)
	checks := map[string]string{
		"encoding_qwen4.py":              "65b904c1196040fce39387469b9c94a80d005a031eef441fdcdc282f2ee50ad7",
		"processing_qwen4.py":            "8dc71255f89c3011b1b5ff58fc273b924c758a7cc08b80655a319d41b582bef8",
		"qwen4_detector.py":              "c2d6667ed07497bda43030ad7e5b971d5248dd36a1e95f85fa2d80c8f42c3e05",
		"tokenization_qwen4.py":          "ce4252e2cbc736892abbb28b20270c3aa72246c42699367d926de1128e6eaa18",
		"config.json":                    "bdbe3b2d72d1a5b32b0b11a5a71ab9330631c150ce9cdf7b1cbd3731efed9066",
		"generation_config.json":         "fd7aeda4b1c5c23c80381ab32a06bde66a1da9a0266a3ae75eff7395c83a09fc",
		"model.safetensors.index.json":   "5ace46422784a7c05e4b43015ebf009035139efcc2fdd12793c74dfff4ece333",
		"oq_imatrix_report.json":         "d61d80bde24c284fa029944dcc637e34ca60126537476193c47c960e35dfc21c",
		"preprocessor_config.json":       "87f21cf5bc2c54d3932ae6f9c1a7a7bae4fa08f622a78b92242ff291f1aaad3b",
		"processor_config.json":          "7d9a7834fe6f1b1510142f99002d51cef1654761976925642f08997b4dc276af",
		"tokenizer_config.json":          "905ca410d792e6ac350c8b3047f49ea51ab5e9a2e83f054226a68cf458112d15",
		"video_preprocessor_config.json": "c84e9c5e79d3d05b7cdd19362a03d9b41cc1cc1af4c41b7ddabe399c1628a85a",
	}
	for file, want := range checks {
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
	files, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, f := range files {
		name := f.Name()
		if !f.Type().IsRegular() || strings.HasPrefix(name, ".") {
			continue
		}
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
