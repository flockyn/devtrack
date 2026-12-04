# DevTrack landing page and installers

This folder is served by GitHub Pages at [flockyn.github.io/devtrack](https://flockyn.github.io/devtrack).

## Files

- `index.html`: the landing page, built with Tailwind CSS.
- `404.html`: sends unknown paths back to the landing page.
- `logo.svg`: the logo and favicon.
- `install.sh`: installer for Linux and macOS.
- `install.ps1`: installer for Windows.
- `*_test.go`: tests that run both installers against a fake release server.

## Installers

```bash
curl -fsSL https://flockyn.github.io/devtrack/install.sh | bash
```

```powershell
iwr https://flockyn.github.io/devtrack/install.ps1 | iex
```

They download `devtrack_<os>_<arch>.tar.gz` (`.zip` on Windows) and `checksums.txt` from the
[latest release](https://github.com/flockyn/devtrack/releases), check the SHA-256, and install the `devtrack` binary:
to `/usr/local/bin` on Linux and macOS (with sudo only if that folder isn't writable), and to `$HOME\.devtrack\bin`
on Windows, which is added to your user PATH. No GitHub token is needed.

Options, as environment variables:

| Variable                | Default                                         | Meaning                              |
|-------------------------|-------------------------------------------------|--------------------------------------|
| `DEVTRACK_VERSION`      | latest                                          | version to install, such as `v0.1.0` |
| `DEVTRACK_INSTALL_DIR`  | `/usr/local/bin`, `$HOME\.devtrack\bin`         | folder for the binary                |
| `DEVTRACK_REPO`         | `flockyn/devtrack`                              | GitHub repository to download from   |
| `DEVTRACK_DOWNLOAD_URL` | `https://github.com/$DEVTRACK_REPO/releases`    | base URL of the releases             |

`DEVTRACK_DOWNLOAD_URL` expects GitHub's layout: `<url>/latest/download/<file>` and
`<url>/download/<tag>/<file>`, so a mirror or a local file server can stand in for GitHub.

## Testing

```bash
go test ./docs/
```

The PowerShell tests run when `pwsh` (or Windows PowerShell on Windows) is installed and are skipped otherwise. CI
also runs ShellCheck on `install.sh` and PSScriptAnalyzer on `install.ps1`.
