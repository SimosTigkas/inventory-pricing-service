# Design System: Merchant Dashboard

**Project:** inventory-pricing-service frontend
**Generated:** 2026-11-29 with the `ui-ux-pro-max` skill (category: Inventory & Stock Management), then **curated by hand**. Every change from the generated output is listed under [Curation log](#curation-log) with its reason.

**What this is:** an internal tool for one bakery merchant. People open it to *work*: scan stock, change a price, restock, check who changed what. So the design favours density, readability and calm over decoration. There is no marketing content.

All contrast ratios below were measured with the WCAG 2.x formula. The targets are **4.5:1** for text and **3:1** for control borders and focus rings.

---

## Layout

- **App layout:** a slim espresso header bar (product name in cream), then the content area. No hero, no landing sections, no CTAs.
- **Screen 1, items:** a table of items with stock (SKU, name, price, on hand, reserved, available). Pagination with "Next" (keyset, `next_after`). A row opens screen 2.
- **Screen 2, item detail:** price and stock at the top, the change-price and adjust-stock forms, then the price history (newest first).
- **Max content width:** 1200px, centred. Tables scroll horizontally *inside their own container* on narrow screens; the page itself never scrolls sideways.
- **Breakpoints to check:** 375, 768, 1024, 1440px.

## Colour tokens

**Palette: warm bakery** (chosen 2026-12-01, replacing the cool slate + green; see the curation log). Warm "stone" neutrals instead of cool slate, a warm sand page, espresso brown for headings, deep amber for actions.

| Token | Hex | Use | Contrast |
| --- | --- | --- | --- |
| `--color-background` | `#F0E8DC` | Page background (warm sand), table row hover | n/a |
| `--color-surface` | `#FFFFFF` | Cards, table background | 1.22:1 vs page, plus a border |
| `--color-header` | `#44342A` | The header bar (espresso) | 9.8:1 vs the page, so it frames the page clearly |
| `--color-on-header` | `#FAF7F2` | Header title and its focus ring | 11.1:1 on the header |
| `--color-row-hover` | `#FAF7F2` | Table row hover (its own token, so the page colour can change without touching it) | links 6.0:1, body 16.4:1 on it |
| `--color-foreground` | `#1C1917` | Body text (warm near-black) | 17.5:1 on surface, 14.4:1 on page |
| `--color-muted-foreground` | `#57534E` | Secondary text, table headers, stat labels | 7.6:1 on surface, 6.3:1 on page |
| `--color-primary` | `#44342A` | Headings (espresso), focus ring | 11.9:1 on surface, 9.8:1 on page |
| `--color-accent` | `#9C4508` | Primary buttons (white text), links (amber) | 6.4:1 with white; as link text 6.4:1 on surface, 5.3:1 on page |
| `--color-accent-hover` | `#7C2D12` | Button hover | 9.4:1 with white |
| `--color-on-accent` | `#FFFFFF` | Text on accent | 6.4:1 |
| `--color-border-control` | `#78716C` | Input borders | 4.8:1 on surface |
| `--color-border-subtle` | `#E7E5E4` | Table row dividers, card borders (decoration only) | 1.3:1 (fine: not a control) |
| `--color-destructive` | `#DC2626` | Destructive button background (white text) | 4.8:1 with white |
| `--color-destructive-text` | `#B91C1C` | Error messages, the "Out of stock" badge text | 6.5:1 on surface |
| `--color-destructive-subtle` | `#FEF2F2` | "Out of stock" badge background | badge text 5.9:1 on it |

Light mode only (scope: one internal tool; dark mode is not planned).

## Typography

- **Fira Sans for all text** (weights 400, 500, 600). It's a humanist sans with clear digits, made for screens.
- **Fira Code only for SKUs and ids** (weight 400). A monospace font marks them as identifiers, and every character is distinct (`0` vs `O`, `1` vs `l`), which matters when someone types a SKU.
- **`font-variant-numeric: tabular-nums` on prices and stock numbers**, so the digits line up in table columns. Numbers are right-aligned.
- **Base size 16px**, line height 1.5. Table text 15px. Headings use weight 600, not a different font.
- Load only these weights from Google Fonts, with `display=swap` (text shows in a fallback font until Fira loads):
  `https://fonts.googleapis.com/css2?family=Fira+Code:wght@400&family=Fira+Sans:wght@400;500;600&display=swap`
- Fallback stack: `"Fira Sans", system-ui, sans-serif` and `"Fira Code", ui-monospace, monospace`.

## Money and numbers

- Prices come from the API in **integer cents** and are shown in **Finnish style: `4,50 €`**.
- One helper does it: `new Intl.NumberFormat("fi-FI", { style: "currency", currency: "EUR" }).format(cents / 100)`. Dividing by 100 is only for *display*; no arithmetic is ever done on euros in the frontend.
- A price input takes euros (`4,50` or `4.50`) and is converted back to integer cents before it's sent.

## Spacing

| Token | Value | Use |
| --- | --- | --- |
| `--space-xs` | 4px | Tight gaps |
| `--space-sm` | 8px | Icon gaps, inline spacing |
| `--space-md` | 16px | Standard padding, table cell padding (vertical 8, horizontal 16) |
| `--space-lg` | 24px | Card padding |
| `--space-xl` | 32px | Gaps between sections |
| `--space-2xl` | 48px | Top and bottom page margin |

## Components

**Style: flat.** Surfaces are separated by a 1px border, not by shadows. Hover and focus change colour or opacity only, never size or position.

- **Card:** `--color-surface` background, a 1px `--color-border-subtle` border, radius 8px, padding `--space-lg`. No shadow, no hover effect: cards aren't clickable.
- **Primary button:** `--color-accent` background, white text, padding 8px 16px, radius 6px, weight 500. Hover: slightly darker. Disabled: 50% opacity and `cursor: not-allowed`.
- **Secondary button:** transparent background, a 1px `--color-primary` border and text.
- **Input:** a 1px `--color-border-control` border, radius 6px, padding 8px 12px, font size 16px (smaller fonts make iOS zoom in). Every input has a visible `<label>`. Errors show below the field in `--color-destructive-text`.
- **Table:** a white surface, header row in `--color-muted-foreground` weight 500, row dividers in `--color-border-subtle`. A row gets a hover background (`--color-row-hover`), and it is reachable by keyboard (the SKU or name is a real link).
- **"Out of stock" badge:** shown in the Available column when `available = 0`. Text "Out of stock" in `--color-destructive-text` on `--color-destructive-subtle`, radius 4px, padding 2px 8px, 13px weight 500. The **word** carries the meaning, so it works without colour too (colour blindness, greyscale).
- **Shadows:** only for something that floats above the page (e.g. a dropdown), `0 4px 6px rgba(0,0,0,0.1)`. Nothing floats in the current two screens.

## Interaction and accessibility

- **Focus:** every interactive element shows a 2px `--color-primary` outline with a 2px offset on `:focus-visible`. Never `outline: none` without a replacement.
- **Transitions:** 150ms ease, on colour and opacity only. Under `prefers-reduced-motion: reduce`, transitions are off.
- **Loading and errors:** a loading state while fetching. The API's `{"error": "..."}` message is shown as it is (the messages are written for people).
- **Icons:** none planned. If one is needed, use an SVG icon set, never emojis.

---

## Pre-delivery checklist (run before every UI commit)

- [ ] Text contrast at least 4.5:1, control borders and focus at least 3:1 (use the tokens above)
- [ ] Every interactive element reachable by keyboard, with a visible focus
- [ ] `prefers-reduced-motion` respected
- [ ] No horizontal page scroll at 375, 768, 1024 and 1440px (tables scroll inside their container)
- [ ] Every input has a label; errors are shown as text
- [ ] Prices in `4,50 €` format, numbers in tabular figures
- [ ] `cursor: pointer` on clickable elements, `not-allowed` on disabled buttons
- [ ] No emojis as icons

---

## Curation log

What the generator proposed, and what was changed and why:

| Generated | Problem | Decision |
| --- | --- | --- |
| Page pattern "Feature-Rich Showcase": hero, feature grid, social proof, repeated CTAs | A marketing landing page. This is an internal tool | App layout: header, then content (see Layout) |
| Fira Code for headings, Fira Sans for body | Monospace headings read as code, not as a product | Fira Sans everywhere; Fira Code only for SKUs and ids; tabular numbers for prices and stock |
| Cards with `--shadow-md`, hover shadow, `translateY(-2px)`, `cursor: pointer` | Contradicts its own "flat, no shadows" style and "no layout-shifting hovers" rule; cards aren't clickable | Flat cards: a 1px border, no shadow, no hover |
| Card background `#F8FAFC` | The same as the page background (1.05:1), so cards are invisible | Cards `#FFFFFF` on the `#F8FAFC` page, with a border |
| Page background `#F8FAFC` (reviewed 2026-11-30 with both screens built) | White cards barely separate from the page (1.05:1) | `#F1F5F9`: cards separate about twice as clearly (1.10:1), and everything on the page still passes AA (body 16.3, muted 6.9, headings 9.5, the green back link 5.0, input border 4.3). `#E8EDF2` was rejected: the link drops to 4.7 and the page looks heavy |
| Cool slate + green palette (reviewed 2026-12-01) | Correct and calm, but generic: nothing says "bakery" | **Warm bakery palette** (Simos's choice): cream page `#FAF7F2`, warm stone neutrals (`#1C1917`, `#57534E`, `#78716C`, `#E7E5E4`), espresso headings `#44342A`, amber accent. The first amber, `#B45309`, passed AA but gave the link only 4.7:1 on the cream page, the same margin rejected above, so the accent is the deeper `#A84D08` (5.3:1 on the page, 5.6:1 with white). The red badge and error colours are unchanged (5.9:1 and 6.5:1) |
| Cream page `#FAF7F2` (reviewed 2026-12-01) | Too light: white cards hardly separate from it (1.07:1) | **Warm sand `#F0E8DC`** (Simos's choice): cards separate clearly (1.22:1). A darker page weakens the amber link on it (`#A84D08` would fall to 4.6:1), so the accent deepens to `#9C4508` (5.3:1 on the page, 6.4:1 with white) and the hover to `#7C2D12`. The darker "latte" `#EBE1D1` was considered; it needed an even browner amber for the same margin. Everything on the page still passes AA: body 14.4, muted 6.3, headings 9.8, error text 5.3 |
| "Less boring": a darker tan page `hsl(36, 40%, 60%)` (`#C2A170`), or a page gradient (tried 2026-12-01) | The tan failed AA where it matters: the amber link 2.6:1, muted text 3.1:1, error text 2.7:1; and white cards at 2.4:1 made the frame louder than the data. A full-page gradient changes the contrast across the page and contradicts the flat style | Keep the `#F0E8DC` page and add character in the **header**: an espresso bar (`#44342A`) with cream text (11.1:1), where no data sits. The header's focus ring is cream, because the default espresso ring would be invisible on it. Table row hover got its own token (`#FAF7F2`), so it no longer depends on the page colour |
| Accent `#059669` with black text | Passes (5.6:1), but black on green looks off, and white on it fails (3.8:1) | `#047857` with white text (5.5:1) |
| Input border `#E2E8F0` | 1.2:1, fails the 3:1 rule for controls | `#64748B` (4.8:1); `#E6E8EA` only for decorative dividers |
| Destructive `#DC2626` for all error uses | 4.8:1 is fine for buttons, thin for small text | Kept for buttons; `#B91C1C` (6.5:1) for error text and the badge |
| Button hover `translateY(-1px)`, `transition: all` | Movement without purpose; `all` also animates layout properties | Colour/opacity only, 150ms |
| Modal spec | Nobody asked for modals | Dropped: the forms live on screen 2 |
| `--space-3xl` (hero padding), `--shadow-lg`/`--shadow-xl` | No hero, no modals | Dropped |
| No money format | Prices are integer cents | Finnish style `4,50 €` via `Intl.NumberFormat("fi-FI")` |
| No stock status | `available = 0` looks like any other number | "Out of stock" badge, readable without colour |
