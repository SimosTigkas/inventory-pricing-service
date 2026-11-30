# Design System: Merchant Dashboard

**Project:** inventory-pricing-service frontend
**Generated:** 2026-11-29 with the `ui-ux-pro-max` skill (category: Inventory & Stock Management), then **curated by hand**. Every change from the generated output is listed under [Curation log](#curation-log) with its reason.

**What this is:** an internal tool for one bakery merchant. People open it to *work*: scan stock, change a price, restock, check who changed what. So the design favours density, readability and calm over decoration. There is no marketing content.

All contrast ratios below were measured with the WCAG 2.x formula. The targets are **4.5:1** for text and **3:1** for control borders and focus rings.

---

## Layout

- **App layout:** a slim header (product name), then the content area. No hero, no landing sections, no CTAs.
- **Screen 1, items:** a table of items with stock (SKU, name, price, on hand, reserved, available). Pagination with "Next" (keyset, `next_after`). A row opens screen 2.
- **Screen 2, item detail:** price and stock at the top, the change-price and adjust-stock forms, then the price history (newest first).
- **Max content width:** 1200px, centred. Tables scroll horizontally *inside their own container* on narrow screens; the page itself never scrolls sideways.
- **Breakpoints to check:** 375, 768, 1024, 1440px.

## Colour tokens

| Token | Hex | Use | Contrast |
| --- | --- | --- | --- |
| `--color-background` | `#F1F5F9` | Page background, table row hover | n/a (see the curation log, 2026-11-30) |
| `--color-surface` | `#FFFFFF` | Cards, table background | 1.10:1 vs page, so surfaces also get a border |
| `--color-foreground` | `#0F172A` | Body text | 17.9:1 on surface, 16.3:1 on page |
| `--color-muted-foreground` | `#475569` | Secondary text, table headers | 7.6:1 on surface |
| `--color-primary` | `#334155` | Headings, secondary buttons, focus ring | 10.4:1 on surface |
| `--color-accent` | `#047857` | Primary buttons (white text), links | 5.5:1 with white |
| `--color-on-accent` | `#FFFFFF` | Text on accent | 5.5:1 |
| `--color-border-control` | `#64748B` | Input and select borders | 4.8:1 on surface |
| `--color-border-subtle` | `#E6E8EA` | Table row dividers, card borders (decoration only) | 1.2:1 (fine: not a control) |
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
- **Table:** a white surface, header row in `--color-muted-foreground` weight 500, row dividers in `--color-border-subtle`. A clickable row gets a hover background (`--color-background`) and `cursor: pointer`, and it is reachable by keyboard (the SKU or name is a real link).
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
| Accent `#059669` with black text | Passes (5.6:1), but black on green looks off, and white on it fails (3.8:1) | `#047857` with white text (5.5:1) |
| Input border `#E2E8F0` | 1.2:1, fails the 3:1 rule for controls | `#64748B` (4.8:1); `#E6E8EA` only for decorative dividers |
| Destructive `#DC2626` for all error uses | 4.8:1 is fine for buttons, thin for small text | Kept for buttons; `#B91C1C` (6.5:1) for error text and the badge |
| Button hover `translateY(-1px)`, `transition: all` | Movement without purpose; `all` also animates layout properties | Colour/opacity only, 150ms |
| Modal spec | Nobody asked for modals | Dropped: the forms live on screen 2 |
| `--space-3xl` (hero padding), `--shadow-lg`/`--shadow-xl` | No hero, no modals | Dropped |
| No money format | Prices are integer cents | Finnish style `4,50 €` via `Intl.NumberFormat("fi-FI")` |
| No stock status | `available = 0` looks like any other number | "Out of stock" badge, readable without colour |
