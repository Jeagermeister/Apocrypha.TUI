# 17 — Wizard Overlays — Apocrypha.TUI Wireframe

> Hosted by: **overlay host** — the single blocking-overlay primitive (D-UI-2). Production 2.2 builds **one OverlayHost**; the wizards below are content models it renders, not per-wizard chrome (`internal/ui/shell` + `internal/ui/widgets/wizard`, Plan 02 §1 tree).
> Spec: Analysis 03 §b2 (WelcomeOverlay) · §b6 + Analysis 04 §3.3 (FOMOD `IGuidedInstaller`) · §b8 (collection install + manual-download overlay) · §b9 (nxm:// deep links) · **Analysis 05 §1.1 (OAuth2 authorization-code + PKCE)** · Plan 02 §4 (wizard rows, phases 3/4/6)
> Decisions: D-UI-2 · D-UI-7 (six theme palettes — welcome previews them live) · D-UI-11 (every wizard reachable from the palette)
> Frozen against mockup `b6dfeb2`. Frames: headless `-dump`, hybrid · standard · dark · 118×30 (capture-settings note: doc 16 header). Focus trap + `esc` = "nothing written": doc 16 header applies to every overlay here.

## First-run welcome tour — 4 steps

> **IMPLEMENTED 2026-10-19 (5.4) — compact note, not yet the tour:** the TUI
> auto-opens a one-page welcome note on first run with an empty world (value
> props + the g/l/a/F4 path), persists `welcome_shown`, and replays it from the
> palette ("Show welcome note"). The 4-step wizard below (storage path, live
> theme preview, scan results) remains the long-term shape.

Entry: first run with the welcome flag unset (Analysis 03 §b2 — C# gate `WelcomeSettings.HasShownWelcomeMessage`); replayable anytime via palette "Show welcome tour" (D-UI-11). Dot stepper `● ○ ○ ○` in the title. `esc` skips with a toast that advertises the palette replay. Production: Finish persists the storage path + chosen theme and sets the first-run flag (mockup toasts the summary).

### Frame — step 0 (intro) · hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games                    │  ▸ Skyrim Special Edition                Vanilla+ · applied 2 minutes ago              
│   Library                  │    Fallout 4                             Wasteland Reborn · applied 3 days ago         
│   Downloads           ╭────────────────────────────────────────────────────────────────────╮k ago                   
│ GAMES                 │                                                                    │                        
│   Skyrim Special Editi│  Welcome to Apocrypha  ● ○ ○ ○                                     │                        
│     Vanilla+          │                                                                    │                2m ago  
│     Modded Madness    │    A pure-Go mod manager for Linux — local-first, GPL-3.0.         │               14m ago  
│     Testing           │                                                                    │                1h ago  
│   Fallout 4           │    WHAT YOU GET                                                    │                3h ago  
│   Lethal Company      │    · journal-backed loadouts — every apply is revertable           │                5h ago  
│ SYSTEM                │    · content-addressed storage — files backed up on change         │                3d ago  
│   Settings            │    · Nexus / Thunderstore / local archives in one library          │                        
│                       │    · keyboard-first TUI, mouse-friendly, 80×24 and up              │                        
│                       │                                                                    │                        
│                       │                                                        [ Next → ]  │                        
│                       │                                                                    │                        
│                       ╰────────────────────────────────────────────────────────────────────╯                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Frame — step 1 (storage location) · hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games                    │  ▸ Skyrim Special Edition                Vanilla+ · applied 2 minutes ago              
│   Library                  │    Fallout 4                             Wasteland Reborn · applied 3 days ago         
│   Downloads                │    Lethal Company                        Modded · applied 1 week ago                   
│ GAMES                 ╭────────────────────────────────────────────────────────────────────╮                        
│   Skyrim Special Editi│                                                                    │                        
│     Vanilla+          │  Welcome to Apocrypha  ○ ● ○ ○                                     │                2m ago  
│     Modded Madness    │                                                                    │               14m ago  
│     Testing           │    STORAGE LOCATION                                                │                1h ago  
│   Fallout 4           │    CAS + archives live here. Changeable later in Settings.         │                3h ago  
│   Lethal Company      │                                                                    │                5h ago  
│ SYSTEM                │    [ /data/apocrypha ]                                             │                3d ago  
│   Settings            │    412 GB free on /data                                            │                        
│                       │                                                                    │                        
│                       │                                            [ ← Back ]  [ Next → ]  │                        
│                       │  tab switch input/buttons · enter confirm                          │                        
│                       │                                                                    │                        
│                       ╰────────────────────────────────────────────────────────────────────╯                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Frame — step 2 (theme, live preview) · hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games                    │  ▸ Skyrim Special Edition                Vanilla+ · applied 2 minutes ago              
│   Library                  │    Fallout 4                             Wasteland Reborn · applied 3 days ago         
│   Downloads           ╭────────────────────────────────────────────────────────────────────╮k ago                   
│ GAMES                 │                                                                    │                        
│   Skyrim Special Editi│  Welcome to Apocrypha  ○ ○ ● ○                                     │                        
│     Vanilla+          │                                                                    │                2m ago  
│     Modded Madness    │    THEME  (↑↓ previews live)                                       │               14m ago  
│     Testing           │  ▸ dark  ✓                                                         │                1h ago  
│   Fallout 4           │    dracula                                                         │                3h ago  
│   Lethal Company      │    nord                                                            │                5h ago  
│ SYSTEM                │    tokyo night                                                     │                3d ago  
│   Settings            │    monokai                                                         │                        
│                       │    light                                                           │                        
│                       │                                                                    │                        
│                       │                                            [ ← Back ]  [ Next → ]  │                        
│                       │                                                                    │                        
│                       ╰────────────────────────────────────────────────────────────────────╯                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Frame — step 3 (scan results) · hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games                    │  ▸ Skyrim Special Edition                Vanilla+ · applied 2 minutes ago              
│   Library                  │    Fallout 4                             Wasteland Reborn · applied 3 days ago         
│   Downloads           ╭────────────────────────────────────────────────────────────────────╮k ago                   
│ GAMES                 │                                                                    │                        
│   Skyrim Special Editi│  Welcome to Apocrypha  ○ ○ ○ ●                                     │                        
│     Vanilla+          │                                                                    │                2m ago  
│     Modded Madness    │    ✓ Scanned Steam libraries — 4 games found                       │               14m ago  
│     Testing           │                                                                    │                1h ago  
│   Fallout 4           │    · Skyrim Special Edition  managed · 3 loadouts                  │                3h ago  
│   Lethal Company      │    · Fallout 4  managed · 2 loadouts                               │                5h ago  
│ SYSTEM                │    · Lethal Company  managed · 1 loadouts                          │                3d ago  
│   Settings            │    · Baldur's Gate 3  (not managed — open Games to manage)         │                        
│                       │                                                                    │                        
│                       │    Re-run detection anytime from the Games screen.                 │                        
│                       │                                                                    │                        
│                       │                                          [ ← Back ]  [ Finish ✓ ]  │                        
│                       │                                                                    │                        
│                       ╰────────────────────────────────────────────────────────────────────╯                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
**Steps:**
0. **Intro** — value-prop bullets (journal-backed loadouts, CAS, multi-source library, keyboard-first); single `Next →`.
1. **Storage location** — CAS/archive path field (starts unfocused; `tab` switches input ⇄ buttons) + free-space hint; `← Back | Next →`.
2. **Theme** — the six D-UI-7 palettes; **`↑ ↓` applies each palette live** (`setTheme` on every move — the whole frame repaints during preview); `✓` marks the currently applied one.
3. **Scan results** — phase-1 detection outcome: games found + per-game managed state (unmanaged rows point at the Games screen); `← Back | Finish ✓` → toast `✓ Welcome complete — …`.

### Keys (all steps)
| Key | Action |
|---|---|
| `esc` | skip tour (toast: resume via `ctrl+P` → "Show welcome tour") |
| `enter` | advance / run selected button |
| `tab` | step 1: input ⇄ buttons; other steps: toggle button focus |
| `← →` | choose button |
| `↑ ↓` | step 2 only: move theme cursor — **applies the palette immediately** |
| printable · `backspace` | edit the path (step 1, input focused only) |

**Production notes:** the live preview commits as you move — `esc` after previewing does not revert the palette (mockup behavior; theme remains changeable in Settings/palette). Storage step is a plain path prompt (no file-picker widget — Analysis 03 §b16).

## Nexus login — OAuth2 + PKCE

Spec: **Analysis 05 §1.1** — authorization-code + RFC 7636 PKCE (S256 challenge, random state): client id `nma`, redirect `nxm://oauth/callback` (fixed server-side), scope `openid profile email`, authorize URL `https://users.nexusmods.com/oauth/authorize` (env-overridable). The callback arrives **not** via a local HTTP listener but as an `nxm://` protocol-handler invocation (second process → single-instance IPC, Analysis 05 §6 / Plan 02 §5); the TUI waits **≤ 3 min**, with paste-callback and **API-key fallback** as the headless paths (§1.1 `ApiKeyMessageFactory` / `NEXUS_API_KEY`, §7 audit table).

Entry: palette "Log in to Nexus…" (status segment reads warn `⚡ not logged in`, D-UI-3); production also re-prompts on the session-expired event (Analysis 03 §b1 — `OAuthMessages.SessionExpired` analog). States: `start | paste | apikey | success | error` (error = start layout + inline `✗` line). Defaults: start opens on `Cancel`; paste/apikey open on `Submit`; `esc` from paste/apikey returns to start with `Paste callback…` selected.

### Frame — state `start` (URL + countdown) · hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games                    │  ▸ Skyrim Special Edition                Vanilla+ · applied 2 minutes ago              
│   Library            ╭──────────────────────────────────────────────────────────────────────╮ied 3 days ago         
│   Downloads          │                                                                      │ ago                   
│ GAMES                │  Nexus login — OAuth2 + PKCE                                         │                       
│   Skyrim Special Edit│                                                                      │                       
│     Vanilla+         │    1 · OPEN THE AUTHORIZATION PAGE                                   │               2m ago  
│     Modded Madness   │      https://users.nexusmods.com/oauth/authorize?client_id=nma&r…    │              14m ago  
│     Testing          │      o opens it via xdg-open (full URL also lands in ctrl+L log)     │               1h ago  
│   Fallout 4          │                                                                      │               3h ago  
│   Lethal Company     │    2 · AUTHORIZE, THEN PASTE THE CALLBACK                            │               5h ago  
│ SYSTEM               │      Nexus redirects to nxm://oauth/callback — the desktop handler   │               3d ago  
│   Settings           │      forwards it here automatically; paste it manually if needed.    │                       
│                      │                                                                      │                       
│                      │      ⏱ waiting for callback · 2:47 remaining (3-min window)          │                       
│                      │                                                                      │                       
│                      │                    [ Cancel ]  [ Use API key ]  [ Paste callback… ]  │                       
│                      │  ←→ button · enter confirm · o open browser · esc cancel             │                       
│                      │                                                                      │                       
│                      ╰──────────────────────────────────────────────────────────────────────╯                       
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Frame — state `paste` (callback URL) · hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games                    │  ▸ Skyrim Special Edition                Vanilla+ · applied 2 minutes ago              
│   Library                  │    Fallout 4                             Wasteland Reborn · applied 3 days ago         
│   Downloads                │    Lethal Company                        Modded · applied 1 week ago                   
│ GAMES                ╭──────────────────────────────────────────────────────────────────────╮                       
│   Skyrim Special Edit│                                                                      │                       
│     Vanilla+         │  Nexus login — OAuth2 + PKCE                                         │               2m ago  
│     Modded Madness   │                                                                      │              14m ago  
│     Testing          │    Paste the full nxm://oauth/callback?code=…&state=… URL            │               1h ago  
│   Fallout 4          │    the browser showed after authorizing:                             │               3h ago  
│   Lethal Company     │                                                                      │               5h ago  
│ SYSTEM               │    [ nxm://oauth/callback?█ ]                                        │               3d ago  
│   Settings           │                                                                      │                       
│                      │                                              [ Cancel ]  [ Submit ]  │                       
│                      │  type · enter submit · esc cancel                                    │                       
│                      │                                                                      │                       
│                      ╰──────────────────────────────────────────────────────────────────────╯                       
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Frame — state `success` · hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games                    │  ▸ Skyrim Special Edition                Vanilla+ · applied 2 minutes ago              
│   Library                  │    Fallout 4                             Wasteland Reborn · applied 3 days ago         
│   Downloads                │    Lethal Company                        Modded · applied 1 week ago                   
│ GAMES                      │                                                                                        
│   Skyrim Special Edit╭──────────────────────────────────────────────────────────────────────╮                       
│     Vanilla+         │                                                                      │               2m ago  
│     Modded Madness   │  Nexus login — OAuth2 + PKCE                                         │              14m ago  
│     Testing          │                                                                      │               1h ago  
│   Fallout 4          │    ✓ Logged in as Jaeger (premium)                                   │               3h ago  
│   Lethal Company     │    rate budget 180/200 · daily reset 03:00 UTC                       │               5h ago  
│ SYSTEM               │    tokens stored; refresh handled under the hood                     │               3d ago  
│   Settings           │                                                                      │                       
│                      │                                                           [ Close ]  │                       
│                      │                                                                      │                       
│                      ╰──────────────────────────────────────────────────────────────────────╯                       
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Keys — start / error state
| Key | Action |
|---|---|
| `← →` · `tab` | cycle `Cancel · Use API key · Paste callback…` |
| `enter` | run selected (Cancel closes; the others switch state) |
| `o` | open the authorize URL via xdg-open |
| `esc` | close — toast `! Login cancelled — 3-min window closed` |

### Keys — paste / apikey state
| Key | Action |
|---|---|
| printable · `backspace` | edit the field (paste state prefills `nxm://oauth/callback?`) |
| `tab` · `← →` | toggle `Cancel ↔ Submit` |
| `enter` | submit → validate |
| `esc` | back to the start state (**not** out of the overlay) |

Success state: `Close` button; `esc`/`enter`/`space` all close.

**Validation (inline `✗` errors, state is kept):**
- paste: URL must contain `code=` → success; else `✗ callback URL has no ?code= parameter — copy the full nxm:// URL`.
- API key: ≥ 8 chars → success; else `✗ key too short — expected the full API key string`.

**Production notes:** countdown ticks from 3:00 (mockup shows a static 2:47). The desktop handler auto-forwards the callback; the paste field is the SSH/headless fallback. Tokens persist in the app datastore — not the OS keyring — with refresh handled under the hood (§1.1). Success flips the status segment to `⚡ <user> (premium)` and unlocks premium bulk collection downloads (§b8). The full authorize URL is also logged to `ctrl+L` (doc 16), as the frame copy states.

## FOMOD installer wizard

**IMPLEMENTED 2026-10-18/19 (4.3):** step-walker with radio/checkbox, Required locks,
progress, Back/Next/Cancel · saved presets prefill the wizard with a restore/repair
notice and `d` resets to defaults · successful installs record the choices per
(library item, loadout), replayed on reinstall/update (D43).

Entry: Library → mod-detail dialog → `Install → <loadout>` on a FOMOD-flagged item (docs 06/18). Spec: Analysis 03 §b6 — the C# `IGuidedInstaller` seam ("console step-walker — cleanest seam in the codebase"); Plan 02 §4 phase-4 row: radio/checkbox per group-type, **Required locked**, validator ported, percent bar, images→text (Analysis 03 §e).

**Anatomy:** title = mod name · meta `step N of M · target: <loadout | —>` · percent bar (`step/M` — 0 % / 33 % / 66 % for the 3-step sample; M is data-driven from the installer XML, not fixed). Groups render as **radio** `( )/(•)` (single-select within group) or **checkbox** `[ ]/[✓]`. Required options are locked-checked, dimmed and suffixed `(Required)` — toggling is a no-op. The cursor option's description renders inline (wrapped); installer images degrade to text. Button bar: `Cancel | Back (dim at step 1) | Next →` — last step becomes `Install ✓`.

### Frame — step 1 of 3 (radio preset group) · hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games                    │  ▸ Skyrim Special Edition                Vanilla+ · applied 2 minutes ago              
│   Library                  │    Fallout 4                             Wasteland Reborn · applied 3 days ago         
│   Downloads           ╭────────────────────────────────────────────────────────────────────╮k ago                   
│ GAMES                 │                                                                    │                        
│   Skyrim Special Editi│  FOMOD installer — Bijin Warmaidens                                │                        
│     Vanilla+          │  step 1 of 3 · target: —                                           │                2m ago  
│     Modded Madness    │  ░░░░░░░░░░░░░░░░░░░░░░░░░░░░   0%                                 │               14m ago  
│     Testing           │                                                                    │                1h ago  
│   Fallout 4           │  CHOOSE A PRESET                                                   │                3h ago  
│   Lethal Company      │  ▸ (•) Default (recommended)                                       │                5h ago  
│ SYSTEM                │        Balanced appearance overhaul — works with most setups.      │                3d ago  
│   Settings            │    ( ) Vanilla styles                                              │                        
│                       │    ( ) Custom                                                      │                        
│                       │                                                                    │                        
│                       │                                  [ Cancel ]  [ Back ]  [ Next → ]  │                        
│                       │  ↑↓ option · space select · tab buttons · esc cancel               │                        
│                       │                                                                    │                        
│                       ╰────────────────────────────────────────────────────────────────────╯                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Frame — step 2 of 3 (Required lock · checkbox + radio groups) · hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                  ╭────────────────────────────────────────────────────────────────────╮                        
│ ▸ Home                │                                                                    │                        
│   Games               │  FOMOD installer — Bijin Warmaidens                                │inutes ago              
│   Library             │  step 2 of 3 · target: —                                           │lied 3 days ago         
│   Downloads           │  █████████░░░░░░░░░░░░░░░░░░░  33%                                 │k ago                   
│ GAMES                 │                                                                    │                        
│   Skyrim Special Editi│  CORE                                                              │                        
│     Vanilla+          │  ▸ [✓] Core files (Required)                                       │                2m ago  
│     Modded Madness    │        Base textures and meshes. Cannot be skipped.                │               14m ago  
│     Testing           │                                                                    │                1h ago  
│   Fallout 4           │  APPEARANCE                                                        │                3h ago  
│   Lethal Company      │    [✓] Hair replacer                                               │                5h ago  
│ SYSTEM                │    [ ] Makeup overhaul                                             │                3d ago  
│   Settings            │    [ ] Freckles                                                    │                        
│                       │                                                                    │                        
│                       │  COMPATIBILITY                                                     │                        
│                       │    (•) None                                                        │                        
│                       │    ( ) USSEP patch                                                 │                        
│                       │                                                                    │                        
│                       │                                  [ Cancel ]  [ Back ]  [ Next → ]  │                        
│                       │  ↑↓ option · space select · tab buttons · esc cancel               │                        
│                       │                                                                    │                        
│                       ╰────────────────────────────────────────────────────────────────────╯                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Frame — step 3 of 3 (summary · Install) · hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games                    │  ▸ Skyrim Special Edition                Vanilla+ · applied 2 minutes ago              
│   Library                  │    Fallout 4                             Wasteland Reborn · applied 3 days ago         
│   Downloads           ╭────────────────────────────────────────────────────────────────────╮k ago                   
│ GAMES                 │                                                                    │                        
│   Skyrim Special Editi│  FOMOD installer — Bijin Warmaidens                                │                        
│     Vanilla+          │  step 3 of 3 · target: —                                           │                2m ago  
│     Modded Madness    │  ███████████████████░░░░░░░░░  66%                                 │               14m ago  
│     Testing           │                                                                    │                1h ago  
│   Fallout 4           │  SUMMARY                                                           │                3h ago  
│   Lethal Company      │  ▸ [✓] Install 42 files (68 MB) into Vanilla+ (Required)           │                5h ago  
│ SYSTEM                │        Existing files are backed up to the CAS before any          │                3d ago  
│   Settings            │        change.                                                     │                        
│                       │                                                                    │                        
│                       │                               [ Cancel ]  [ Back ]  [ Install ✓ ]  │                        
│                       │  ↑↓ option · space select · tab buttons · esc cancel               │                        
│                       │                                                                    │                        
│                       ╰────────────────────────────────────────────────────────────────────╯                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Keys
| Key | Action |
|---|---|
| `↑ ↓` | move option cursor (flattened across the step's groups) |
| `space` / `enter` | toggle option — radio: select within group; checkbox: flip; Required: ignored |
| `tab` | option list ⇄ button bar |
| `← →` | choose button (bar focused) |
| `enter` | run button: Cancel / Back / Next→Install |
| `esc` | cancel — toast `! FOMOD install cancelled — nothing written` |

**Production notes:** `Install ✓` queues an install job with the chosen options (visible in the jobs panel, doc 16). The walker blocks the install job per step until answered — the C# TCS-per-step pattern behind `IGuidedInstaller`; option validators/condition flags port per Analysis 04 §3.3. Step navigation resets cursor and focus to the list (`sel` defaults to Next).

## Collection install wizard

Entry: palette → "Install collection from link…" → **link input dialog** (hosted by the *dialog* primitive, doc 18: field `Link` prefilled with a demo `nxm://collections/…` URL; buttons `Cancel | Resolve (default) | Open wizard`; Resolve rejects non-`nxm://` input with a toast) → GraphQL revision resolve → this wizard. Production: OS `nxm://` deep links route into the same flow (Analysis 03 §b9; Plan 02 §5 protocol router). Spec: Analysis 03 §b8 — required/optional tabs, per-item actions, bulk download (premium), manual-download overlay with MD5 verify.

**Anatomy:** header (title · author · `N required · M optional · K/T installed` · truncated description) + installed progress bar; **Required/Optional tabs** with counts; item table `NAME · SIZE · SOURCE · STATUS` with badges: `queued` (dim) · `⇣ NN%` downloading (accent) · `✓ downloaded` · `✓ installed` (ok) · `! manual needed` (warn) · `✗ failed` (err); button bar `Close | Download all required | Install required`.

### Frame — wizard, Required tab · hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games                    │  ▸ Skyrim Special Edition                Vanilla+ · applied 2 minutes ago              
│   Library       ╭────────────────────────────────────────────────────────────────────────────────╮ days ago         
│   Downloads     │                                                                                │                  
│ GAMES           │  Install collection — Curated Vanilla+                                         │                  
│   Skyrim Special│  by Jaeger · 5 required · 3 optional · 1/8 installed                           │                  
│     Vanilla+    │  A hand-picked stability-first collection: bugfixes, UI, and light visua…      │          2m ago  
│     Modded Madne│  ████░░░░░░░░░░░░░░░░░░░░░░░░░░░░  12%                                         │         14m ago  
│     Testing     │                                                                                │          1h ago  
│   Fallout 4     │    Required (5)    Optional (3)                                                │          3h ago  
│   Lethal Company│  ▸ Unofficial Skyrim Special Edition P…  12 MB    nexus      ✓ downloaded      │          5h ago  
│ SYSTEM          │    SkyUI                                 4 MB     nexus      ✓ installed       │          3d ago  
│   Settings      │    SKSE64                                900 KB   external   ! manual needed   │                  
│                 │    Static Mesh Improvement Mod           45 MB    nexus      ⇣  34%            │                  
│                 │    A Quality World Map                   8 MB     nexus      queued            │                  
│                 │                                                                                │                  
│                 │                    [ Close ]  [ Download all required ]  [ Install required ]  │                  
│                 │  ←→ tab · ↑↓ item · d download · i install · m manual · tab buttons            │                  
│                 │                                                                                │                  
│                 ╰────────────────────────────────────────────────────────────────────────────────╯                  
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Keys
| Key | Action |
|---|---|
| `← →` | switch Required/Optional tab (button bar focused: choose button) |
| `↑ ↓` | move item selection |
| `d` | queue download for the selected `queued` item |
| `i` | install `downloaded` item · `manual` → opens the sub-overlay · `queued/downloading` → toast `! Download <name> first` |
| `m` | open the manual-download sub-overlay (`manual` items only) |
| `tab` | item list ⇄ button bar |
| `enter` | run button: Close · Download all required · Install required |
| `esc` | close the wizard |

**Bulk buttons:** *Download all required* queues every `queued` required item in parallel — premium-gated in production via `EnsureLoggedIn` (§b8); mockup toast `⇣ Queued N downloads (parallel ×4 · premium)`; nothing queueable → info toast. *Install required* installs all `downloaded` required items into a new collection group; **blocked-by-manual guard**: any required item still `manual` → `! N item(s) need a manual download first (m)`; nothing downloaded → `! Nothing to install — download required items first`.

### Manual-download sub-overlay

A sub-state of the same overlay (replaces the wizard view; `esc` returns). For `external`-source items not distributed via Nexus (§b8 `ManualDownloadRequiredOverlay`): expected **MD5 · size · archive format**, numbered steps, path input, hash verify before ingest.

### Frame — manual-download sub-overlay · hybrid · standard · dark · 118×30
```text
Apocrypha   Home                                                                                    3 games · 24 items
──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
╭────────────────────────────╮  Home                                              3 games managed · 24 library items  
│ MENU                       │                                                                                        
│ ▸ Home                     │  JUMP BACK IN                                                                          
│   Games         ╭────────────────────────────────────────────────────────────────────────────────╮ ago              
│   Library       │                                                                                │ days ago         
│   Downloads     │  Manual download — SKSE64                                                      │                  
│ GAMES           │  source: external (not distributed via Nexus)                                  │                  
│   Skyrim Special│                                                                                │                  
│     Vanilla+    │  EXPECTED                                                                      │          2m ago  
│     Modded Madne│    MD5 3f2a9c41d0b7e885a6c1f4e2d9b03a77 · 900 KB · .7z archive                 │         14m ago  
│     Testing     │                                                                                │          1h ago  
│   Fallout 4     │  STEPS                                                                         │          3h ago  
│   Lethal Company│    1. o — open the download page in your browser                               │          5h ago  
│ SYSTEM          │    2. save the archive anywhere                                                │          3d ago  
│   Settings      │    3. type the full path below — hash is verified before ingest                │                  
│                 │                                                                                │                  
│                 │    [ █ ]                                                                       │                  
│                 │                                                                                │                  
│                 │                                 [ Cancel ]  [ Open browser ]  [ Verify file ]  │                  
│                 │  type path · enter verify · o open browser · esc cancel                        │                  
│                 │                                                                                │                  
│                 ╰────────────────────────────────────────────────────────────────────────────────╯                  
│                            │                                                                                        
│                            │                                                                                        
│                            │                                                                                        
╰────────────────────────────╯                                                                                        
 ⇣ 1 active · 45% · 3.2 MB/s │ ⚡ Jaeger (premium)                            rl 180/200 · C hybrid · standard · dark 
 enter open game · esc back                                                         F1 help · ctrl+P palette · q quit 
```
### Keys
| Key | Action |
|---|---|
| printable · `backspace` | edit the archive path |
| `o` | open the item's source page via xdg-open |
| `tab` | jump `Cancel ↔ Verify file` |
| `← →` | step through all three buttons one at a time (sub-overlay opens on `Verify file`) |
| `enter` | run selected button |
| `esc` | back to the wizard list — nothing ingested |

**Verification:** *Verify file* checks the archive's **MD5 against the manifest value before ingest** — match → item flips to `✓ downloaded` and the archive ingests into the library; mismatch → inline `✗ MD5 mismatch — file rejected, nothing ingested (kept on disk)` and the item stays `! manual needed`.

**Production notes:** the mockup shortcuts the hash with an archive-extension check (`.7z/.zip/.rar`) — production computes the MD5 (Analysis 03 §b8: hash-verify via library ingest; §d12 flags the C# inline verify+rollback as an extraction hot spot). The C# overlay *deleted* the user's file on mismatch; the TUI only rejects the ingest and leaves the file untouched — safer, and stated in the error copy.
