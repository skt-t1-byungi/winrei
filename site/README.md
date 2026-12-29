# WinRei website

One static page in English (`index.html`) and Korean (`ko/index.html`). There is
no build step and nothing is loaded from other servers.

```sh
python3 -m http.server -d site 4173
```

Then open <http://localhost:4173/>.

## Change something

- **Downloads:** the buttons point to `WinRei.dmg` and `WinRei-Setup.exe` in the
  latest GitHub release, so a new release needs no change here. The other links
  open the documents on `main`.
- **Text:** the two pages are written separately, not translated line by line.
  Change a fact in both.
- **A title:** build the title font again, because it holds only the characters
  that the titles use. The script says where to get the source font.

  ```sh
  uv run site/fonts/build.py PATH_TO_SOURCE_FONT
  ```

- **Tone:** the page introduces the product. Say what the reader gets, in plain
  sentences.
- **Pictures:** windows on the Mac are ink and windows on the PC are white, in
  every scene, with one cut corner. Red is only for small marks.
- **`img/machines*.webp`, `img/joint*.webp` and `img/cable-*.webp`** were drawn
  with Codex image generation, then cut out of their white background. The text on
  the screens is live HTML. With a new drawing, change `--box` in `style.css`,
  which says where each screen is, and the `.pulse` paths in both pages, which
  follow the cable.
- **Motion:** `page.js` runs the first scene from the times in `story()`. The
  other parts play once, when they come into view. Endless motion stops off screen
  and with the pause button. Without scripts, or when the reader prefers less
  motion, every part shows its finished state.
- **Size:** the page stops growing at 1480 px, and wider screens get wider
  margins. Give anything sized in `vw` an upper limit.
- **`img/review-*.webp`** is the conflict screen of the Mac app, drawn by its UI
  code with made-up files.

## Before it goes public

- Publish the release with files of exactly those two names. GitHub leaves
  pre-releases out of `latest`, so it must be a normal release.
- Make the repository public and merge the installation, troubleshooting and
  security documents. Until then the links to them end in an error.
- Add the final address: `canonical`, absolute `hreflang` links and an image for
  link previews.
- Compare the setup steps, requirements and access section with the installation
  guide and `SECURITY.md`.
