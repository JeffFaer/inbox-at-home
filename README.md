# inbox-at-home

I was a big fan of [Inbox](https://en.wikipedia.org/wiki/Inbox_by_Gmail). I
really liked how it organized emails into distinct, disjoint categories.

<!-- TODO: Janky meme about having Inbox at home -->

## Usage

<!-- TODO -->

```
bucket:
  name: "Eng Team"
  filter: list:<eng-team@company.com>

  bucket:
    name: @me
    filter: to:me

  bucket:
    name: PRs
    filter: from:github.com
```

## Implementation Details

Turns out, you can emulate that sort of bucketing behavior with Gmail labels if
you abuse them a little bit. Originally, I had set things up to create
incredibly long conditional statements to put everything into exactly one label.
That quickly hit a scaling wall where Gmail stopped evaluating certain filters
because they were too expensive to compute.

The secret to getting this to scale is by relying on an undocumented/discouraged
feature of Gmail. Turns out, you can use the `label:` atom in a filter to detect
whether an earlier filter matched an email or not. This essentially lets you
save the execution of a filter for reuse later on. This can simplify those
complicated conditionals to the point where they execute reliably.

The only problem now is that managing filters like that gets pretty unwieldy
pretty quick, and thus this project.
