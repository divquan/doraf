# Design system

One system for the three web apps: the storefront, the agent portal, and
administration. The tokens are in
[`packages/ui/src/styles/globals.css`](../../packages/ui/src/styles/globals.css)
and the components in `packages/ui/src/components`. This page says what they are
and why. `pnpm design:check` fails when a screen steps off the scale, and CI runs
it on every push.

## The idea

Everything comes from the logo: slate ink, and one orange tick.

- **Ink** is text and the main button.
- **The tick** means _chosen, current, or done_. It marks the page you are on, the
  step you are at, the field you are in, and the payment that went through. It is
  never a button and never decoration, so when a buyer sees it they know.
- **The slip** is how vouchers look: a card with a tear line, and the serial number
  and PIN in fixed-width type.

Nothing else decorates a screen. There are no gradients, no coloured panels, and
no icons beside headings.

## Rules for a screen

1. One main button, and it says what happens: "Send GH₵10.00", not "Submit".
2. The page title is the only place that names the page. No breadcrumb repeats it
   and no description explains it, unless the reader needs the sentence to act.
3. Lead with what needs doing, then money, then the rest. If nothing needs doing,
   say so in one line.
4. Money is always `GH₵1,811.40`, through `money()`. The word is "withdraw".
5. Show a zero only when the zero is news.
6. A reference is small and in fixed-width type. It is never a title.
7. Something that cannot be undone says so, in the dialog, before the button.
8. An error says what is wrong and how to fix it, next to the field.
9. A form that loses work when it closes is a page, not a dialog, and it warns
   before leaving.
10. Sentence case, plain words. Buyers and agents read this on small phones,
    often in a second language.

## Spacing

| Step | px  | Used for                                       |
| ---- | --- | ---------------------------------------------- |
| `1`  | 4   | Label to its hint, lines that belong together  |
| `2`  | 8   | Icon to text, button to button, label to field |
| `3`  | 12  | Inside controls                                |
| `4`  | 16  | Inside cards on phones, page margin on phones  |
| `6`  | 24  | Inside cards on larger screens, field to field |
| `8`  | 32  | Section to section                             |
| `12` | 48  | Page to its edge on large screens              |

There are no other steps and no arbitrary values. Sizes such as icons and column
widths sit on the 4-point grid.

## Type

Reddit Sans for everything, and Reddit Mono for serial numbers, PINs, codes, and
references. The old fonts had no cedi sign, so every price showed a ₵ borrowed
from another font. Reddit Sans has its own, and figures that line up in columns.

| Token       | Size / line | Weight   | Used for                             |
| ----------- | ----------- | -------- | ------------------------------------ |
| `text-xs`   | 12 / 16     | 400, 500 | Badges, table headings, references   |
| `text-sm`   | 14 / 20     | 400, 500 | Body text, buttons, table cells      |
| `text-base` | 16 / 24     | 400–600  | Section headings, inputs on phones   |
| `text-lg`   | 20 / 28     | 600      | Dialog titles, prices                |
| `text-xl`   | 24 / 32     | 600      | Page titles, amounts                 |
| `text-2xl`  | 32 / 40     | 600      | Public page titles                   |
| `text-3xl`  | 48 / 52     | 600      | One amount or one headline on a page |

There are three weights: 400, 500, and 600. Line height and tracking belong to the
size and are never set on a screen. Inputs are 16 px on phones, because iOS zooms
into anything smaller.

## Colour

| Token                                           | Meaning                                                    |
| ----------------------------------------------- | ---------------------------------------------------------- |
| `background`, `card`, `popover`                 | The page, a surface on it, something floating              |
| `muted`, `accent`                               | A quiet fill; the fill of a hovered or selected row        |
| `foreground`, `muted-foreground`                | Text, and text that supports it                            |
| `primary`, `primary-hover`                      | The main button                                            |
| `mark`, `mark-subtle`                           | The tick: chosen, current, done. Also the focus ring       |
| `success`, `warning`, `destructive` (`-subtle`) | It worked; it waits for you; it failed or cannot be undone |
| `border`, `input`                               | Lines between things; the edge of a control                |

A colour never carries a meaning alone; there is always a word with it. An unpaid
order is grey and not red, because nothing went wrong. Every text pair has a
contrast of at least 5.1 to 1, and the tick at least 4.1 to 1, in light and in dark
(WCAG AA asks for 4.5 and 3). The agent and administration apps follow the device
or the choice in Settings. The storefront is light, because buyers often read it
outdoors.

## Edges and depth

| Token          | Value | Used for                |
| -------------- | ----- | ----------------------- |
| `rounded-sm`   | 4     | Badges, links           |
| `rounded-md`   | 8     | Buttons, fields, alerts |
| `rounded-lg`   | 12    | Cards, dialogs          |
| `rounded-full` | –     | Dots only               |
| `shadow-float` | –     | Menus and pop-ups       |
| `shadow-modal` | –     | Dialogs and sheets      |

A line gives structure, and a shadow means that something floats. A card on the
page therefore has a line and no shadow.

## Icons

Hugeicons, stroke style, 1.75 px stroke, through `<Icon>`. There are three sizes:
16 beside text, 20 in navigation, 24 alone. An icon is there to be recognised
faster than a word, as in navigation, copy, and close. An icon without a visible
word has a label for screen readers. The tick is drawn from the logo and is not a
Hugeicon.

The tab icon is the tick on an ink tile, because the full mark turns to grey noise
at 16 px. Home screens use the full mark. `original-logo.png` is the artwork that
the vectors were traced from.

## Interaction

| State    | What happens                                                                       |
| -------- | ---------------------------------------------------------------------------------- |
| Hover    | The fill or the edge gets one step stronger, in 150 ms                             |
| Focus    | A 2 px ring in the mark colour, 2 px away; fields take it on their edge            |
| Working  | The button keeps its width and label, shows a spinner, and cannot be pressed twice |
| Done     | A green line says what happened. The tick is drawn once, only after a payment      |
| Disabled | Used only while something is missing on the same screen                            |
| Selected | The `accent` fill, with the tick or a mark-coloured icon                           |

Controls are 40 px high, 32 px inside tables, and 48 px for the one action on a
public page. Smaller ones keep a 44 px touch area through `touch-target`. Dialogs
come up from the bottom on phones. Motion stops when the device asks for that.

## What changed, and why

| Before                                                                                                  | After                                                               | Why                                                     |
| ------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------- | ------------------------------------------------------- |
| Two brand marks, three kinds of type, radii from 8 to 32 px, and borders, rings and shadows on one card | One logo drawing, one typeface, three radii, and lines only         | Consistency first; nothing to compare or decode         |
| Logo files of 270 KB, pictures wrapped in SVG                                                           | 6 KB of real vectors that follow light and dark                     | Buyers pay for data                                     |
| "GH₵15.00", "GHS 379.00", "+ GHS 16.00"                                                                 | One format everywhere                                               | Money must never need a second look                     |
| Administration opened on a wall of equal cards led by "Outbox Event Processing Latency"                 | To do, Money, Checkers, Activity, then System checks in plain words | The first question is "what needs me?"                  |
| Order tables cut off at 1280 px and unreadable on phones, led by 28-character references                | Two-line rows that fit, and a list on phones                        | The reference is for looking things up, not for reading |
| Adding stock happened in a dialog that lost every typed PIN when it closed                              | A page: enter, check, add, with a warning before leaving            | Protects an hour of typing                              |
| Raw words such as "otp", "success" and "COMPLETE"                                                       | "Needs code", "Paid", "Delivered"                                   | Speak the reader's language                             |
| Unpaid orders in red, and a red button on every product                                                 | Red only for failures and for what cannot be undone                 | Red has to mean something                               |
| Products below the fold in a shop, under an empty banner, with each price shown twice                   | Products first, with one price and one Buy button each              | A buyer came for one thing                              |
| Confetti, gradients, quick links, "coming soon" cards, zero counters                                    | Removed                                                             | None of it helped anyone act                            |
| Two store editors, two "WhatsApp" buttons, two progress counters                                        | One of each                                                         | Choosing between two equal things is a pause            |

Routes that moved in the agent portal redirect: `/pricing` to `/my-store`,
`/sales` to `/orders`, and `/wallet` and `/withdrawals` to `/earnings`.

### Defects found on the way

These were wrong before and are fixed:

- A withdrawal that the API refused was shown as submitted.
- "Resend code" never sent anything.
- "Upload image" always failed; it is now a web address.
- Text fields of a store could not be emptied, and its link could not be changed
  after the setup.
- Agents could read internal approval notes.
- Two price changes within a minute clashed.
- `/orders` in administration was not behind the sign-in check.
- On the own address of a shop, "See your codes", the terms, and the privacy page
  led to a 404. A mistyped shop link showed a bare "404" too.
- The API allowed 20 session checks a minute for an address, so a busy operator,
  or two in one office, got an error page. It allows 240 now.

### Asked for elsewhere, and still missing

These need API work and were not hidden behind a "coming soon": low-stock
thresholds, a preview of the agent prices that a range change moves, disputes,
exports, an audit explorer, and an agent's sales value for each period.
