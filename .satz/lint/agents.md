---
description: Form of documents only agents read. Lint one reading path at a time, the pages one agent reads together; pages of two paths may repeat each other.
params:
  over-budget: {max-paragraph: 100}
  restated: {min-words: 8, similarity: 0.45}
data:
  max-page: {}
  recap-titles: [summary, recap, takeaways, key takeaways, conclusion, review prompts, review questions]
  pointer-titles: [related, see also, further reading, references, sources, primary sources, supporting documentation]
---

# Agent docs

## recap-section

A section titled as a recap repeats the rules of its page. Move a rule only the recap states to its topic, then delete the section. A longer title that holds such a word, as "Summary format", names a topic.

```sq
(rule recap-section
  :message "\"{@s.title}\" repeats the page; move what only it says to its topic and delete it"
  (row :table recap-titles :value ?title)
  (section :level (> 1) > (heading :norm ?title)) @s)
```

### Matches

```md
# Errors

Raise exceptions by default.

## Summary

- Raise exceptions by default.
```

### Passes

```md
# Release

## Release checklist

- Tag the commit.

## Summary format

One line per change.
```

## pointer-list

A closing list of links names no moment to read them. Link from the rule that needs the page; a README's topic table says when to read each.

```sq
(rule pointer-list
  :message "\"{@s.title}\" lists links apart from the rules that need them"
  (row :table pointer-titles :value ?title)
  (section > (heading :norm ?title) > (list) (not (section))) @s)

(rule pointer-list
  :message "links apart from the rules that need them"
  (paragraph :prose /^(?:Related|See also)\b[^:]*:/ (link)) @p)
```

### Matches

```md
## Related

- [errors](errors.md): conditions
```

```md
Related guidance: [errors](errors.md) and [tests](test.md).
```

### Passes

```md
## Cancel

Return a retryable error, see [errors](errors.md#retry).
```

```md
## Topics

| Read | Before |
|---|---|
| [errors](errors.md) | returning or catching an error |
```

```md
## Resources

- `git.operations.rebase`: rebase strategy
```

## idle-lead

The page's first sentence only names what the page is, as its title does: "Complete reference for X", "How to do X", "Understanding X is essential". Delete it, or open with what holds for the whole page.

```sq
(define (acts ?s)
  (sentence :node ?s
    :prose #"(?i)^(?:(?:add|apply|avoid|build|check|choose|collect|create|do|enforce|find|follow|for|generate|group|inspect|keep|lint|load|make|manage|move|never|only|prefer|print|provide|put|query|read|render|run|see|serve|show|store|test|treat|use|write)\b|(?:[\w-]+ )?(?:adds|applies|builds|checks|collects|contains|creates|enforces|finds|generates|inspects|keeps|lints|loads|makes|manages|prints|provides|reads|renders|runs|serves|shows|stores|tests|uses|writes)\b)"))
(define (announces ?s)
  (sentence :node ?s
    :prose #"(?i)^(?:an? |the )?(?:[\w/&+.-]+,? ){0,5}(?:guidance|guides?|references?|overview|notes|tutorials?|documentation|patterns|anti-patterns|examples|recipes|tips|practices|pitfalls|gotchas|mistakes|limitations|issues|troubleshooting|scenarios|handoff|instructions|inventory|catalog|endpoints)(?:,? (?:and|or) (?:[\w-]+ ){0,3}[\w-]+)? (?:for|of|on|in|about|across)\b")
  (not (acts ?s)))
(define (announces ?s)
  (sentence :node ?s
    :prose #"(?i)^(?:[\w-]+,? ){0,7}(?:guidance|guide|reference|overview|introduction|notes|patterns|anti-patterns|examples|practices|pitfalls|gotchas|endpoints)\.$")
  (not (acts ?s)))
(define (announces ?s)
  (sentence :node ?s :prose #"(?i)^(?:an? |the )?(?:[\w-]+ ){0,2}(?:guide|introduction|reference) to\b|^complete (?:[\w-]+ ){0,3}(?:code|flow|implementation) (?:for|from|of)\b")
  (not (acts ?s)))
(define (announces ?s)
  (sentence :node ?s :prose #"(?i)^(?:how to|learn (?:how|about|to)|welcome to|everything you need to know|understanding\b.*\b(?:is|are) (?:critical|essential|important|key|crucial))\b"))
(define (announces ?s)
  (sentence :node ?s :prose #"(?i)^you are an? (?:\w+ )?(?:expert|specialist)\b"))
(rule idle-lead
  :message "the page opens by naming itself"
  (section :level 1 > (heading) . (paragraph > (sentence :index 0 :node ?s :prose (not /:$/) (not (link))) @s))
  (announces ?s))
```

### Matches

```md
# Errors

Complete guide to exceptions. Raise by default.
```

```md
# Handoff

Canonical tester handoff for test and implementation workflows.
```

```md
# Tokens

Understanding how tokens expire is critical for reliable integrations.
```

### Passes

```md
# Errors

Use a return value where callers branch on the result.
```

```md
# Releases

Commit on the main branch and push it.
```

```md
# Parcel

Tracks parcels from the depot to the door.
```

```md
# Patterns

Use this reference to choose an error type.
```

```md
# Tokens

Reference documentation for tokens is on [docs.rs](https://docs.rs/tokens).
```

```md
# Pages

Generates reference documentation for every public function.
```

## about-the-page

A sentence that announces the page, or says when it was checked and with what, tells the reader nothing about the subject. Name the version a claim holds for instead of the day it was checked.

```sq
(rule about-the-page
  :message "speaks about the page, not its subject"
  (sentence :prose #"(?i)^this (?:file|(?:[\w-]+ )?(?:page|guide|document|doc|reference|recipe|section|skill|chapter|tutorial|article|overview)) (?:provides|covers|describes|explains|contains|gives|defines|introduces|helps|outlines|documents|lists|walks|shows|details|discusses|guides|summarizes|expands|targets|focuses)\b|^in this (?:guide|document|page|chapter|tutorial)\b") @s)

(rule about-the-page
  :message "says when or with what it was checked; name the version it holds for"
  (sentence :prose #"(?i)^as of .*\b20\d\d\b|\bchecked (?:against|with) .*\d\.\d") @s)
```
### Matches

```md
This guide targets Rust 1.98.1.
```

```md
Examples target Go 1.27 and were checked with Go 1.27.1.
```

```md
As of 14 September 2026, `simd` is experimental.
```

### Passes

```md
Target Go 1.27.
```

```md
The compatibility date is 2026-04-03 or later.
```

```md
Report anything in this document that is unclear.
```

## over-budget

Prose words of a page and of a paragraph; code spans, code blocks and links' destinations are left out. `max-page` in `satz.toml` maps a part of a page's path to its limit; the largest that matches holds.

```sq
(rule over-budget
  :message "{?n} words of prose on the page; at most {@max}"
  (row :table max-page :key ?part :value ?max)
  (file :path (contains ?part) :prosewords ?n) @f
  (group @f ?n (max ?max @max (< ?n))))

(rule over-budget
  :message "{@n} words in the paragraph; at most {$max-paragraph}"
  (paragraph :prosewords (> $max-paragraph) @n) @p)
```

### Matches

```md max-page..md=3
Raise exceptions by default.
```

```md max-paragraph=3
Raise exceptions by default.
```

### Passes

```md
## Errors

Raise exceptions by default.
```

```md max-page..md=3 max-page.example.md=5
Raise exceptions by default.
```

## restated

A paragraph that repeats an earlier one in other words, by its prose. Unlike std's `similar-content` it leaves out markup, code spans, items of one list, which vary a word on purpose, and paragraphs with a link or URL, whose shared destinations read as shared phrases.

```sq
(rule restated
  :message "restates {@original}, {@score.percent} of the phrases"
  :at @copy :related @original
  (paragraph :node ?n :prose ?text :prose (not #"https?://") :prosewords (>= $min-words) (not (link))) @original
  (paragraph :node (after ?n) :node ?m :prose (near ?text $similarity @s) :prose (not #"https?://") :prosewords (>= $min-words) (not (link))) @copy
  (not (list > (item > (paragraph :node ?n)) > (item > (paragraph :node ?m))))
  (group @copy (max @s @score)))
```

### Matches

```md
Catch errors at application boundaries and log them once there.

- **DO** catch errors at application boundaries and log them once
```

### Passes

```md
Catch errors at application boundaries.

- Propagate errors through core logic
```

```md
- The `runtime` cannot change after the service is created without a new deploy.
- The `region` cannot change after the service is created without a new deploy.
```

```md
Read the official reference for the client at https://example.com/docs/client.

Read the official reference for the server at https://example.com/docs/server.
```
