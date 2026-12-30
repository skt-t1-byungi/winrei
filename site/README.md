# WinRei website

One static page in English (`index.html`) and Korean (`ko/index.html`). There is
no build step and nothing is loaded from other servers.

```sh
python3 -m http.server -d site 4173
```

Then open <http://localhost:4173/>.

## Change something

- **Download links:** the source preview points to the two build sections
  of `CONTRIBUTING.md`. The [release workflow](../packaging/README.md)
  replaces both pairs of links and the text between the distribution markers
  in both pages and the agent guide. Preview a candidate with
  `go run ./packaging/release v0.1.0-alpha.1 /tmp/winrei-site` from the
  repository root. Choose a new output directory.
- **AI setup:** [install.md](install.md) is the agent guide. Serve it as
  Markdown at `/install.md` from the site root. Keep links inside it absolute.
  The [English](../README.md#set-up-with-ai) and [Korean](../README.ko.md#ai로-설치하기)
  READMEs and the static pages use a short request followed on the next line
  by `https://winrei.byungi.dev/install.md`. With JavaScript, the prompt uses
  the current site's guide link. Check both languages, including a preview
  on a local port, with clipboard access allowed and denied.
- **Text:** the two pages are written separately, not translated line by line.
  Change a fact in both.
- **A title:** build the title font again, because it holds only the characters
  that the titles use. The script says where to get the source font.

  ```sh
  uv run site/fonts/build.py PATH_TO_SOURCE_FONT
  ```

- **Tone:** the page introduces the product. Say what the reader gets, in plain
  sentences.
- **Pictures:** the agent on the Mac is ink and the sample app on the PC is white,
  in every scene, with one cut corner. Red is only for small marks.
- **The two windows with the code** follow the real apps (`pairing_windows.go` in
  `internal/host/hostui` and `code()` in `internal/macui/window.go`), cut down to
  the number and where it goes. Keep it that way: on a laptop the title, both
  windows and the list below them fit on one screen. Sizes are in `--p`, one pixel
  of the apps. All names and codes in them are samples.
- **`img/machines*.webp`, `img/joint-*.webp` and `img/cable-*.webp`** were drawn
  with Codex image generation, then cut out of their white background. The text on
  the screens is live HTML. With a new drawing, change `--box` in `style.css`,
  which says where each screen is, and the `.pulse` paths in both pages, which
  follow the cable.
- **The connector** has no separate picture of its closed state. Its two halves and
  its hook, used twice, are the whole drawing, so moving and closed always match.
- **Motion:** nothing flies across the page. A signal runs along the line between
  the two machines, and where it arrives something is read, locked or put together
  in its place: the picture on the Mac, the six digits, the repaired window, the
  changed files and the cable. A scene shows the moment before, plays once and keeps
  its result. The first one starts when the PC is in view, which must hold on a
  laptop that is 720 px high. Most times are in the motion block at the end of
  `style.css`. `page.js` starts the scenes, reads the digits and puts the windows
  together, so change a time there too. Let one thing lead at a time, let every move
  start at once and end softly (`--ease`), and don't add flashes.
- **What never stops:** the sound in the recorder, its clock and the two waves. The
  pause button in the first scene stops all three, so keep it for as long as
  anything loops. The picture on the Mac stands still, because it is a picture.
- **Nothing is tied to the scroll position,** because that stutters. What comes into
  view moves once, in its own time (`meet()` in `page.js`).
- **The bar** is tall and open at the very top. As soon as the page moves it gets
  lower by itself and draws a line, so that a title passing under it has an edge
  (`.dense`). It only looks lower: its place in the page stays the same, so nothing
  jumps. The line must not follow the scroll position.
- **The hexagon field** is the one of the apps (`Cells` in
  `internal/design/design.go`), three times as large. Keep its size and shape the
  same as in the apps. At rest it is faint, lies in another place in each part
  (`--at` and `--fade`), starts in the middle of a cell and ends before the next
  part. Two parts that touch must not both show it at their border.
- **The light on the field** follows the pointer like a sticky drop: three bodies on
  springs that stretch when the pointer hurries and snap together when it stops. It
  stays in the part under the pointer, is uneven at its edge, cools at another pace
  in each place and gives way to text. One more light spreads when a scene is done.
  Keep the contrast low.
- **Without scripts,** or when the reader prefers less motion, every part shows its
  finished state and nothing loops.
- **Size:** the page stops growing at 1480 px, and wider screens get wider
  margins. Give anything sized in `vw` an upper limit.
- **`img/review-*.webp`** is the conflict screen of the Mac app, drawn by its UI
  code with made-up files.

## Before it goes public

- Wait for the owner's publication decision in [#24](https://github.com/skt-t1-byungi/winrei/issues/24).
  Check the repository and guide links from a signed-out browser before publishing.
- When the installers are available, verify the actual `WinRei.dmg` and
  `WinRei-Setup.exe` links. Update both pages, both READMEs and the installation
  guide together. Include the signing status and any required notices.
- Verify the canonical and language links on `https://winrei.byungi.dev`.
  Check that `/install.md` returns the guide without signing in. Add an image
  for link previews.
- Compare the setup steps, requirements and access section with the installation
  guide and `SECURITY.md`.
