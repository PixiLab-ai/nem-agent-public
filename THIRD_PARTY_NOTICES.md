# Third-party notices

Parts of this app are adapted from other open-source projects. Each keeps its own licence.

## Hermes Agent (Nous Research) — MIT

Adapted from `apps/desktop/electron/` of https://github.com/NousResearch/hermes-agent :

- `apps/desktop/src/main/log.ts` — the crash wording and the log-rotation plan
  (`crash-forensics.ts`, `log-rotation.ts`);
- `apps/desktop/src/main/windowState.ts` — restoring a window's size and place, with the
  off-screen check (`window-state.ts`);
- `apps/desktop/src/main/fullscreen.ts` — the rule only (the pet hides while a full-screen window
  owns its display; `hud-game-overlay.ts`), written anew.

```
MIT License

Copyright (c) 2025 Nous Research

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```
