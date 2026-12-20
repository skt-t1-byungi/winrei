# UI/UX design baseline

[Specification map](../README.md) · [Product contract](../spec/product.md) · [Copy and states](ux-copy.md)

**Status · design proposal.** These documents describe the agreed look and
wording for the Mac app, the Windows app and their CLI output. They come from
a mockup review, not from a running build. The behaviour contracts under
[spec/](../spec/) stay authoritative; if a design note conflicts with a
requirement, the requirement wins and the conflict is raised for a decision.

The visual direction is **C+ · Plugsuit White**: native macOS and Windows 11
controls, a white and pale-blue palette, one primary result per screen and a
small set of restrained Evangelion-inspired devices. Character art, franchise
names and official logos are never used.

## Read in this order

| Document | Answers |
|---|---|
| [c-plus.md](c-plus.md) | Final visual rules: lines, the level-1 plate, the red point, gray hatch, serif numerals, rulers, markings and the 4/8 spacing system. Overrides everything below where they differ. |
| [brand.md](brand.md) | Logo A (four panes), wordmark rule, 16 px menu bar and tray glyph states, icon set, status badges and the hierarchy rules. |
| [state-wording.md](state-wording.md) | Final state words and labels that settle earlier conflicts. |
| [ux-review.md](ux-review.md) | Hierarchy and usability review with the rules applied before rollout. |
| [ux-copy.md](ux-copy.md) | Korean copy, information hierarchy and CLI receipts per screen. Later documents above correct some strings. |
| [macos.md](macos.md) · [windows.md](windows.md) | Native chrome and control metrics. Use them for sizes and platform behaviour only; their colours and brand notes are superseded. |

## Assets

Standalone SVG and PNG files live in [assets/](assets/); its
[index](assets/README.md) lists each file. Glyphs and icons use
`currentColor`. The wordmark SVGs use `<text>`, so use the PNG wordmarks where
the exact letterforms matter.

| Folder | Contents |
|---|---|
| [assets/logo/](assets/logo/) | macOS and Windows app icons, colour and in-app marks, seven 16 px menu bar and tray glyphs, two wordmarks |
| [assets/icons/](assets/icons/) | 15 hairline icons on a 16 px grid |
| [assets/badges/](assets/badges/) | Eight state glyphs, each with a glyph-and-label chip |
| [assets/png/](assets/png/) | App icons at 512 and 128 px, wordmarks rendered with the web fonts |

![All brand assets](assets/assets-sheet.png)

## Screens

Static renders of the final boards at 1×. Headings such as `Mac-4-Ready` in
the documents above refer to these screens.

| Overview | |
|---|---|
| ![Overview](screens/01-main.png) | Identity, journey and open decisions |
| ![Symbol options](screens/02-symbol-options.png) | Four-pane mark and its uses |
| ![Device kit](screens/03-eva-kit.png) | Lines, plate, hatch, numerals, rulers and markings |

| Mac onboarding | |
|---|---|
| ![Mac 1](screens/04-mac-1-setup.png) | 1 · Connect tools |
| ![Mac 2](screens/05-mac-2-findpc.png) | 2 · Choose the PC |
| ![Mac 3](screens/06-mac-3-code.png) | 3 · Enter the code |
| ![Mac 4](screens/07-mac-4-ready.png) | 4 · Readiness check |

| Windows | |
|---|---|
| ![Windows install](screens/08-win-1-install.png) | Host installer |
| ![Windows pairing](screens/09-win-2-pair.png) | Pairing window and approval |
| ![Windows tray](screens/10-win-3-tray.png) | Tray flyout, normal and paused |

| Menu bar, CLI and exceptions | |
|---|---|
| ![Menu bar A](screens/11-menu-a.png) | Menu bar A · device first (recommended) |
| ![Menu bar B](screens/12-menu-b.png) | Menu bar B · run first |
| ![Menu bar states](screens/13-menu-states.png) | Seven glyph states |
| ![CLI A](screens/14-cli-a.png) | CLI receipt A · one line (recommended) |
| ![CLI B](screens/15-cli-b.png) | CLI receipt B · key–value |
| ![Conflict review](screens/16-ex-conflict.png) | Conflict review |
| ![Settings](screens/17-ex-settings.png) | Settings › Devices |

The live, editable canvas is the source for these renders; re-export the PNGs
after changing a board.

## Not yet verified

Real-device fonts, @2x glyph rendering, dark menu bar and taskbar variants,
and animation. The four-pane mark resembles a window grid; a trademark search
is still recommended before any public release.
