---
description: "Ask questions from a hobnob task in a get: step. Text boxes, menus, multi-selects, file pickers and secrets, with options built from earlier steps."
---

# Prompts

A `get:` step asks whoever is running the task for a value, and stores the
answer in a variable:

```yaml
tasks:
  ask-trivia:
    steps:
      - get:
          - CATEGORY:
              info: Which category?
              default: general_knowledge
      - run: curl -s "https://the-trivia-api.com/v2/questions?limit=1&categories={{.CATEGORY}}"
```

The person sees a card, with the answer filled in to start with. Enter keeps it:

```
╭─ ask-trivia » CATEGORY ──────────────────────────────────────────────────╮
│                                                                          │
│  Which category?                                                         │
│                                                                          │
│  › general_knowledge                                                     │
│                                                                          │
╰──────────────────────────────────────────────────────────────────────────╯
 enter confirm
```

The answer is then logged as a variable line:

```
ask-trivia » CATEGORY=general_knowledge
```

If the variable is already set, hobnob doesn't ask. So the same task asks a
person, but takes the value straight from a command-line argument:

```bash
hobnob ask-trivia                     # asks for a category
hobnob ask-trivia CATEGORY=history    # doesn't ask
```

It doesn't matter how the variable was set. An earlier step, an env file or
your shell's environment all count.

That includes a [`vars:`](./variables.md#variables-for-the-whole-file)
default, so a prompt for a name in `vars:` never appears. To suggest a value
and still ask, use the prompt's own `default:` instead.

## Menus

`options:` turns the prompt into a menu. Add `multi: true` to let the person
pick several, and the variable holds a list:

```yaml
tasks:
  quiz:
    steps:
      - get:
          - CATEGORIES:
              info: Which categories?
              options: [history, science, music]
              multi: true
```

```
╭─ quiz » CATEGORIES ──────────────────────────────────────────────────────╮
│                                                                          │
│  Which categories?                                                       │
│                                                                          │
│    ◉ history                                                             │
│  ▶ ◉ science                                                             │
│    ○ music                                                               │
│                                                                          │
╰──────────────────────────────────────────────────────────────────────────╯
 type to filter • ↑↓ move • space tick • enter confirm
```

Type to filter a menu. In a `multi:` menu, space ticks or unticks the
highlighted item, and enter confirms.

## Explaining the options

Write an option as `name: info` and the info shows beside the name. Only the
name is stored. Plain strings can be mixed in:

```yaml
tasks:
  switch:
    steps:
      - get:
          - BRANCH:
              info: Which branch?
              options:
                - main: 2 hours ago
                - fix/crash-on-start: last week
                - develop
```

```
╭─ switch » BRANCH ────────────────────────────────────────────────────────╮
│                                                                          │
│  Which branch?                                                           │
│                                                                          │
│  ▶ main                2 hours ago                                       │
│    fix/crash-on-start  last week                                         │
│    develop                                                               │
│                                                                          │
╰──────────────────────────────────────────────────────────────────────────╯
```

In the terminal the info sits dimmed in a column beside the names, and a long
one is cut off with `…` so each option stays on one line. In the browser it
sits under the name on the card. Typing searches the name and the info
together, and highlights what matched in both.

The info is a template, filled in when the prompt opens, so it can show a
value from an earlier step. A [secret](./secrets.md) in it shows as `****`.

## Letting people type their own answer

A menu is closed: the answer must be one of the options. Add `freeform: true`
and the options become suggestions, so the person picks one or types their
own:

```yaml
tasks:
  switch:
    steps:
      - get:
          - BRANCH:
              info: Which branch?
              options:
                - main: 2 hours ago
                - fix/crash-on-start: last week
                - develop
              freeform: true
```

```
╭─ switch » BRANCH ────────────────────────────────────────────────────────╮
│                                                                          │
│  Which branch?                                                           │
│                                                                          │
│  › fix▏                                                                  │
│  ──────────────────────────────────────────────────────────────────────  │
│  ▶ fix/crash-on-start  last week                                         │
│    other › fix                                                           │
│                                                                          │
╰──────────────────────────────────────────────────────────────────────────╯
 type to filter • ↑↓ move • enter select • esc clear
```

Under the options sits a row that is always there, `other ›`, dim until the
cursor reaches it. What you type searches the options and fills that row too.
If nothing matches, the cursor lands on the row, so enter takes the text. To
write an answer without searching, move down to the row, before or after a
search: the options then stay unfiltered, and the text is the answer. If you
reached the row only because nothing matched, the text is still a search. Clearing text written in the row keeps the cursor
there; clearing a search puts the cursor back on the first option.

`freeform:` also works with `options: .BRANCHES`. A typed answer still has to
pass `match:` and `check:`: a refusal shows its reason and keeps the text.
Text equal to an option picks that option.

## Letting people type several answers

With `multi: true`, `freeform: true` adds the same `other ›` row. Enter
on it adds what you typed as a ticked row and keeps the cursor there, ready for
the next one. A second enter, with the row empty, confirms. The card shows
`urgent` after it was added:

```yaml
tasks:
  label:
    steps:
      - get:
          - LABELS:
              info: Which labels?
              options: [bug, chore]
              multi: true
              freeform: true
```

```
╭─ label » LABELS ─────────────────────────────────────────────────────────╮
│                                                                          │
│  Which labels?                                                           │
│                                                                          │
│    ○ bug                                                                 │
│    ○ chore                                                               │
│    ◉ urgent                                                              │
│  ▶ other › type your own                                                 │
│                                                                          │
╰──────────────────────────────────────────────────────────────────────────╯
 ↑↓ move • enter confirm
```

Leave out `options:` and `freeform:` and the prompt is a `+` row alone, a
list you build by typing. `multi: true` is all it takes:

```yaml
tasks:
  label:
    steps:
      - get:
          - LABELS:
              info: Which labels?
              multi: true
```

An entry you added stays in the list when you untick it, so you can tick it
again. Text equal to an option or an earlier entry ticks that one instead of
adding a copy. The answer is the options in their own order, then your entries
in the order you added them.

## Menus from live data

`options:` can be a variable holding a list, so a menu can come from an
earlier step. The trivia API's `/metadata` counts questions per category, and
`keys` turns those counts into a list of category names:

```yaml
tasks:
  ask-trivia:
    steps:
      - run: curl -s https://the-trivia-api.com/v2/metadata
        into:
          - CATEGORIES: stdout.byCategory | keys
      - get:
          - CATEGORY:
              info: Which category?
              options: .CATEGORIES
```

## Checking an answer

`check:` is a shell condition the answer must pass. If it fails, the prompt
asks again:

```yaml
tasks:
  quiz:
    steps:
      - get:
          - COUNT:
              info: How many questions?
              default: 3
              check: "[ {{.COUNT}} -le 10 ]"
```

Typing `99` keeps the prompt open with the error shown:

```
╭─ quiz » COUNT ───────────────────────────────────────────────────────────╮
│                                                                          │
│  How many questions?                                                     │
│                                                                          │
│  › 99                                                                    │
│                                                                          │
│  ✗ validation failed: [ {{.COUNT}} -le 10 ]                              │
│                                                                          │
╰──────────────────────────────────────────────────────────────────────────╯
 enter confirm
```

## Showing a message

`say:` shows a message and waits until you press enter. Use it for anything
the person should read before the task goes on, such as whether their answer
was right:

```yaml
tasks:
  ask-trivia:
    steps:
      - get:
          - GUESS:
              info: What is the capital of Australia?
              options: [Sydney, Canberra, Melbourne]
      - say: Correct!
        if: "{{ eq .GUESS \"Canberra\" }}"
      - say: "Not quite. It was Canberra."
        if: "{{ ne .GUESS \"Canberra\" }}"
```

Picking `Sydney` shows:

```
╭─ ask-trivia ─────────────────────────────────────────────────────────────╮
│                                                                          │
│  Not quite. It was Canberra.                                             │
│                                                                          │
╰──────────────────────────────────────────────────────────────────────────╯
 enter continue
```

Once you press enter, the message stays in the log:

```
ask-trivia » GUESS=Sydney
ask-trivia » Not quite. It was Canberra.
ask-trivia ✓ done after 2.1s
```

## Picking a file or directory

`type: file` turns the prompt into a picker that browses your files, and
`type: dir` does the same for directories. The variable holds the full path
of what was picked:

```yaml
tasks:
  count-questions:
    steps:
      - get:
          - QUESTIONS:
              info: Which questions file?
              type: file
      - run: jq length {{.QUESTIONS}}
```

```
╭─ count-questions » QUESTIONS ────────────────────────────────────────────╮
│                                                                          │
│  Which questions file?                                                   │
│                                                                          │
│  › /home/you/trivia/q▏                                                   │
│  ──────────────────────────────────────────────────────────────────────  │
│  ▶ questions/                                                            │
│                                                                          │
╰──────────────────────────────────────────────────────────────────────────╯
 type to filter • ↑↓ move • ← up • → open • tab complete • enter pick
```

The line at the top of the picker holds a full path: everything up to its last
`/` is the directory listed, and what you type after it narrows the list. → opens
the highlighted directory, ← goes back up and enter picks. Enter never opens a
directory, so on one in a `type: file` picker it does nothing. A path you pass
yourself works too, and is turned into a full path the same way:

```bash
hobnob count-questions QUESTIONS=questions/history.json
```

```
$ hobnob count-questions QUESTIONS=questions/history.json
count-questions » QUESTIONS=/home/you/trivia/questions/history.json # from the command line
count-questions $ jq length /home/you/trivia/questions/history.json
count-questions │ 3
count-questions ✓ 0.0s
count-questions ✓ done after 0.0s
```

The picker starts in the task's working directory. Give a directory as
`default:` to start somewhere else, or a file to have it picked already.
With `multi: true`, tab marks each pick and enter takes them all.

## Narrowing what's offered

`match:` limits what an answer can be. A menu shows only the options that
match, a text answer that doesn't match is asked for again, and a picker hides
the files that don't match (directories stay, so you can still browse):

```yaml
tasks:
  release:
    steps:
      - get:
          - TAG:
              info: Which tag?
              options: [v1.0, v1.5, v2.0, main]
              match: "v1.*"
          - BRANCH:
              info: Which branch?
              match: ["feature/*", "!feature/wip*"]
```

`TAG` offers `v1.0` and `v1.5`. `BRANCH` accepts `feature/login` but not
`main` or `feature/wip-login`. [Patterns](./patterns.md) has every wildcard
and rule.

In a picker, a pattern with no `/` matches the name, as in `"*.json"`. A
pattern with a `/` matches the end of the path, as in `"lib/*"`. Start it with
`/` or `~/` to match the whole path, or with `./` to match from the task's
working directory. A pattern starting with `!` hides directories too, so
`"!.*"` hides `.git/`. In a `type: dir` picker, directories that don't match
can still be opened but not picked.

`match:` is one pattern, a list of them, or a variable holding a list
(`match: .PATTERNS`).

## Prompt options

Each entry under `get:` is a variable name. On its own, as in
`get: [CATEGORY]`, it gives a plain text box. These options shape it:

| Option      | Does                                                                                   |
| ----------- | -------------------------------------------------------------------------------------- |
| `info:`     | The question to show.                                                                  |
| `type:`     | `file` or `dir` turns it into a picker (see [Picking a file or directory](#picking-a-file-or-directory)). `text` is the default. |
| `default:`  | The answer filled in to start with. With `multi:`, a list, one value or JSON list text (see Rules). For `type: file`, a directory says where to start; for `type: dir`, a directory is the answer, already selected. |
| `options:`  | Turns it into a menu. A list, or a variable holding one. An item can be `name: info` to explain it (see [Explaining the options](#explaining-the-options)). Not with `type:`. |
| `freeform:` | With `options:`, lets the person type an answer that isn't an option (see [Letting people type their own answer](#letting-people-type-their-own-answer)). With `multi:` too, typed answers join the list (see [Letting people type several answers](#letting-people-type-several-answers)). Does nothing without `options:`. |
| `multi:`    | Lets the person pick several options or paths. The answer is a list. Without `options:` or `type:`, they build the list by typing it. |
| `match:`    | Patterns the answer must match. A menu or picker hides what doesn't.                   |
| `check:`    | A shell condition the answer must pass.                                                |
| `secret:`   | Hides the answer as it's typed and wherever hobnob prints it (see [Secrets](./secrets.md)). |
| `optional:` | Allows no answer.                                                                      |

## Running without prompts

hobnob never prompts in a script. It turns prompts off when its input isn't a
terminal, when the `CI` environment variable is set, or when you pass
`--no-input`. Each `get:` then uses its `default:`:

```bash
hobnob ask-trivia --no-input                     # uses general_knowledge
hobnob ask-trivia CATEGORY=history --no-input    # uses history
```

A prompt with no `default:` and no value already set stops the task, and
tells you which variable to pass. So does a required one whose `default:` is
blank: only spaces, or with `multi:` a list with nothing left in it. The prompt
refuses such a default too. With `optional: true` the variable is left empty,
and a `secret: true` answer's spaces are its exact text, so only a truly empty
one is blank. A `say:` prints its message and goes on
without waiting.

## Rules

- **A value that's already set still has to pass `match:` and `check:`**, or
  the step fails, with prompts on or off. The same goes for a `default:` used
  when prompts are off. When prompts are off, it must also be one of the
  `options:`, unless the menu is `freeform:`.
- **`check:` never filters.** It only judges the final answer, and with
  `multi:` it sees the whole list. `match:` is what narrows the menu.
- **CTRL+C is the only key that aborts the run.** In a menu, `q` is just a
  letter to filter by.
- **A choice that fails `check:` stays in the menu**, like a text answer.
- **Esc clears the text first**, on a text box and in a menu's filter. With no
  text left and `optional: true`, esc skips the prompt. The key hints under the
  card name what enter does now: select, add, tick or confirm, and leave it
  out when a closed menu's search matches nothing. On a `freeform:`
  menu's typing row it confirms, or with `multi:` adds the text.
- **In a `multi:` menu, enter with filter text ticks the highlighted match**,
  clears the filter and leaves the cursor on that row in the full list, so a
  second enter confirms. With no text, enter confirms and space ticks or
  unticks the highlighted item. With text, space is part of the filter. Tab
  does nothing in a menu.
- **A text prompt starts filled in with its `default:`**, so enter keeps it.
  With `optional: true`, enter on an empty field skips the prompt. Without it,
  enter on an empty field with no `default:` stays open with `✗ an answer is
  required`.
- **White space around a typed answer is removed**, in the terminal and the
  browser alike, and an answer of only white space counts as empty. A
  [`secret: true`](secrets.md) answer keeps its exact text. A text prompt's
  `default:` is trimmed the same way, whether enter keeps it or prompts are off.
- **A menu starts with its `default:` chosen.** Text that isn't an option is
  ignored, unless the menu is `freeform:`: then it is filled in on the typing
  row with the options unfiltered, and enter takes it. A `default:` that
  equals an option once its spaces are removed (`" x "` for `x`) is that
  option, also in a `multi:` list and in a list from a variable.
- **A `freeform:` menu takes text that isn't an option.** The text is trimmed
  and judged by `match:` and `check:`, and empty text is never an answer. A value that's already set, or a
  `default:` used when prompts are off, needn't be an option either.
- **`freeform:` is never an error.** Without `options:` it does nothing,
  whether `true` or `false`, also with `type: file` or `dir`. `options:` with
  `type: file` or `dir` is still a load error.
- **With `multi:`, adding an entry is judged on its own.** The text is trimmed,
  empty text is refused, and `match:` applies to it. Confirming judges `match:`
  on every typed entry, then `check:` on the whole list. A closed `multi:` menu has no typing row.
- **With `multi:`, a `default:` entry that isn't an option** starts as an extra
  ticked row. Typed entries from `default:` are trimmed and none twice, with
  prompts on or off, so both give the same list. A value that's already set,
  or a `default:` used when prompts are off, needn't be an option.
- **Multi text with nothing ticked** stays open with `✗ add at least one
  entry`, or on an optional prompt counts as no answer.
- **In [browser mode](./browser-mode.md#typing-several-entries), multi text**
  is a text field with an **Add** button below the entries added so far.
- **A `freeform:` menu with nothing to offer** (an empty list, or `match:`
  left none) is just the typing row, a text box.
- **With `multi:`, `default:` can be written three ways**: a list
  (`default: [history, music]`), one value (`default: history`, which is one
  entry), or text that's a JSON list (`'["history","music"]'`). Each entry
  is stored as text, and a menu's come in the options' own order, none twice.
  A list may hold templates and spread, like `[.BASE..., extra]`. A variable it refers
  to can hold any of these. All three work with prompts on or off, and for
  `type: file` and `dir` too. A list `default:` without `multi:` stops the
  file from loading, naming the variable, and so does a map `default:`.
- **A `multi:` value that's already set must be a list**, or text that's a
  JSON list, such as `CATEGORIES='["history","music"]'` on the command line or
  in your shell. Other text, like `CATEGORIES=history`, stops the task. An
  empty value means no picks.
- **With `optional: true` and no answer**, the variable is set but empty
  (`[]` with `multi:`), and `match:` and `check:` are skipped. On an optional
  `multi:` menu, enter with nothing toggled counts as no answer, like esc.
  Without `optional: true`, enter with nothing toggled stays open with
  `✗ pick at least one option`.
- **A menu with nothing to offer** stops the task, naming the variable. That is
  an empty `options:` list, written out or from a variable, and a list that
  `match:` left empty, which also names the patterns. With `optional: true`
  the variable is set empty instead (`[]` with `multi:`), without asking. Prompts
  off make no difference, even when the entry has a `default:`.
- **With `multi:`, each item must match on its own.**
- **With `secret: true`, a `freeform:` menu's options stay readable.** Typed
  text shows as dots, also while it searches, and a `default:` that isn't an
  option shows as `••••`. With `multi:`, so does each typed entry. A refusal
  or an error about a secret's text, at the prompt or with `--no-input`,
  gives `****` in its place and still names the patterns.
- **An option's info is only shown.** `match:`, `default:`, a value that's
  already set and the stored answer all see the name alone.
- **An option with no pair or more than one**, such as `- {a: one, b: two}`,
  or whose info is a map or a list, stops the file from loading, naming the
  variable. Options from a variable
  are plain strings only.
- **Put `get:` steps early**, so nobody waits on a slow command before
  they're asked anything.

### Messages

- **A `say:` message is a [template](./templates.md)**, filled in when the step
  runs. A [secret](./secrets.md) in it shows as `****`.
- **A `say:` sets no variable** and takes no key but `if:`.
- **A `say:` message shows even with `--quiet`**, since it was written for
  the person running the task.

### Files and directories

- **Every `type: file|dir` value is stored as a full path**, each item under
  `multi:`. That includes a value that's already set: it is rewritten, so
  later steps see one form.
- **A relative path resolves by where it came from.** From a command-line
  argument or your shell's environment, it is relative to where you ran
  hobnob. Anywhere written in a taskfile (`vars:`, `const:`, `default:`, an
  earlier step), it is relative to the task's working directory (`dir:`, else
  the taskfile's directory).
- **Paths are tidied**: `./`, `..` and a trailing `/` are dropped, and a
  leading `~` (`~/`, or `~\` on Windows) becomes your home directory. Symbolic links are kept as given,
  and judged by what they point to.
- **A picker names existing paths only.** To ask for a new file, ask for a
  `type: dir` and a text prompt for the name.
- **A value nobody picked** (already set, or a `default:` used when prompts
  are off) must exist, be the right kind (a file for `type: file`, a directory
  for `type: dir`), not be operating-system clutter, match `match:` and pass
  `check:`, or the step fails naming the variable. This holds with prompts on or off, and the picker never opens
  for it.
- **A directory as the `default:` of `type: file`** only says where to start
  browsing. With prompts off it counts as no default.
- **A `default:` that's missing or the wrong kind** doesn't block the picker:
  it opens in the nearest directory that exists, with nothing picked.
- **With `optional: true` and no answer**, esc in the picker gives no answer,
  and the variable is set empty. An empty value never becomes the working
  directory.
- **A pick that doesn't exist, is the wrong kind, doesn't match `match:` or
  fails `check:` is refused** with the reason, and the picker stays open, the
  same way a text prompt or a menu refuses an answer.
- **A `default:` of the right kind starts picked**: every one under `multi:`,
  otherwise the first.
- **The picker lists hidden files** like any other, but never operating-system
  clutter such as `.DS_Store` or `Thumbs.db`, whatever `match:` says. Such a
  name is refused as an answer too.

