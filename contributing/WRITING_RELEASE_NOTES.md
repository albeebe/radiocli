# Writing radiocli release notes

The standard the notes on every [release](https://github.com/albeebe/radiocli/releases)
are held to. They are a letter from the maintainer to somebody who already uses
the tool, saying what changed and why. They are not a changelog.

They live in `release-notes/`, one file per version, named for its tag. The
release workflow publishes that file as it stands, and **refuses to release when
it is missing or empty**. It cannot tell good notes from bad, so never commit a
placeholder to get past it.

## Steps

1. **Read the last three releases in full.** They are the model, and they settle
   anything this file does not:

   ```
   gh release list --limit 3
   gh release view <tag>
   ```

2. Read every commit and pull request since the last tag, with
   `git log <last tag>..origin/main`. Work out what changed for somebody using
   the tool.
3. Write the notes to `release-notes/<tag>.md`, such as `release-notes/v1.2.3.md`,
   and check them against the list at the bottom. Leave the version out of the
   text, since the release page already carries it as the title.
4. Show the draft to the maintainer and get a yes. It goes out under their name.
   Then merge it to `main` through a pull request.
5. Tag a commit on `main` that has the file, and push the tag:

   ```
   git tag v1.2.3 <commit>
   git push origin v1.2.3
   ```

6. When the Release workflow finishes, read the published notes back:

   ```
   gh release view v1.2.3
   ```

If the tag was pushed without the file, nothing was published. Merge the notes,
then move the tag:

```
git tag -f v1.2.3 <commit>
git push --force origin v1.2.3
```

Do that only when nothing was published. A version people can already download is
never moved. To correct notes that are already out, change the file and run
`gh release edit v1.2.3 --notes-file release-notes/v1.2.3.md`.

## What goes in

- **Open with the news.** The first sentence says what this release does for the
  reader, starting "This release". No heading above it and no greeting.
- **Tell the story of each change.** What it was like before, what was actually
  wrong, and what happens now. The reason matters as much as the fix.
- **Put it in terms of using a scanner.** Say what somebody hears, sees or waits
  for. Package names, function names and test coverage stay out.
- **Use real numbers**, measured on a real radio. Leave a number out rather than
  guess it.
- **Admit mistakes plainly.** If the tool was wrong, say so. If the radio was
  blamed for it, say that too.
- **Warn about anything removed or changed**, with what to do instead. Start that
  paragraph with the warning in bold.
- **State the limits.** What it does not do, and what has not been tried.
- **Close with two things:** which radio, firmware and computer it was tested on,
  and an invitation to
  [open an issue](https://github.com/albeebe/radiocli/issues) if theirs behaves
  differently.
- **Never say which versions can update to this one.** No "`radiocli update` will
  bring you here from v0.2.0 or later". Older notes have that line. Do not copy
  it.

## How it reads

- First person singular, as the maintainer. "I had that written down as a limit
  of the radio", not "we" and not "the project".
- Plain, conversational paragraphs, the most important change first. A small fix
  release may be one or two. A large one runs to six or seven.
- No headings and no bullet lists. v0.1.0 has both because it had a whole tool to
  introduce, and it is the exception.
- Bold only to open a paragraph the reader must not miss, once or twice in all.
- Commands and flags in backticks, spelled as they are typed.
- No em dashes. No marketing words, no exclamation marks, no emoji.
- No list of pull requests, no "What's Changed", and no mention of AI.

The opening of v0.3.2 shows the tone:

> This release makes listening on your computer actually live. On v0.3.1 the
> sound came out about a second behind the radio, long enough that the words
> stopped belonging to what was on the screen, and it got worse the longer a run
> went on. It is now about a tenth of a second and it stays there.

## Checklist

- [ ] The last three releases were read before writing
- [ ] Every change a user would notice since the last tag is in it
- [ ] Every claim and number was checked against the code or a real run
- [ ] Every command and flag named exists, spelled that way
- [ ] Anything removed says what to do instead
- [ ] It closes with what it was tested on and where to report
- [ ] It does not say which versions can update to it
- [ ] It names no private place, channel list or position from anybody's scanner
- [ ] The maintainer has approved it
- [ ] The file is named for the tag, and is in the commit being tagged
