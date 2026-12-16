# inbox-at-home

I was a big fan of [Inbox](https://en.wikipedia.org/wiki/Inbox_by_Gmail). I
really liked how it organized emails into distinct, disjoint categories. I tried
to emulate that behavior with labels and filters and quickly ran into challenges
managing that setup at scale. I discovered that with a little extra complexity,
I could misuse Gmail into giving me the sort of behavior I was looking for.

<img width="1024" height="1024" alt="image" src="https://github.com/user-attachments/assets/e1ee4cd8-1279-4a66-b739-8239c1c9eba0" />

## Usage

1. Define the buckets you want.

  ```yaml
   - name: "@me"
     query: to:me
   - name: GitHub
     query: from:github.com
     buckets:
       - name: inbox-at-home
         query: inbox-at-home
       - name: tmux-vcs-sync
         query: tmux-vcs-sync
       - name: keep-sorted
         query: keep-sorted
  ```

  Each top-level entry in your configuration is a bucket. These top-level
  buckets are **not** disjoint. Each top-level bucket will apply to your full
  corpus of emails and it's entirely possible that the same email would end up
  within the `@me`  bucket as well as the `GitHub` bucket. Within each of these
  top-level buckets, the buckets _are_ disjoint. For every email that matches
  the `GitHub` bucket, it will land in exactly one of the nested sub-buckets, or
  if it doesn't match any of them it stays in the parent `GitHub` bucket. This
  logic applies all the way down with however many layers of sub-buckets you
  have.

  Sub-buckets are in priority order. Emails that match both `inbox-at-home` and
  `tmux-vcs-sync` would end up in the `inbox-at-home` bucket since it has higher
  priority.

  <img width="2448" height="1488" alt="image" src="https://github.com/user-attachments/assets/c973f97c-5b87-4fc7-8517-f6fc541cad2c" />

2. Run the tool
  ```sh
  $ inbox-at-home sync filters.yaml
  ```
3. ???
4. Profit!  
   <img width="257" height="208" alt="image" src="https://github.com/user-attachments/assets/762ce8ac-c82e-48eb-a195-a5729671b0bc" />

## Implementation Details

Turns out, you can emulate that sort of bucketing behavior with Gmail labels if
you abuse them a little bit. Originally, I had set things up to create
incredibly long conditional statements to put everything into exactly one label.
That quickly hit a scaling wall where Gmail stopped evaluating certain filters
because they were too expensive to compute.

The breakthrough was discovering that despite [Gmail's warning](https://github.com/user-attachments/assets/9865f1dd-0684-4333-9edf-a355dfe08154)
to the contrary, filter searches containing "label:" _can_ match incoming mail.
Filters are applied sequentially, so if an earlier filter applies a label, a
later filter can use it in its query. This means that I could create hidden
labels to memoize parts of the conditional and reuse those labels to quickly
calculate the expensive conditions I actually cared about. This made managing
the filters rather unweildy since (1) I needed some way to automatically create
those hidden helper labels and (2) they all needed to be topologically sorted.

Thus, this project was born.
