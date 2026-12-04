# Keep-style notes: colours, backgrounds, checklists — design

Date: 2026-12-04. Status: approved by the user.

## Colours
- Eleven colours plus none: red, orange, yellow, green, teal, cyan, blue, purple, pink, brown, grey.
  The existing names stay valid; stored hex values are still accepted.
- The whole card and note window are tinted, with separate light and dark shades. A test checks
  text contrast for every shade.
- A palette button on the card and in the note window; in view mode the change is saved at once.

## Backgrounds
- Eight own SVG patterns: lines, grid, dots, waves, hills, mountains, leaves, crumbs.
- Drawn as masks tinted with the text colour at low opacity, so they combine with every colour.
- New note field `background` (migration v5); the server accepts only the listed names.

## Checklists
They stay inside the rich text editor.
- Indent and outdent buttons (and Tab); no depth limit.
- A drag handle reorders an item, with its sub-items, among its siblings (mouse and touch).
- Ticking in view mode is saved at once.
- Ticking a parent ticks its sub-items; unticking a sub-item unticks its parents.
- In view mode and on cards, completed items are gathered under a collapsible "N completed".
  While editing they stay in place, struck through. The stored document is not reordered.
- Secret notes: ticking in view mode is disabled, because saving needs the vault password.
- Fix: the checkbox of an item with sub-items aligns with its first line.

## Order
1. Colours  2. Backgrounds and migration  3. Checklists: ticking and completed, indent, dragging.

## Verification
Tests first (migration, validation, checklist logic, contrast), then headless browser flows on wide
and 390 px screens with light and dark screenshots.

## Out of scope
Personal images, reminders, sharing, archive. No new dependencies.
