---
description: "Match names and answers in a hobnob taskfile with patterns like get-* and !get-user, in get:'s match: and a module's show: and hide:."
---

# Patterns

A pattern matches a whole family of values at once: `sci*` matches `science`
and `scifi`, so you don't have to list them. A prompt's `match:` uses
patterns to limit what an answer can be:

```yaml
tasks:
  pick-category:
    steps:
      - get:
          - CATEGORY:
              info: Which category?
              match: ["sci*", "his*"]
      - run: echo "Playing {{.CATEGORY}}"
```

```
$ hobnob pick-category CATEGORY=science
pick-category » CATEGORY=science # from the command line
pick-category $ echo "Playing science"
pick-category │ Playing science
pick-category ✓ 0.0s
pick-category ✓ done after 0.0s
```

`music` matches neither pattern, so it's refused:

```
$ hobnob pick-category CATEGORY=music
pick-category ✗ get CATEGORY: get CATEGORY: "music" doesn't match sci*, his*
pick-category ✗ failed after 0.0s
```

## Where patterns go

- [`match:`](./prompts.md#narrowing-whats-offered) on a prompt: which answers
  it accepts.
- [`show:` and `hide:`](./modules.md#choosing-what-to-import) on a module:
  which of its tasks are imported.

## Wildcards

| Pattern        | Matches                                      |
| -------------- | -------------------------------------------- |
| `*`            | Any run of characters, except `/`.           |
| `?`            | Any one character, except `/`.               |
| `**`           | Any run of characters, `/` included.         |
| `[abc]`        | One of the characters in the brackets.       |
| `{yml,yaml}`   | One of the words in the braces.              |

A pattern with none of these matches only itself, so a plain name like
`science` still works.

## Leaving some out

A pattern starting with `!` leaves out what it matches, even when another
pattern takes it in:

```yaml
modules:
  - trivia:
      path: ./trivia.yml
      hide: ["get-*", "!get-categories"]
```

`trivia.yml` has `get-questions`, `get-categories`, `get-tags` and `play`.
Every `get-` task is hidden except `get-categories`:

```
$ hobnob --list
trivia
  trivia:get-categories
  trivia:play
```

## Rules

- **A value matches** if it matches any plain pattern (or there are none) and
  no pattern starting with `!`. The order doesn't matter.
- **Matching ignores case.** `Sci*` matches `science`.
- **A value is matched whole.** `feature/*` matches `feature/login` but not
  `feature/a/b`, and `v1` doesn't match `v10`. A file picker matches paths
  differently; see [Narrowing what's offered](./prompts.md#narrowing-whats-offered).
- **A pattern that isn't valid**, such as `[abc`, is an error naming where it
  was written: the prompt's variable, or the module and `show:` or `hide:`.
