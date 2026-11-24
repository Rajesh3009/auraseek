# DESIGN.md — GoSearch UI Design System

This is the canonical visual specification for the Astro frontend in `ui/`. It describes the design language already used across `/`, `/admin`, `/graph`, and `/domains`, and the rules new UI must follow.

**Source of truth:** the Tailwind utility classes in `ui/src/`. There is no separate component library and no token file — `ui/src/styles/global.css` only imports Tailwind and registers the `.dark` variant. When this document and the code disagree, the code wins; update this document in the same change.

**Reference hex values** are conversions of Tailwind CSS v4 OKLCH tokens. Tailwind emits OKLCH at build time, so hex values are for design handoff only. Use the utility name, not the hex, in code.

---

## 1. Design principles

1. **Search first, chrome second.** The search field is the largest, highest-contrast control on the home page. Navigation and decoration never compete with it.
2. **Calm dark, clean light.** Dark mode is the default (`<html class="dark">`). Surfaces are near-black with low-contrast borders; light mode mirrors the same hierarchy using zinc neutrals.
3. **Density with breathing room.** Admin and graph screens are information-dense, but use a consistent 4px spacing scale, 12–16px card radii, and a strict type hierarchy.
4. **Color is semantic.** Blue = primary/info, emerald = success, amber = warning, rose = danger, purple/cyan = telemetry accents. Never use an accent color decoratively where a semantic color is expected.
5. **Quiet motion.** Transitions clarify state changes (hover, focus, loading), never entertain. No parallax, no bouncing cards.
6. **Technical, honest tone.** UI copy is direct and operational. Use the vocabulary in `GLOSSARY.md` (Target Site, Crawl Job, Universal Blocklist, etc.).

---

## 2. Theme

- Dark mode is enabled by adding `class="dark"` to `<html>`; the custom variant is declared in `global.css`:
  ```css
  @import "tailwindcss";
  @custom-variant dark (&:where(.dark, .dark *));
  ```
- The theme toggle stores `light` or `dark` in `localStorage` under the key `theme`; default is `dark`.
- Write every color utility as a **light value plus a `dark:` counterpart**. Never ship a component that only works in one theme.
- Use translucent surfaces in dark mode (`dark:bg-zinc-900/40`, `dark:border-zinc-800/80`) so the layered near-black background remains visible.

### App shell

```html
<body class="min-h-screen flex flex-col bg-zinc-50 text-zinc-900 dark:bg-zinc-950 dark:text-zinc-100 antialiased">
```

| Surface | Light | Dark |
|---|---|---|
| App background | `bg-zinc-50` `#fafafa` | `bg-zinc-950` `#09090b` |
| Primary text | `text-zinc-900` `#18181b` | `text-zinc-100` `#f4f4f5` |
| Muted text | `text-zinc-500` `#71717b` | `text-zinc-400` `#9f9fa9` |
| Micro/tertiary text | `text-zinc-400` `#9f9fa9` | `text-zinc-500` `#71717b` |
| Header / footer | `bg-white/80`, `bg-white/50` | `bg-zinc-950/80`, `bg-zinc-950/50` |
| Hairline border | `border-zinc-200/80` `#e4e4e7` | `border-zinc-800/80` `#27272a` |

---

## 3. Colors

### 3.1 Brand and primary

Blue is the product accent: links, focus rings, primary buttons, active tabs, selected filters.

| Token | Hex | Typical use |
|---|---|---|
| `blue-400` | `#51a2ff` | Accent text on dark |
| `blue-500` | `#2b7fff` | Focus rings, live dots, selected pills |
| `blue-600` | `#155dfc` | Primary button background, active tab underline |
| `blue-700` | `#1447e6` | Primary hover |
| `blue-800` | `#193cb8` | Primary active/pressed |
| `blue-950` | `#162456` | Tinted dark backgrounds (rare) |

Logo gradient: `bg-gradient-to-tr from-blue-600 to-indigo-500`.

### 3.2 Neutrals (zinc)

| Token | Hex | Role |
|---|---|---|
| `zinc-50` | `#fafafa` | App background (light) |
| `zinc-100` | `#f4f4f5` | Subtle fill, hover fill, code chip |
| `zinc-200` | `#e4e4e7` | Borders, skeletons |
| `zinc-300` | `#d4d4d8` | Strong borders, input borders |
| `zinc-400` | `#9f9fa9` | Muted text on dark; icons |
| `zinc-500` | `#71717b` | Muted text on light; secondary icons |
| `zinc-600` | `#52525c` | Body copy on light, inactive nav |
| `zinc-700` | `#3f3f46` | Strong text on dark surfaces |
| `zinc-800` | `#27272a` | Dark borders, dark fills |
| `zinc-900` | `#18181b` | Primary text (light); elevated surface (dark) |
| `zinc-950` | `#09090b` | App background (dark) |

### 3.3 Semantic tones

Each tone follows the same recipe: `bg-{tone}-500/10`, `text-{tone}-600`, `dark:text-{tone}-400`, `border-{tone}-500/20`.

| Meaning | Tone | 400 | 500 | 600 | 700 |
|---|---|---|---|---|---|
| Success / completed / allowed | emerald | `#00d492` | `#00bc7d` | `#009966` | `#007a55` |
| Danger / failed / blocked / destructive | rose | `#ff637e` | `#ff2056` | `#ec003f` | `#c70036` |
| Warning / uncrawled / cancelled | amber | `#ffb900` | `#fe9a00` | `#e17100` | `#bb4d00` |
| Info / queued / running / primary | blue | `#51a2ff` | `#2b7fff` | `#155dfc` | `#1447e6` |
| Images / secondary telemetry | purple | `#c27aff` | `#ad46ff` | `#9810fa` | `#8200db` |
| Bandwidth / tertiary telemetry | cyan | `#00d3f2` | `#00b8db` | `#0092b8` | — |
| Logo gradient end | indigo | — | `#615fff` | `#4f39f6` | — |

**Opacity conventions:** `/5` for very subtle tint, `/10` for badges and icon wells, `/15` for selected chips and stronger dark tints, `/20` for badge borders, `/40`–`/60` for focus rings and subtle chart strokes.

**Status mapping (must stay stable):**

| Status | Tone |
|---|---|
| running, queued | blue |
| completed, crawled | emerald |
| failed, blocked | rose |
| cancelled, interrupted, uncrawled | amber |
| dismissed | zinc |

### 3.4 Surfaces

| Layer | Light | Dark |
|---|---|---|
| Page | `bg-zinc-50` | `bg-zinc-950` |
| Card | `bg-white` | `bg-zinc-900/40` or `bg-zinc-900/90` |
| Raised control | `bg-white` / `bg-zinc-100/70` | `bg-zinc-900` / `bg-zinc-800` |
| Modal/panel | `bg-white` | `bg-zinc-900` |
| Overlay scrim | — | `bg-zinc-950/80` + `backdrop-blur-sm` |
| Table header strip | `bg-zinc-50/60` | `bg-zinc-950/40` |

Do not use pure black (`#000`) or pure white (`#fff`) as large surfaces.

---

## 4. Typography

### 4.1 Families

Tailwind defaults; no custom webfonts are loaded.

- **Sans:** `-apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, "Helvetica Neue", "Noto Sans", Arial, sans-serif, "Apple Color Emoji", "Segoe UI Emoji", "Segoe UI Symbol", "Noto Color Emoji"` — all UI copy.
- **Mono:** `ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace` — URLs, domains, durations, counts, keyboard hints, technical metadata.

### 4.2 Scale

| Utility | Size | Line height | Use |
|---|---|---|---|
| `text-[9px]` | 9px | — | Tiny inline tags (`new`, `sub`, `∞`) |
| `text-[10px]` | 10px | — | Badges, status labels, image dimensions |
| `text-[11px]` | 11px | — | Table meta, labels, helper text, chips |
| `text-xs` | 12px | 16px | Controls, buttons, table body, nav |
| `text-sm` | 14px | 20px | Body copy, form inputs, result snippets |
| `text-base` | 16px | 24px | Emphasized body, mobile search input |
| `text-lg` | 18px | 28px | Rare section lead |
| `text-xl` | 20px | 28px | Compact statistic values |
| `text-2xl` | 24px | 32px | Page title (mobile), large statistic |
| `text-3xl` | 30px | 36px | Page title (desktop), statistic values |
| `text-4xl` | 36px | 40px | Hero wordmark (mobile) |
| `text-5xl` | 48px | 1 | Hero wordmark (desktop) |

Arbitrary micro sizes are limited to **9–11px** and only for non-essential metadata. Never use them for body copy or primary actions.

### 4.3 Weights and tracking

- Display / wordmark: `font-black` (900) or `font-extrabold` (800), `tracking-tight`.
- Page titles: `font-extrabold tracking-tight`.
- Section headings: `font-bold` (700).
- Buttons, tabs, labels: `font-semibold` (600).
- Nav and secondary actions: `font-medium` (500).
- Body: default 400.
- Uppercase eyebrows and table headers: `text-[10px]`/`text-[11px] font-semibold uppercase tracking-wider`.
- Digits in stats: `font-black tracking-tight`; numbers in tables: `font-mono`.

### 4.4 Type recipes

```html
<!-- Page title -->
<h1 class="text-2xl sm:text-3xl font-extrabold tracking-tight text-zinc-900 dark:text-zinc-100">

<!-- Eyebrow -->
<span class="text-xs font-semibold uppercase tracking-wider text-zinc-400 dark:text-zinc-500">

<!-- Statistic -->
<div class="text-2xl sm:text-3xl font-black tracking-tight text-blue-600 dark:text-blue-400">

<!-- Body -->
<p class="text-xs sm:text-sm text-zinc-500 dark:text-zinc-400">

<!-- Metadata -->
<span class="text-[11px] font-mono text-zinc-400 dark:text-zinc-500">
```

---

## 5. Spacing and layout

### 5.1 Scale

Base unit: **4px** (`--spacing: 0.25rem`). Use the Tailwind scale; do not invent pixel paddings.

| Utility | px | Common use |
|---|---|---|
| `1` | 4 | Icon-to-text gap, tight chip padding |
| `1.5` | 6 | Small gaps |
| `2` | 8 | Button icon gaps, dense stacks |
| `2.5` | 10 | Chip and small control padding |
| `3` | 12 | Small card padding, table cell x |
| `3.5` | 14 | Input horizontal padding (small) |
| `4` | 16 | Standard gap, card padding (compact) |
| `5` | 20 | Metric card padding |
| `6` | 24 | Section/card padding (default) |
| `8` | 32 | Page vertical rhythm |
| `10` | 40 | Large vertical gaps |

`p-0.2`/`py-0.2` are not part of the scale — use `py-0.5` (2px) for pill vertical padding.

### 5.2 Page layout

- Content container: `max-w-6xl mx-auto px-4 sm:px-6` (72rem / 1152px max).
- Page header band: `border-b border-zinc-200/80 dark:border-zinc-800/80 bg-white/40 dark:bg-zinc-950/40 py-8`.
- Main content rhythm: `py-6 sm:py-8 space-y-6 sm:space-y-8`.
- Section grid: `grid gap-4`, typically `grid-cols-1 sm:grid-cols-2 lg:grid-cols-5` for metrics.
- Breakpoints: `sm` 640px, `md` 768px, `lg` 1024px, `xl` 1280px. Components are mobile-first.
- Touch targets: icon buttons at least `p-2` (32px visual); primary controls `py-2`–`py-3`.
- Long domains and URLs must truncate (`truncate`, `max-w-[...]`) rather than wrap tables.

### 5.3 Radius and borders

| Utility | px | Use |
|---|---|---|
| `rounded` / `rounded-md` | 4 / 6 | Tiny inline tags, code chips |
| `rounded-lg` | 8 | Small buttons, icon buttons, segmented items, tab pills |
| `rounded-xl` | 12 | Standard buttons, inputs, selects, compact cards |
| `rounded-2xl` | 16 | Cards, tables, modals, banners |
| `rounded-full` | 9999 | Search bar, badges, status pills, avatars/dots |

Borders are always 1px. Default border: `border-zinc-200` light / `border-zinc-800` dark; hairline variant adds `/80`. Inputs use `border-zinc-300` light / `border-zinc-700` or `border-zinc-800` dark.

---

## 6. Elevation

Shadows are subtle. In dark mode, borders and surface tints carry depth more than shadows; hover shadows are often removed with `dark:hover:shadow-none`.

| Token | CSS value | Use |
|---|---|---|
| `shadow-2xs` | `0 1px rgb(0 0 0 / .05)` | Segmented controls, tiny chips |
| `shadow-xs` | `0 1px 2px 0 rgb(0 0 0 / .05)` | Buttons, secondary controls, cards |
| `shadow-sm` | `0 1px 3px 0 rgb(0 0 0 / .1), 0 1px 2px -1px rgb(0 0 0 / .1)` | Primary submit buttons, sections |
| `shadow-md` | `0 4px 6px -1px rgb(0 0 0 / .1), 0 2px 4px -2px rgb(0 0 0 / .1)` | Search bar (mobile), image card hover |
| `shadow-lg` | `0 10px 15px -3px rgb(0 0 0 / .1), 0 4px 6px -4px rgb(0 0 0 / .1)` | Search bar (sm+), toasts, result hover |
| `shadow-xl` | `0 20px 25px -5px rgb(0 0 0 / .1), 0 8px 10px -6px rgb(0 0 0 / .1)` | Graph canvas, bulk action bar, popovers |
| `shadow-2xl` | `0 25px 50px -12px rgb(0 0 0 / .25)` | Modals and inspectors |

Rules:
- Resting cards use `shadow-xs`; do not stack shadows on nested surfaces.
- Hover elevation goes up at most one level (`shadow-xs` → `shadow-md`/`shadow-lg`).
- Focus is not elevation: use `focus:ring-2` (blue/rose/emerald depending on context) plus `focus:outline-hidden`.
- Overlays combine `bg-zinc-950/80` with `backdrop-blur-sm` (modals) or `backdrop-blur-md` (full-screen image viewer).
- Colored glow is reserved for semantic toasts (`shadow-emerald-950/20`, `shadow-rose-950/20`).

---

## 7. Components

All examples omit the shared light/dark pairing only where obvious; production markup must include both.

### 7.1 Navigation header

```html
<header class="sticky top-0 z-40 border-b border-zinc-200/80 dark:border-zinc-800/80 bg-white/80 dark:bg-zinc-950/80 backdrop-blur-md transition-colors">
```

- Brand: gradient tile `size-8 rounded-lg` + `font-extrabold tracking-tight`.
- Nav item: `px-3 py-1.5 rounded-lg text-xs sm:text-sm font-medium flex items-center gap-1.5`.
  - Active: `bg-zinc-200/70 dark:bg-zinc-800 text-zinc-900 dark:text-white font-semibold`
  - Inactive: `text-zinc-600 hover:text-zinc-900 dark:text-zinc-400 dark:hover:text-zinc-100 hover:bg-zinc-100 dark:hover:bg-zinc-800/50`
- Theme toggle: icon button, `p-2 rounded-lg border border-zinc-200 dark:border-zinc-800/80`.

### 7.2 Cards

Standard surface:

```html
<div class="rounded-2xl border border-zinc-200/80 dark:border-zinc-800/80 bg-white dark:bg-zinc-900/40 shadow-xs">
```

- Metric card: `p-4 sm:p-5`, label `text-[11px] uppercase tracking-wider`, value `text-2xl sm:text-3xl font-black tracking-tight`, icon well `size-11 rounded-xl bg-{tone}-500/10 text-{tone}-600 dark:text-{tone}-400`.
- Form/section card: `p-6`, `space-y-4`; section header `font-bold text-base` with a short description in `text-xs text-zinc-500 dark:text-zinc-400`.
- Result card: `p-5 sm:p-6`, `hover:border-zinc-300 dark:hover:border-zinc-700 hover:shadow-lg dark:hover:shadow-none transition-all`.
- Banner: `p-3.5 rounded-2xl border text-xs font-medium`; info = zinc tint, success = emerald tint, error = `bg-rose-50 dark:bg-rose-950/20 border-rose-200 dark:border-rose-900/50`.

### 7.3 Buttons

| Variant | Recipe |
|---|---|
| Primary | `inline-flex items-center justify-center gap-2 rounded-xl bg-blue-600 px-4 py-2 text-xs font-semibold text-white shadow-sm transition-all hover:bg-blue-700 active:bg-blue-800 disabled:opacity-40 disabled:cursor-not-allowed` |
| Primary (large) | same with `py-3 text-sm` |
| Secondary | `rounded-xl border border-zinc-200 dark:border-zinc-800 bg-white dark:bg-zinc-900 px-3.5 py-2 text-xs font-medium text-zinc-700 dark:text-zinc-300 shadow-xs hover:bg-zinc-100 dark:hover:bg-zinc-800 transition-colors` |
| Success | `rounded-xl bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-semibold` |
| Destructive | `rounded-xl bg-rose-600 hover:bg-rose-700 text-white text-xs font-semibold` |
| Small action | `px-2.5 py-1 text-[11px] font-medium rounded-lg` + variant color |
| Icon / ghost | `p-2 rounded-lg text-zinc-500 hover:text-zinc-900 hover:bg-zinc-100 dark:text-zinc-400 dark:hover:text-zinc-100 dark:hover:bg-zinc-800 transition-colors` |

Rules:
- One primary button per section. Destructive actions always use rose and should confirm when irreversible.
- Include `cursor-pointer` on clickable elements and `disabled:opacity-40 disabled:cursor-not-allowed` for disabled buttons.
- Icon-only buttons require an `aria-label` and `title`.

### 7.4 Segmented control / tabs

```html
<div class="inline-flex p-1 rounded-xl bg-zinc-200/60 dark:bg-zinc-900 border border-zinc-200 dark:border-zinc-800 text-xs">
  <button class="px-3 py-1 rounded-lg font-semibold bg-white dark:bg-zinc-800 text-zinc-900 dark:text-white shadow-2xs">Active</button>
  <button class="px-3 py-1 rounded-lg font-medium text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-200">Inactive</button>
</div>
```

- Underline tabs: `px-4 py-3 text-xs sm:text-sm border-b-2`; active `border-blue-600 text-blue-600 dark:text-blue-400`, inactive `border-transparent text-zinc-500`.
- Filters and status pills reuse `rounded-lg` + active zinc-900/zinc-100 inversion (not blue) unless the filter is a primary selection such as a domain chip, which uses `bg-blue-600 text-white`.

### 7.5 Inputs, selects, textareas

```html
<input class="w-full px-3.5 py-2 text-sm rounded-xl border border-zinc-300 dark:border-zinc-800 bg-zinc-50 dark:bg-zinc-900/70 text-zinc-900 dark:text-zinc-100 placeholder-zinc-400 focus:outline-hidden focus:ring-2 focus:ring-blue-500/40 focus:border-blue-500 transition-all" />
```

- Compact/table inputs: `px-3 py-1.5 text-xs rounded-xl`.
- Labels: `block text-xs font-semibold text-zinc-700 dark:text-zinc-300 mb-1.5`; required marker `text-rose-500`.
- Helper copy: `text-[11px] text-zinc-400 dark:text-zinc-500`.
- Error copy: `text-xs text-rose-600 dark:text-rose-400`; error input border `border-rose-500` with `focus:ring-rose-500`.
- Selects keep the native control (`cursor-pointer`) and the same border/background as inputs.
- The hero search field is the exception: `rounded-full bg-white dark:bg-zinc-900/95 shadow-md sm:shadow-lg focus-within:shadow-xl focus-within:border-blue-500`.

### 7.6 Badges and status pills

```html
<span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-[10px] font-semibold uppercase tracking-wider border
  bg-blue-500/10 text-blue-600 dark:text-blue-400 border-blue-500/20">Queued</span>
```

- Count badges: `px-2 py-0.5 rounded-full text-[10px] font-mono font-semibold`.
- Inline type tags: `px-1.5 py-0.5 rounded text-[9px] font-mono` (e.g. `sub`, `∞`, `new`).
- Selected domain chip: `px-2.5 py-1 rounded-lg text-xs bg-blue-600 text-white shadow-2xs`.

### 7.7 Tables

```html
<div class="bg-white dark:bg-zinc-900/90 border border-zinc-200 dark:border-zinc-800 rounded-2xl shadow-xs overflow-hidden">
  <table class="w-full text-left text-xs">
    <thead>
      <tr class="border-b border-zinc-200 dark:border-zinc-800 bg-zinc-50/60 dark:bg-zinc-950/40 text-[11px] font-semibold text-zinc-500 dark:text-zinc-400 uppercase tracking-wider">
        <th class="py-2.5 px-3">Header</th>
      </tr>
    </thead>
    <tbody>
      <tr class="hover:bg-zinc-50/80 dark:hover:bg-zinc-800/40 transition-colors">
        <td class="py-3 px-3 text-zinc-600 dark:text-zinc-400 font-mono">value</td>
      </tr>
    </tbody>
  </table>
</div>
```

- Header row is uppercase and non-interactive; do not bold it beyond `font-semibold`.
- Cells: `py-3 px-3` or `px-4`; identifiers/domains in `font-mono`.
- Empty state: centered `py-8`/`py-12` in `text-zinc-500 dark:text-zinc-400`, optionally with a spinner or illustration.
- Loading row spinner: `size-6 border-2 border-blue-600 border-t-transparent rounded-full animate-spin`.
- Selected row: `bg-blue-50/40 dark:bg-blue-950/20`.

### 7.8 Modals and inspectors

- Overlay: `fixed inset-0 z-50 bg-zinc-950/80 backdrop-blur-sm flex items-center justify-center p-4`.
- Panel: `w-full max-w-xl bg-white dark:bg-zinc-900 border border-zinc-200 dark:border-zinc-800 rounded-2xl shadow-2xl overflow-hidden max-h-[90vh] flex flex-col`.
- Header/footer: `p-4 sm:p-5 border-b/ border-t border-zinc-200 dark:border-zinc-800`.
- Close button: ghost icon button with `aria-label="Close"`.
- Use `role="dialog"` and `aria-modal="true"` for new dialogs; trap focus and close on Escape.
- Graph inspector and image detail viewer are wider variants (`max-w-4xl`) but keep the same radius, border, and shadow.

### 7.9 Toasts

- Container: `fixed bottom-5 right-5 z-50 flex flex-col gap-2.5 max-w-sm pointer-events-none`, `aria-live="polite"`.
- Toast: `pointer-events-auto flex items-center gap-3 px-4 py-3 rounded-xl shadow-lg border text-xs sm:text-sm font-medium transition-all duration-300`.
- Success: `bg-emerald-950/90 text-emerald-200 border-emerald-800/80`; error: `bg-rose-950/90 text-rose-200 border-rose-800/80`; info: `bg-zinc-900/95 text-zinc-100 border-zinc-700/80`.
- Auto-dismiss after ~3.2s; click dismisses. Use `window.showToast(message, type)`.

### 7.10 Loading, empty, and error states

- Skeleton: `rounded-2xl border border-zinc-200/70 dark:border-zinc-800/70 bg-white dark:bg-zinc-900/40` with `bg-zinc-200 dark:bg-zinc-800` shimmer blocks, `animate-pulse`.
- Empty state: icon or small mark, `font-semibold` title, `text-xs` explanation, optional primary action.
- Error banner: rose tint as in 7.2; always state what failed and offer a retry when possible.
- Live indicators: `size-2 rounded-full bg-emerald-500 animate-pulse` or `bg-blue-500`.

### 7.11 Pagination

`px-4 py-2 text-xs sm:text-sm font-medium rounded-xl border border-zinc-300 dark:border-zinc-700 bg-white dark:bg-zinc-900 text-zinc-700 dark:text-zinc-300 hover:bg-zinc-100 dark:hover:bg-zinc-800 disabled:opacity-40 disabled:cursor-not-allowed` for both directions; page count in `text-xs text-zinc-500 dark:text-zinc-400`.

---

## 8. Motion

| Interaction | Class | Duration |
|---|---|---|
| Color/background/hover | `transition-colors` | 150ms default |
| Border + shadow + transform | `transition-all` | 200–300ms |
| Modal/panel enter | `transition-all duration-300` with translate/opacity | 300ms |
| Toast enter/exit | `transition-all duration-300` + `translate-y-2 opacity-0` | 300ms |
| Loading spinner | `animate-spin` | 1s linear |
| Live dot / skeleton | `animate-pulse` (or `animate-ping` for active jobs) | 2s |

- Respect `prefers-reduced-motion`: avoid continuous animation for decorative elements when the user opts out (future standard: wrap non-essential animation).
- Never animate layout properties for large lists; animate opacity and shadow instead.

---

## 9. Accessibility

- Every input has a visible `<label>` or `aria-label`; required fields are marked and described.
- Icon-only controls need `aria-label` and a `title` tooltip.
- Focus is always visible: `focus:outline-hidden focus:ring-2` with an appropriate ring color and offset if needed.
- Toasts use `aria-live="polite"`; errors that require action should also be rendered inline, not only as toasts.
- Keyboard support: `/` and `Cmd/Ctrl+K` focus the search field from any page; do not hijack these inside inputs.
- Maintain contrast: body copy at least `text-zinc-500` on light and `text-zinc-400` on dark. Reserve `zinc-400` on light / `zinc-500` on dark for non-essential metadata only.
- Status is conveyed by text as well as color (badges include labels such as Crawled, Queued, Blocked).
- Images need meaningful `alt`; decorative icons use `aria-hidden="true"`.
- Tables use real `<th>`/`<td>` structure and a caption or heading above.

---

## 10. Content and tone

- Use canonical domain terms from `GLOSSARY.md`: **Target Site**, **Page**, **Crawl Job**, **Discovered Domain**, **Universal Blocklist**, **Universal Allowlist**, **Filter Mode**, **PageRank**, **Result Card**.
- Never use "blacklist", "whitelist", "spider", "scraper", or "crawler process" in user copy when a canonical term exists.
- Headings and labels: Title Case (e.g. "Crawler Management", "Indexed Documents", "Refresh Metrics").
- Descriptions, helper text, and toasts: sentence case, direct, present tense. Prefer "Crawl job stopped" over "The crawl job has been successfully stopped."
- Numbers: use `font-mono` for counts, domains, durations, byte sizes, and IDs. Use `∞` for unlimited pages.
- Empty states explain the next action ("Run a crawl from Crawler Admin to populate the index").
- Avoid exclamation marks, emoji in body text, and marketing superlatives. Emoji are acceptable as compact icons in metric wells and navigation only.

---

## 11. Do and don't

**Do**
- Pair every light utility with a `dark:` equivalent.
- Use `rounded-2xl` for cards/modals, `rounded-xl` for controls, `rounded-full` for pills and the search bar.
- Reuse the semantic tone table for new statuses.
- Use `max-w-6xl mx-auto px-4 sm:px-6` for page content.
- Keep a single primary blue action per section.
- Use `font-mono` for machine data and `font-semibold uppercase tracking-wider` for eyebrows/table headers.
- Add `transition-colors`/`transition-all` and a clear focus ring to every interactive element.
- Update this document when adding a new component pattern or color role.

**Don't**
- Don't hard-code hex values in `class` attributes (`bg-[#...]`) — use the palette tokens.
- Don't use pure black/white backgrounds for large surfaces.
- Don't use red/rose for anything other than destructive or error states.
- Don't create new radii (`rounded-3xl`, arbitrary pixel radii) or shadows outside the table.
- Don't use more than two font weights within one compact component.
- Don't add a client-side framework or component library for a single interaction; this is an MPA with inline scripts.
- Don't use blacklist/whitelist terminology in the UI.
- Don't use `focus:outline-none`; use `focus:outline-hidden` so forced-colors mode keeps a focus indicator.

---

## 12. Implementation checklist

- [ ] `cd ui && pnpm run build` succeeds (Astro embeds `dist` into the Go binary).
- [ ] Page renders correctly in both light and dark themes.
- [ ] Layout works at 360px, 768px, and 1280px widths.
- [ ] Primary action uses the blue recipe; destructive uses rose; success uses emerald.
- [ ] Inputs have labels, placeholders, focus rings, and error states.
- [ ] New statuses reuse the status → tone mapping.
- [ ] Text uses glossary terms; machine data uses mono.
- [ ] No invalid Tailwind classes (e.g. `zinc-750`) or hex literals in markup.
- [ ] Motion is limited to transitions, spinners, and live indicators.
