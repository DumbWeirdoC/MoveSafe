<p align="center">
  <img src="docs/movesafe.svg" alt="MoveSafe previews a folder change from D:\Studio to E:\Archive" width="100%">
</p>

<p align="center">
  <a href="https://github.com/DumbWeirdoC/MoveSafe/actions/workflows/test.yml"><img alt="Windows and Linux tests" src="https://github.com/DumbWeirdoC/MoveSafe/actions/workflows/test.yml/badge.svg"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-117b79?style=flat"></a>
  <img alt="Go 1.25 or newer" src="https://img.shields.io/badge/Go-1.25%2B-117b79?style=flat">
  <img alt="No third-party Go dependencies" src="https://img.shields.io/badge/Go_dependencies-0-14343e?style=flat">
  <img alt="Runs locally" src="https://img.shields.io/badge/runs-locally-13765c?style=flat">
</p>

<p align="center">
  <b><a href="https://github.com/DumbWeirdoC/MoveSafe/releases/latest">Download for Windows</a></b> ·
  <a href="#try-it-in-two-minutes">Try it</a> ·
  <a href="#read-the-report">Read the report</a> ·
  <a href="#command-line">CLI</a> ·
  <a href="#build-from-source">Build</a>
</p>

You move a project to another drive. The files arrive intact. Then a launcher opens the old folder, a build script looks for a missing tool, and your app loses its icons.

**MoveSafe finds those references while you still have both paths in front of you.** Preview the move, check dependencies, and repair individual text references after you move the folder yourself.

<p align="center">
  <img src="docs/inspector.png" alt="Actual MoveSafe preview with three path updates, two external dependencies and a missing asset" width="100%">
  <br><sub>A live scan of a sample project and a separate launchers folder on Linux.</sub>
</p>

## Start on Windows

1. Download `MoveSafe-windows-x64.zip` from [Releases](https://github.com/DumbWeirdoC/MoveSafe/releases/latest). Extract it **outside** the project you intend to move.
2. Run `MoveSafe.exe` as your regular user. Keep the console open. If your browser doesn't open automatically, use the local link in the console.
3. Choose **Before move**. Enter the original folder and its full future location, including the folder name. You can type a destination that doesn't exist yet.
4. Optionally add a separate folder such as your Desktop under **Also scan**. Click **Preview move** and review the findings. **Export JSON** saves a copy of the report.
5. Move the folder yourself in Explorer. Keep the original and destination fields unchanged. Choose **After move** and click **Scan destination**.
6. Select the references you want to update. Check the exact paths in **Review repairs**, then choose **Back up and repair**. Use **Backups → Undo** to restore a whole file.

The power button stops the local server. Closing the browser tab alone leaves the process running. You can also press `Ctrl+C` in the console.

> [!TIP]
> Use **Also scan** for a folder *outside* your project. A shortcut on your Desktop can point into your project even when the project itself contains no absolute paths.

## Try it in two minutes

Create a disposable example in PowerShell. These commands create a fresh folder under your temporary directory and write two small files.

```powershell
$demo = Join-Path $env:TEMP ("MoveSafe-" + [guid]::NewGuid())
$old = Join-Path $demo "Studio"
$new = Join-Path $demo "Archive"
New-Item -ItemType Directory -Path $old | Out-Null
Set-Content -Path (Join-Path $old "intro.txt") -Value "Hello" -Encoding UTF8
@{ intro = (Join-Path $old "intro.txt") } | ConvertTo-Json |
    Set-Content -Path (Join-Path $old "config.json") -Encoding UTF8
$old
$new
```

Paste the two printed paths into **Before move**. You should see a proposed update in `config.json`. Then, in the same PowerShell window, move just the demo folder.

```powershell
Move-Item -LiteralPath $old -Destination $new
```

Switch to **After move**, scan again and apply the one repair. Open `config.json` to see the new path. Try **Undo** and compare it with the original.

## Read the report

| Finding | What it means | Next step |
|---|---|---|
| **Update path** | A quoted literal points inside the original folder and the corresponding target exists. | Review it in After move mode. |
| **External** | A path in the project points outside it. A relative path may leave the project. | Check whether that resource will still be reachable. |
| **Missing** | The expected target is absent, inaccessible or behind a link. | Check the target before editing. |
| **Shortcut** | A Windows `.lnk` contains a local target that deserves attention. | Verify the target in Shortcut Properties. |
| **Manual review** | A path is unquoted, relative, noncanonical or has special characters. | Inspect the line and edit it yourself. |

### What gets scanned?

- UTF-8 scripts and configuration files including `.bat`, `.cmd`, `.ps1`, `.py`, `.json`, `.ini`, `.toml` and `.yaml`. The [scanner](scan.go) contains the full extension list.
- Native absolute paths, including slash-separated and double-backslash Windows forms. Parent-relative references beginning with `../` or `..\` are interpreted from the containing file.
- Local Windows shortcut targets stored in **LinkInfo**. The reader parses bytes directly. It never opens the shortcut in the shell.
- The selected project and one optional disjoint search folder. Only references back into the original folder are relevant in the extra folder.

<details>
<summary><b>Limits and false positives</b></summary>

MoveSafe matches path literals. It cannot infer runtime working directories or intent. Examples and comments may look like active references. Review every proposed edit, including paths in source code where escaping matters.

The scanner skips symlinks, Windows reparse points, common generated directories, unsupported formats, binary text, non-UTF-8 text and files over 2 MiB. It skips lines over 64 KiB and ignores path candidates over 4,096 bytes. It stops at 50,000 inspected files or 5,000 findings. Scan notes include the first 50 skip explanations. Unsupported extensions are outside the file count.

Registry entries, mapped path aliases, network shares, variable expansion, concatenated strings, embedded databases, shortcut arguments and some legacy shell links are outside its scope. A clean report cannot establish that an entire application is portable. Check collisions and test the moved application before retiring your original copy.

</details>

## Recovery and privacy

**Preview is read-only.** Only a reviewed selection from an After move scan can change text files. A separate backup is saved for each affected file, including selected files in the extra folder. Close editors and stop processes that might modify those files before applying repairs.

- The scanner checks file contents against the scan using SHA-256 and checks target availability again. It writes through a temporary file in the same directory.
- Each file is handled independently. If one file fails, other files may already have changed. Check the result and the backup list.
- Undo verifies the backup and checks that the current file still matches the repaired content. If you have edited it since, keep your newer work and merge manually.
- On Windows, backups live under `%LOCALAPPDATA%\MoveSafe\movesafe-backups`. Other platforms use the user configuration directory. The `.bak` files contain the original bytes. Metadata pairs each backup with its path. Keep this folder private. Backups remain on disk after undo.
- File replacement preserves basic permission bits where supported. Custom ACLs, timestamps, hard links and alternate data streams may change. Work on trusted local folders and keep an independent backup for important data.

The interface binds to `127.0.0.1` on a random port and uses a per-launch access token. The app bundles its own assets. No cloud account, external web service or analytics are required. Keep the launch URL private. Reports include local paths and may reveal sensitive names.

## Command line

Supply paths to print a JSON report to standard output. The CLI only scans.

```powershell
.\MoveSafe.exe -from "D:\Studio" -to "E:\Archive" -extra "$HOME\Desktop"
.\MoveSafe.exe -from "D:\Studio" -to "E:\Archive" -after
```

Omit the paths to start the UI. Use `-no-browser` to print the local URL without launching a browser.

## Build from source

Use Go 1.25 or later. No Node.js, package installer or external Go modules are needed.

```sh
git clone https://github.com/DumbWeirdoC/MoveSafe.git
cd MoveSafe
go test ./...
go vet ./...
go build -trimpath -buildvcs=false -ldflags="-s -w" -o MoveSafe.exe .
```

On Windows, `build.cmd` runs tests and builds the executable. On Linux and macOS, use `go run .` to start the local interface. The optional folder picker uses Windows PowerShell, Zenity or AppleScript on macOS. You can always type paths directly.

| Source | Responsibility |
|---|---|
| [scan.go](scan.go) | Folder validation, file selection, path matching and classification |
| [shortcut.go](shortcut.go) | Local shell link reader |
| [repair.go](repair.go) | Selected replacements, integrity checks and backup history |
| [main.go](main.go) · [web/](web/) | Local HTTP interface, CLI and embedded client |
| [Tests](movesafe_test.go) · [Windows integration](shortcut_windows_test.go) | Repeatable checks with temporary files |

Found a path MoveSafe missed? [Open an issue](https://github.com/DumbWeirdoC/MoveSafe/issues/new) with a small sanitized example, your operating system and the expected result. Please remove private paths and credentials first.

## License

MoveSafe is available under the [MIT License](LICENSE).
