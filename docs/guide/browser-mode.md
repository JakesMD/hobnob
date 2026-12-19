---
description: "Run any hobnob task behind a local web page with --browser, so people who never open a terminal can answer its prompts and run it."
---

# Browser mode

`--browser` runs a task behind a local page and opens it in your default
browser. The page shows what the task is doing, asks its prompts, and ends on a
plain success or failure screen, so someone who never opens a terminal can still
run your setup.

```bash
hobnob --browser setup
```

```
$ hobnob --browser setup
hobnob » Browser mode: http://127.0.0.1:52814/?token=3f9c…
setup $ npm ci
setup │ added 214 packages
setup ✓ 1.1s
setup ✓ done after 1.1s
```

The terminal shows the usual run log, plus the page's address.

## Choosing the port

The page gets a random free port and a fresh token each run, so its address
changes every time. `--port` fixes the port and drops the token, so the
address stays the same. You can bookmark it, run hobnob as a service, or
forward the port from another machine over SSH:

```bash
hobnob --browser --port 8080
```

```
$ hobnob --browser --port 8080
hobnob » Browser mode: http://127.0.0.1:8080/
```

With `--port`, hobnob doesn't open the browser, and it never gives up on a
closed tab: it waits until someone opens the address, or until CTRL+C. The
page is the [task picker](#offering-several-tasks), so each visit can run any
task. Forward the port to the same port number, since the page answers only
to `127.0.0.1` on that port.

Without the token, any program or person on your machine can open the page and
answer its prompts, so use `--port` only where that's fine.

## What the page shows

The page never shows a command. While a task runs it shows the task's
[`info:`](./tasks.md) (or its name when it has none) and the last line of
output, with [secrets](./secrets.md) masked. Variables in `info:` are filled in
as the task starts, so `info: Install {{.APP}}` reads as it would to the
person; one naming a variable that isn't set yet shows as written. A step with [`quiet:`](./commands.md) shows no output line.

So write tasks for the person watching: give each task an `info:` that says
what it is doing, and have a failing step print why. The failure screen names
the task that failed and its last line of output, or the reason it failed when
it printed nothing.

## Offering several tasks

`--browser` with no task opens a picker listing every task `hobnob --list` shows,
titled by its `info:`, in the order the taskfile declares them and in
[the same groups](./tasks.md#describing-a-task). Choosing one runs it, and the end
screen offers **Home** to pick another. A task named on the command line ends with
no Home.

```bash
hobnob --browser
```

The picker opens even when the taskfile has a `default` task. To run `default`
in browser mode, name it: `hobnob default --browser`.

## Prompts

[`get:`](./prompts.md) prompts, menus, file and directory pickers, and
[`say:`](./prompts.md#showing-a-message) messages each get a page of their own,
headed by the entry's `info:`, or by the message for a `say:`. They follow the same rules as in the terminal:
`default:`, `optional:`, `multi:`, `match:` and `check:` all behave the same, and
a refused answer shows its reason on the page. Prompts settled by a `KEY=VALUE`
preset are skipped. The page never receives the text of a `secret:` prompt's default. For a menu
that takes typed answers and chooses one option, it doesn't learn either whether
the default is one of the options. A closed menu and a `multi: true` menu show
the options they start on, as they do without `secret:`.

A web address starting `http://` or `https://` in a `say:` message is a link
that opens in a new tab, so a message can send the person somewhere and keep
the run's page open behind it:

```yaml
tasks:
  setup:
    steps:
      - say: Make an account at https://the-trivia-api.com, then press Continue.
```

A menu with more than six options shows a search box, and it works from the keyboard:

| Key | Does |
| --- | --- |
| up, down | moves a highlight over the cards |
| esc | clears the text |
| enter | takes the highlighted option and submits. On a `freeform:` menu whose `default:` isn't an option, enter submits that default until you type or move the highlight |
| enter, with `multi: true` and text | ticks the highlighted option, or adds the text when no option matches, then clears the search |
| enter, with `multi: true` and no text | submits |
| space, with `multi: true` and no text | ticks or unticks the highlighted option |

The highlight is a dashed outline, apart from the filled card of a ticked or chosen option.

### Typing your own answer

A single-choice menu with [`freeform:`](./prompts.md#letting-people-type-their-own-answer)
ends in a full-width card with a radio button, `Other` and a text field.

- Typing in the field, or clicking the card, chooses it. Enter in the field submits.
  Typing there doesn't filter the options.
- Without a search box, the cursor starts in the field.
- Searching fills the field in too. While options still match, that text is
  not an answer until you click `Other`. Once nothing matches it is, and enter
  in the search box submits it. Clearing the search gives back the answer you
  had before it.
- A `default:` that isn't an option starts in the field, with `Other` chosen.
- With `secret: true`, the options stay readable and the field and the search
  box show dots. A secret default shows as `••••` in the field, and continuing
  without touching it uses it. Choosing an option and then `Other` again brings
  it back, as long as you haven't typed in the field.

The page never judges what you type. hobnob rules on it, and a refusal keeps
your text in the field.

### Typing several entries

With `multi: true`, a `freeform:` menu ends in a card with only a text field and
an **Add** button. A `multi:` prompt without `options:` is that card alone,
below the entries added so far.

- Enter in the field, or **Add**, turns the text into a ticked card. hobnob
  trims it (a `secret:` entry keeps its exact text), checks it against
  `match:` and refuses it with the reason, leaving the text in the field.
- Text equal to an option ticks that option. Text equal to an entry ticks that
  entry, even after you unticked it. An unticked entry stays in the list.
- Searching fills the field in too. While options still match, **Add** uses
  that text; once nothing matches, enter in the search box adds it and clears
  the search.
- Without a search box, the cursor starts in the field.
- **Continue** first adds text you typed but didn't add. If hobnob refuses it,
  the prompt stays open with the reason.
- The page keeps your ticks, entries, their order and the text in the field
  when it redraws, for example after a refusal.
- With `secret: true`, each typed entry and each starting typed entry shows as
  `••••`, and neither its text nor its length reaches the page. A `default:`
  that is one of the options shows as that option, ticked. You can still untick
  or keep either while you change other picks.

## Rules

- **Commands can't read from the terminal.** The browser is the person, so
  don't write `run:` commands that `read` or ask `[y/N]`; use a prompt instead.
- **There is no admin password prompt.** A `sudo` step would wait for a
  password in the terminal, which the person isn't watching, so run the wizard
  where it already has the rights it needs.
- **Cancel on the page is CTRL+C.** The first press asks the running step to
  stop, the second kills it. At a prompt, Cancel ends the run there. A
  cancelled run exits with 1.
- **On a random port, hobnob waits 60 seconds for a closed tab.** The wait
  only counts while hobnob is waiting on the person: at a prompt, the picker or an end screen.
  When it runs out at a prompt, the run is cancelled as by CTRL+C; anywhere
  else hobnob just exits.
- **The exit code is the last run's**: 0 on success, 1 on failure, 0 when no
  run happened. With a task, hobnob exits once the run ends; without one, it
  stays for Home until CTRL+C or the wait runs out.
- **`--browser` combines with** `--file`, `--demo`, `KEY=VALUE`, `--port` and
  `--quiet` (which changes only the terminal). It is an error with `--no-input`,
  `--list`, `--select` and `--help`, and not yet supported on Windows.
- **`--port` needs `--browser`**, no task, and a number from 1 to 65535. A port already in
  use is an error; hobnob doesn't fall back to another.
- **The page is local and guarded.** It is served on `127.0.0.1` only, and
  hobnob refuses a request whose `Host` or `Origin` isn't that address and
  port, so another web page can't reach it. On a random port the address also
  carries a random token, and hobnob refuses a request without it. Anyone who
  can read your terminal can open that address, so treat it like a password
  while hobnob runs.
