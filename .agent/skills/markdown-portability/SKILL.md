---
name: markdown-portability
description: >-
  Reviews and maintains Markdown documentation so it remains portable across
  operating systems. Use when editing or auditing Markdown links, file
  references, preview labels, or machine-specific paths, especially throughout
  docs/ and .agent/.
---

# Markdown Portability and Maintenance

## Purpose

Keep Markdown documents consistent and usable across Windows, macOS, and Linux.
Internal links must resolve from the document's location, and file links should
show the filename in the rendered preview rather than a filesystem path.

## Rules

1. Never put machine-specific absolute paths in Markdown, including `file://`
   links, Unix home paths, Windows drive paths, or UNC paths.
2. Link to local files with paths relative to the Markdown file. Use forward
   slashes in Markdown link targets on every operating system.
3. Use a concise, human-readable link label. For a file, prefer its filename.
   Do not use the target path as the visible label.
4. Include a heading fragment when it helps navigation, while keeping the
   filename as the visible label.
5. Use descriptive labels for directory links; do not expose the directory
   path as visible text.
6. Preserve valid external `https://` links. Do not rewrite URLs as local paths.
7. Avoid embedding local filesystem paths in prose, tables, HTML, or examples.
   When a file must be identified, link its filename. When documenting a
   command or a required project-relative location, use a project-relative
   path and make clear that it is relative to the repository root.
8. Do not change technical meaning, headings, or unrelated prose while fixing
   link portability.

## Workflow

1. Confirm the requested scope. If the user asks for all documentation, include
   every Markdown file recursively in the named directories, including hidden
   directories such as `.agent/`.
2. Inventory the Markdown files and search for:
   - `file://` links and machine-specific absolute paths.
   - Local links whose visible label is a path.
   - Markdown links, reference links, and raw file references that may be
     operating-system dependent.
3. For each local link, calculate its target relative to the containing
   Markdown file. Do not assume the repository root is the link base.
4. Make only necessary edits. Keep filenames in link labels and use `/` in
   targets, even when working on Windows.
5. Verify every changed target exists. When auditing a directory, verify all
   local file links in the full requested scope; directory links may resolve
   to directories rather than files.
6. Repeat the absolute-path and path-label searches after editing. Report the
   scope, number of Markdown files and links checked, any remaining exceptions,
   and the exact validation results.

## Validation

Use the repository's available search and scripting tools. A portable audit
should:

- Search Markdown content for `file://`, Unix home paths, Windows drive paths,
  and UNC paths. Exclude ordinary `https://` URLs from absolute-path findings.
- Parse inline Markdown links and reference-style links where practical.
- Resolve each local target against the containing Markdown file's directory,
  accounting for optional heading fragments and URL-encoded characters.
- Check that file targets exist and that directory targets are directories.
- Flag file links whose displayed label is a path instead of a filename or
  descriptive text.

Do not treat every slash as an absolute path: external URLs, heading anchors,
code samples, and repository-relative paths can be valid. Inspect matches in
context before changing them.
