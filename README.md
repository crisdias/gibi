# Gibi

Gibi is a self-hosted comic reader for one person using several devices. Open a CBZ or CBR in a browser, read a few pages on a tablet, then pick up on a laptop. The server saves the last page you viewed in SQLite.

![Gibi’s library split diagonally between light and dark themes, with Pepper&Carrot open to The Healer.](docs/screenshots/library.jpg)

[Light theme](docs/screenshots/library-light.jpg) · [Dark theme](docs/screenshots/library-dark.jpg)

*Demo library featuring [Pepper&amp;Carrot](https://www.peppercarrot.com/) by David Revoy and contributors, licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). [Artwork and episode credits](docs/screenshots/credits.md).*

The interface supports Brazilian Portuguese and US English. Gibi follows your browser’s preferred languages and falls back to English. Use the flag next to the theme switch to save a choice in this browser. The interface ships inside the Go binary and needs no separate frontend build or external metadata service.

## Quick start with Docker Compose

Install Docker with Compose v2. Set `GIBI_LIBRARY` to an existing directory containing at least one CBZ or CBR. The container runs as UID and GID 10001 and needs permission to traverse the directories and read the archives.

```sh
git clone https://github.com/crisdias/gibi.git
cd gibi
printf 'GIBI_LIBRARY=%s\n' "$HOME/Comics" > .env
docker compose up -d --build
docker compose ps
```

Open [http://127.0.0.1:18459](http://127.0.0.1:18459). Compose builds the image locally. Gibi scans in the background. The health check needs an accessible book and may take a few minutes during the first scan. Use `docker compose logs --tail 50 gibi` to check progress.

The [Compose file](docker-compose.yml) mounts the library at `/comics` read-only and keeps SQLite, reading progress and thumbnails in a named volume at `/data`. The [Dockerfile](Dockerfile) includes the web UI and runs as a non-root user. A separate Go installation is only needed for the native build.

| Optional .env setting | Default | Purpose |
| --- | --- | --- |
| `GIBI_LIBRARY` | `./comics` | Existing library folder on the Docker host |
| `GIBI_PORT` | `18459` | Host port on 127.0.0.1. Choose a free port if you also run the native service. |
| `GIBI_HOST` | `127.0.0.1:<host port>` | Additional accepted Host header for a private reverse proxy |

After changing `.env`, run `docker compose up -d` again. To update a clean checkout, run `git pull --ff-only` and `docker compose up -d --build`. Stop with `docker compose down`. The volume survives that command. **Adding `--volumes` deletes the catalog and reading progress.** Keep the same Compose project name to reuse the volume.

## Contributing a translation

1. Copy [locales/en-US.json](locales/en-US.json) to a file named after your BCP 47 language tag, such as `locales/fr-FR.json`. Set `name` to the language’s own name, such as `Français (France)`.
2. Translate the values under `messages`. Keep the keys and placeholders such as `{page}` and `{total}`. You can reorder placeholders. Use plain text only.
3. For plurals, include `other` and the forms your language needs from `zero`, `one`, `two`, `few` and `many`. Gibi uses the browser’s `Intl.PluralRules`. A supplied `zero` also applies to an exact count of 0.
4. Optionally add a matching SVG, such as `locales/fr-FR.svg`, with a 24 × 16 view box and no scripts or external resources. Without an SVG, the picker displays the language tag.
5. Run `go test ./...` and rebuild Gibi, or run `docker compose up -d --build`. The build discovers translations automatically. Check the library, issue menu and reader in your language, then submit a pull request with the new files.

## Native build

Install the Go toolchain specified in [go.mod](go.mod) or a newer compatible version. Put at least one CBZ or CBR in your library, then run the following commands from a shell on Linux or macOS.

```sh
git clone https://github.com/crisdias/gibi.git
cd gibi
go test ./...
go build -o gibi .
export GIBI_LIBRARY="$HOME/Comics"
mkdir -p data
cd data
../gibi
```

Open [http://127.0.0.1:18459](http://127.0.0.1:18459). The first scan runs in the background. Refresh the library once the scan finishes. Gibi checks for changes every 30 minutes.

To build the catalog without starting the web server, run `../gibi indexar` from the same data directory with the same environment.

## Read on a tablet or laptop

Native builds default to loopback. The image sets `GIBI_LISTEN=0.0.0.0:18459` inside its container, and Compose publishes the port only on host loopback. To use it from other devices, put an HTTPS reverse proxy on the same machine and restrict access to trusted devices, for example through a private VPN. **Anyone who can reach the reader can view the library and change the shared reading position.** Gibi has no login screen or separate user accounts.

Set `GIBI_HOST` to the hostname the proxy passes in the HTTP Host header, including a nonstandard port if needed. For example, use `GIBI_HOST=comics.example.org` for `https://comics.example.org`. Preserve the original Host header and proxy the root path to `http://127.0.0.1:18459`. Keep the proxy private. The host check alone does not authenticate readers.

## Reader controls

The library follows your device’s appearance until you choose a theme with the sun and moon switch. Each browser remembers the choice. The reader always uses a dark background.

Select the Gibi logo to open the home page with an empty search. Use Back to return to the previous series or search.

Use your browser’s Back and Forward buttons to move between the library, a series and the reader. Opening a book from the home page takes you straight back there when you close it. Page turns and zoom changes stay within the same history entry. Reloading a book opens its last saved page.

- Choose **Página inteira** to fit the whole page, **Largura** to fit the width, or **Altura** to fit the height. Each browser remembers its own selection.
- Tap the sides or use the left and right arrow keys to turn pages. Tap the center to hide or show controls.
- Pinch to zoom up to 5× and drag to pan. Pinch back to within 8% of the original fit or tap the percentage button to restore it.
- Use the page number field to jump to a page. Press Escape to return to the library.

If two devices try to save different positions, the reader offers to resume from the newer server position.

## Library and data

Set `GIBI_LIBRARY` to the folder containing your archives. It defaults to `comics` under the working directory. Gibi scans subfolders and shows one cover per series. Select a cover to browse its issues in natural filename order. Search matches both series names and individual filenames. The home page also shows unfinished books and the latest addition from each of the 12 most recently updated series.

The featured book uses its last saved page as background art. If your latest reading activity completes an issue, including through **Marcar como lida**, the home page suggests the next unfinished issue in that series. An unstarted issue previews page 10 when available and opens on page 1. A preview does not save progress. If there is no later unfinished issue in the same series, the home page features the most recently active unfinished book, when available. If the background page is unavailable, the card uses its gradient.

Use a folder per series, volume or crossover to keep its issues together. For example, `Orbit (vol. 2)/Orbit 007.cbz` and `Orbit (vol. 2)/Orbit Annual.cbz` appear together. For files at the library root or in generic folders such as `One-Shots`, Gibi checks the embedded `ComicInfo.xml` series, an optional local `komga.json` map of book IDs to series names in the data directory, and finally the filename. No external metadata service is contacted. Existing books without addition dates use file modification times.

Use the **…** menu below an issue to mark it as read or unread, view file details, or correct its series. Marking an issue unread clears its reading position. File details include the server path, size, format, page count and modification time. Anyone with access to the reader can see these details. Select **Editar série** to change the series or restore the automatic choice. Corrections are stored in SQLite and shared across devices. The original files and reading positions stay in place.

Gibi uses each archive filename as its issue title. It reads pages in natural filename order directly from the archives. Each uncompressed image is limited to 32 MiB.

The working directory (`/data` in Docker) contains `gibi.db` (catalog and reading progress) and `capas/` (regenerable JPEG thumbnails). Keep it separate from the library. Back up the database with SQLite's backup tool or stop the server before copying it. Book IDs depend on relative paths, so renaming or moving a file within the library changes its ID.

The optional [systemd user unit](gibi.service) expects the binary in `~/dev/gibi/gibi` and a writable `~/.local/share/gibi` directory. Set environment variables in a user service override. The library only needs read access.

`GET /health` returns HTTP 200 when the catalog has an accessible book and the scanner has reported no failure. An empty library returns HTTP 503.

## Credits

Vibe coded with Astra 6.3

## License

[MIT](LICENSE)
