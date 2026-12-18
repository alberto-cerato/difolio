# CLI and comparison PDF contract

This is a correction to the existing comparison, not a new command. It refines [the project contract](../../../docs/difolio_project_specification.md) for pages occupied by continuing text.

```text
difolio <old.pdf> <new.pdf> [-o <diff.pdf>] [--palette default|colorblind]
        [--no-summary] [--show-connectors] [--show-shifts] [--pages <range>]
```

`--output` remains the long form of `-o`. Default output is `diff.pdf`. No new flags, configuration, interactive prompts, files or runtime dependencies. Keep atomic output replacement and input protection. Success, including zero changes, returns `0`; runtime/I/O failures return `1`; invalid arguments return `2`. Errors go to stderr.

## Observable behavior

| Input situation | Comparison PDF | Scorecard and index |
| --- | --- | --- |
| Same words regrouped, rewrapped or carried across pages | Both versions remain visible; unchanged text receives no edit marks or margin bars. | No content count or row for movement alone. |
| Edit inside a moved paragraph, list or footnote | Mark changed words in their actual old/new locations, preserving the original layout. | Include each affected spread with its actual local changes. |
| Page occupied by continuing text without a single counterpart | Place the real page on its original side; leave the equally sized opposite slot white, without hatching or a structural label. | No synthetic change. A genuine edit on that page still produces a row naming the present page only, e.g. `Spread 11 (New p.11)`. Never show `p.0`. |
| Mixed one-sided page: a continuation plus a separate inserted or removed section | Show the structural placeholder for the independent section. Mark only unmatched words; do not mark the carried-over passage. | One structural row. Use the actual change records, not an extra page increment. |
| Independent insertion or removal, including a blank page | Keep `PAGE ADDED` on the left or `PAGE DELETED` on the right, with hatching. | Keep the structural row and count at least once, without incrementing nonempty records again. |
| Changed running text, printed page number, contents reference, punctuation, numeric value or lexical hyphen | Mark the difference in its own region. Do not extend the highlight into unchanged prose. | Report actual edits even when mechanically caused by pagination. |
| Real asset change | Preserve existing asset outlines and badges, including assets on a one-sided page. | Include visual asset changes in the corresponding spread totals. |

A local replacement inside a continuing passage does not by itself make a new section. For example, on a one-sided spread a changed word between two parts of an existing list remains an edit on overflow. A distinct new heading and its new body following that list make the page structural. When continuation cannot be established, retain the structural label, in either direction.

Every input page appears exactly once in order on its own side in a full comparison. Spread count is the number of aligned slots, not the number of changed pages. The default PDF includes summary and continuation pages as needed. Its scorecard sums the displayed spread records; the index links each changed spread once and shows both source numbers if paired. A one-sided row names only the present source (`Old p.N` or `New p.N`); only a genuine structural row adds `DELETED` or `ADDED`. No absent page number is printed. Summary pagination must not change destinations.

## Existing options

- `--pages` selects 1-based aligned spread indices **after** matching the complete documents. Keep original spread and source page numbers. Restrict totals, index and link targets to the selection; a selection containing only unchanged overflow is valid and reports zero changes.
- `--no-summary` removes all summary pages, not comparison spreads or edit marks.
- `--show-shifts` adds only movement outlines for unchanged material moved across pages or beyond the existing threshold. It cannot change totals or index membership.
- `--show-connectors` never draws across spreads or into a missing slot. `--palette colorblind` changes styling, not matching, counts or page placement.

## Thesis acceptance example

The full comparison must retain both rewrites (old 10 → new 10 and old 15 → new 16), page 2 contents updates and the comma on old 32 → new 33. The continuation on new 11 is not a whole-page addition. No fixed count of changed spreads is promised: a real footer number change remains reportable. See the [validation guide](../quickstart.md).
