---
name: concord-ui-design
description: Design or verify a visual UI or UX change, wireframe, mock or preview, or ask for UI/UX approval; verify the render in a browser.
---

# UI design

Choose the job before drawing:

- **Apply** (default): follow the Product's approved design direction, if it
  has one; otherwise follow its existing system. Where the assignment pins a
  choice, follow it exactly. Do not restyle beyond the assignment. Name each
  deliberate deviation and its reason. If the system itself is the problem,
  report it; do not fix it by drift.
- **Evolve** only when asked to move the look or design system forward. Set
  audience, job, tone and what must stay recognisable before drawing. Read
  [direction.md](direction.md). Gather current references of real shipped
  screens close to the subject and record what each contributes. Render two or
  three genuinely different directions on the same real screens with the same
  real content, including a dense screen and a narrow width. Vary structure,
  density, type or colour logic, not just the colours of one layout. For each,
  state the idea in one sentence, what changes from today's system, its cost
  and accessibility risk. Recommend one; always include keeping the current
  system as an option. Stop for the operator's choice. After the choice, record
  the approved direction in the Product's own design documents: date, chosen
  version, principles, token changes, what it replaces and review date.
  Production screens change only in later apply work.

This portable method adds no workflow step or check and grants no authority.
[Method admission](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/decisions/CD-0246-concord-ships-portable-engineering-methods.md)
and [operator approval](https://github.com/Sharper-Flow/concord/tree/main/.concord/law/decisions/CD-0243-four-roles-and-six-operator-approval-classes.md)
govern its use.

## Ground the choices

Read the shipped UI: components, colour and spacing tokens, type scale, corners,
elevation, icons and voice. Where no design system exists, derive the minimum
palette, type scale, spacing and component shapes from the strongest screens;
say it is derived. Use real names, states and numbers in the user's words.
Placeholder words hide layout problems.

Every element, colour, border, motion and word must help the person understand
state, see priority or act, or express something true of the subject. If it only
looks designed, remove it. Could this screen belong to any other Product? If so,
return to the subject. Swapping fashionable looks or following a list of bans
is not a direction. Decoration is legitimate when the subject supports it.

For working screens, keep the normal state quiet and make only what needs
attention stand out. Serve the experienced daily user as well as the first
visit. Prefer more useful data in view without adding decisions; keep positions
and behaviour stable. Use conventional plain labels. Do not caption what is
already visible, leak brief, implementation or database terms into the interface,
or badge a normal permanent state.

Empty, error and loading states are design content. Name what happened and the
next step in the interface's voice.

## Accessibility

WCAG 2.2 AA is the pass/fail floor. Check all success criteria the change
touches, at least text contrast (1.4.3), controls and graphics contrast
(1.4.11), text spacing (1.4.12), visible focus (2.4.7), focus not obscured
(2.4.11) and target size (2.5.8). Also check animation from interactions
(2.3.3), which is level AAA, and report it separately from the AA floor.
For text spacing, apply all four user overrides together without changing
anything else, each relative to the font size: line height at least 1.5
times, spacing after paragraphs at least 2 times, letter spacing at least
0.12 times, and word spacing at least 0.16 times. Skip only a property the
text's language and script do not use. No content or functionality may be
lost. This tests tolerance of user overrides; it does not prescribe authored
values. The criteria links are pinned in the skills README.

Prefer semantic HTML before ARIA: native buttons, links, labels and tables.
Label every form control, name icon-only controls for assistive technology and
hide decorative icons from it. Make every interactive element keyboard
operable with visible focus; never remove focus without a replacement. Announce
meaningful asynchronous updates in a polite live region. Respect reduced
motion with a calmer variant or no non-essential motion.

Never claim WCAG 3 conformance. Where the change touches them, check these
early-adoption items from its Working Draft of 10 September 2026. Report them
separately from WCAG 2.2 results; an unmet item is not a WCAG 2.2 failure:

- Honour user font size, icon size, colour scheme, magnification and motion
  settings.
- Keep non-essential motion to five seconds or less.
- Explain why a visible control is disabled and how to enable it.
- Keep error messages until resolved or dismissed.
- Explain benefits, risks and consequences of legal, financial, privacy and
  security choices.

The draft has not chosen a contrast measure. WCAG 2.2 ratios decide contrast;
another contrast method is a second opinion only.

## Interface rules worth checking

Adapt these to the Product's stack and conventions:

- Actions are buttons and navigation is links; a clickable element that is
  neither is a defect.
- Forms use appropriate input types, allow paste, keep the submit control
  enabled until the request starts, show errors inline beside their field and
  move focus to the first error.
- Motion animates transform and opacity, names transitioned properties rather
  than transitioning everything, stays interruptible and offers a pause for
  autoplaying motion.
- Text keeps a readable line length; containers wrap or truncate long content;
  images have dimensions to avoid layout shift; numeric columns use tabular
  figures.
- The URL reflects meaningful UI state for linking and recovery. Confirm
  destructive actions first or offer undo.
- Touch targets are large enough; every gesture has tap and keyboard equivalents.
- Hover and pressed states increase prominence. A dark theme declares its
  colour scheme so native controls follow it.

## Preview and approval

Before changing Product code, inspect mockups attached or linked to the ticket.
Reuse one that is inspectable, has an identifiable exact version and covers the
requested design. Supplement only material decisions it does not cover; if
none is suitable, prepare an inspectable preview. If the ticket cannot be read,
get its mockups from the caller or report the gap.

Choose a preview that answers the question: compare look-and-feel variants side
by side, make flows clickable and show difficult states. A static mock,
throwaway route or real change on a branch may serve. Throwaway preview code
must be trivially runnable, have no persistence and surface its state; fold
decisions into the real work, never land throwaway code on the default branch.
A branch running the real change may become the change through normal review
and approval.

Identify the exact version: base commit plus diff or snapshot identity for
code, stable attachment or snapshot for a non-code artifact. Unversioned
material cannot be reviewed or approved.

UI/UX approval belongs to the operator. The agent holding the conversation
presents inspectable material and its exact version, asks, and records the
answer in the work record; a delegated helper returns both to its caller and
does not ask the operator. Minor corrections with no new design or
interaction need no fresh approval. A ticket attachment, preview request,
passing check, approved plan or agent preference is not approval. Approval must
cover the exact version presented.

For evolve work, before presenting, the caller obtains a critique from a fresh
context that did not build the screens. It names faults as screen, element and
what is visibly wrong; it gives no score and no approval. Fix those faults or
present them with the directions.

## Ask for approval

For every UI/UX approval question and every pause for a UI decision, whichever
route asks it, embed screenshots of the exact material and version in a comment on
the linked Linear issue; a question asked in Linear embeds them in that comment.
Without a linked issue, give the screenshots' locations with the question. Link the
running development preview whenever the operator can reach it. Screenshots only in
issue Resources, or a link alone, do not satisfy this rule. Use synthetic or
redacted development material with no credentials or private details. For early visual or preview approval, show inspectable material and its version,
ask an ordinary question and record the answer in the existing work record.

## Verify the render

Use browser tooling exposed by the host; do not assume or install a provider.
Before acting, open the affected view, wait for it to settle, capture a
screenshot and interact through real controls. Capture affected states and
widths, including empty and error states and the text-spacing override. Open
every captured screenshot and write one specific observation about it before
editing again or reporting. An unopened screenshot is not evidence.

Check desktop and narrow widths, horizontal overflow, clipped text, keyboard
path and visible focus, enlarged text and the text-spacing override, reduced
motion, colour scheme where supported, and console errors. With spacing
overrides, check for clipped or overlapping text, truncation without a control
or link to reveal it, and controls that no longer fit or operate. Run an
automated accessibility scan when the host or Product exposes one; it finds
only some problems. Fix faults, look again, and stop when no visible fault
justifies another edit.

Report each check and its result, each screenshot observation, criteria checked,
deliberate deviations, console errors, exact preview version and approval
status. Report anything not run, unavailable browser tooling and inaccessible
previews as gaps, not passes.
Do not report the visual work done without viewing and checking its render.
