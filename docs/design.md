# Design — "sticker desk"

Design a website for: **Toyoko — a dashboard that deploys and monitors Docker apps from Git (like Argo CD, but for Docker).**

Use a "sticker desk" style: soft, cute and hand-made, like stickers and doodles on a pastel desk. It should feel playful and cozy but still clean and easy to read.

## Mood
- Pastel, kawaii, scrapbook feeling, a bit of retro game charm (some 8-bit details)
- Everything looks like a sticker: white die-cut edges, slightly tilted, sitting a little above the page
- Warm brown text instead of black, so nothing looks harsh

## Colors (use CSS variables so the whole palette can be swapped)
Add a theme picker with 5 palettes. Each palette has: bg (page), skyTop (top of the page gradient), fill (soft accent for buttons/badges), strong (text-safe accent for links/icons, at least 4.5:1 contrast on white), deep (darker edge under badges), ink (text on fill), chip / chipInk (tags), and 3 light tints for placeholders.
- Sky:      bg #DDEDF5, skyTop #B5DBEF, fill #A6D8EE, strong #2F7799, deep #78B6D3, ink #1E4E66
- Pink:     bg #F6E6E8, skyTop #F0C9D2, fill #F4C3CB, strong #A04B62, deep #DE96A5, ink #6B2537
- Mint:     bg #DFF2EA, skyTop #BDE6D4, fill #A8E0C6, strong #2C7A5B, deep #7CC4A4, ink #1D4D3A
- Lavender: bg #E9E5F7, skyTop #D2CAF0, fill #CBC2F0, strong #5E4FA8, deep #A497DA, ink #3A2E78
- Peach:    bg #FBEBDD, skyTop #F7D3B5, fill #F8C9A4, strong #A9531C, deep #EBA97A, ink #6A3010

Text colors stay the same in every theme (warm browns): body #5C4B47, headings #6E4F48, dark #4F3B36, muted #7D6A65, outline for doodles #5B4038.

When the user switches themes, the colors fade smoothly into the new palette over about 1.4s (register the variables with @property so they can animate). Show the theme picker as small round color swatches; the selected one gets a dark outline and a little pop animation.

## Background
- A vertical gradient from skyTop down to bg over about 1200px
- A subtle paper-grain texture over the whole page
- Small hand-drawn line-art stickers (cat, game controller, mug, plant, floppy disk, slime, sparkles) placed in the side margins on wide screens, with a white die-cut outline and a soft shadow. Some sparkles twinkle slowly.

## Typography
- Main font: M PLUS Rounded 1c (weights 400–800). Headings are extra bold.
- Handwritten notes: Gaegu, bold, tilted about -3deg, in the strong accent color. Use it for small comments next to headings ("new!", "my faves ♡").
- Pixel font: DotGothic16, only for 8-bit details like a mascot's speech bubble.
- Name or hero text looks like a sticker: thick white text-shadow on all sides plus a soft drop shadow.

## Components
- Cards: white at 94% opacity, 3px solid white border, 22px corner radius, a double "lifted sticker" shadow (a solid 6px drop plus a soft 22px blur, both tinted with the theme color). On hover they lift 6px and tilt -0.8deg with a bouncy spring easing: cubic-bezier(.3, 1.6, .5, 1).
- Section headings: a 42px rounded-square icon badge in the fill color, rotated -6deg, with a solid 4px "deep" shadow under it. The title is extra bold, with a highlighter stripe in the fill color across the bottom half of the text (an angled linear-gradient).
- Buttons: pill shaped, fill-color background, ink-color text, extra bold, with the sticker shadow.
- Tags/chips: pill shaped, chip background, chipInk text.
- Search bar: pill shaped, white input joined to a fill-colored search button on the right.
- Status pill (e.g. "Open for work"): white pill with a small green dot.
- Image placeholders: use the theme tints plus the paper grain, not stripes or grey boxes.

## Layout
- Desktop: 3 columns. Left side nav (about 220px), main content in the middle, a widget rail on the right (about 300px) for small cards like a music player or status. Content max width about 1920px.
- Top bar: mascot logo badge + name on the left, search in the middle, theme swatches + main call-to-action button on the right.
- Tabs to filter the sections.
- On mobile it collapses to one column, the side stickers are hidden, and the search moves to its own row.

## Personality details
- A small pixel-art mascot that slowly flies around the screen, faces the way it's moving, bobs up and down, and shows a pixel-style speech bubble (white with a thick brown border and a hard offset shadow) when clicked.
- Little bouncy pop-in animations for big headline words (scale from 0.3, overshoot, settle at a -3deg tilt).
- Smooth scrolling.

## Accessibility
- Respect prefers-reduced-motion: turn off the flying, bobbing, twinkling, hover tilts and color fades.
- Accent text must keep at least 4.5:1 contrast on white. Use visible focus rings in the strong color. Touch targets at least 44px.

Tech (optional): Next.js + Tailwind CSS, Framer Motion for animation, lucide-react icons.

---

## Toyoko notes (added for this project)

These fill gaps in the brief above so the dashboard can be built from it.

- **Stack conflict:** the brief suggests Next.js, but this project is Vite + React (`web/`). Keep Vite. Framer Motion is optional; the animations here are plain CSS keyframes. Tailwind v4 and lucide-react are already installed.
- **Chip and tint colors** (the brief names them but gives no values):

  | Theme | chip | chipInk | tint 1 | tint 2 | tint 3 |
  |---|---|---|---|---|---|
  | Sky | #D3ECF7 | #1E4E66 | #E6F4FA | #D3ECF7 | #C2E3F2 |
  | Pink | #FADCE1 | #6B2537 | #FCEBEE | #F9DCE1 | #F5CDD5 |
  | Mint | #D3F0E3 | #1D4D3A | #E8F7F0 | #D3F0E3 | #C0E9D7 |
  | Lavender | #E2DDF8 | #3A2E78 | #F0EDFB | #E2DDF8 | #D6CFF4 |
  | Peach | #FDE3CF | #6A3010 | #FEF1E6 | #FDE3CF | #FBD6B9 |

- **Status colors** (same in every theme, all at least 4.5:1 on white, always shown with an icon and a word, never color alone):
  healthy #2C7A4B, progressing #2F6F99, degraded #B23A3A, out of sync #9A5B00, unknown #7D6A65.
- **Monospace** for container names, image tags, commits and logs: Geist Mono.
- **Dashboard mapping:** the right "widget rail" holds host status and recent syncs on the Applications screen, and becomes the container details drawer on the app screen. Doodle stickers go in empty corners (sidebar bottom, map background), since a dashboard rarely has side margins.
