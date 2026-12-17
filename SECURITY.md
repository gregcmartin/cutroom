# Local data and security

Use trusted, self-contained media and project files. Projects contain absolute source paths, transcript text, scene descriptions, stills, audio envelopes and editing decisions. Keep those directories out of shared folders unless you intend to share the material.

The desktop app serves its interface and media from a random loopback port with a per-launch URL. It checks the host and the origin of write requests. Treat this URL as private while the app is running.

Model requests use HTTP on a literal loopback address with redirects and system proxies disabled. A server you configure receives sampled frames and dialogue and can log or forward them. Only use a server you trust. Setup downloads models from Hugging Face. The installer checks pinned SHA-256 digests for model files, private tool archives and the Homebrew installer script. System packages are managed by Homebrew or APT. See the [model runtime notes](docs/design.md#model-setup) for the pinned MLX code.

Report a security issue privately to the repository owner through GitHub. Include the affected commit and steps using synthetic footage. Omit original recordings, model logs with private data, credentials and local projects.
