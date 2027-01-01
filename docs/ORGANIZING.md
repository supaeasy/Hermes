# Organizing the library

With `HERMES_ORGANIZE=1` and write access to the library folder, Hermes sorts every identified comic:

- The library root is the inbox. New comics go there, in any folder structure.
- Once a comic is identified (by its cover, by embedded ComicInfo, by a manual series correction, or as a
  collection with known contents), Hermes places it in `Library/<publisher>/<series> (<start year>)/` as
  `<series> #<number> (<year>).<ext>`, for example
  `Library/Panini Deutschland/Flash (2012)/Flash #005 (2013).cbr`.
  Collections stand next to the series they collect.
- The file itself moves, so no second copy remains. Hermes never deletes a comic by itself.
- Reading progress, recognition and manual corrections move with the comic.
- A new comic whose issue is already in `Library/` stays in the inbox until an administrator decides on the
  page **Duplicates**: delete the new file, add it as another version, such as `Flash #005 (2).cbr`, or
  replace the existing file. Reading progress and corrections of a deleted file go to the one that stays.
- The same page lists all files you have more than once and deletes copies with exactly the same content
  together.
- Several files of one issue appear as a stack. Its dialog shows name, size and pages of each file; an
  administrator can delete the ones not needed. This removes the file from the disk for good and
  needs write access to the comics.
- "Delete comic" in the menu of a comic does the same for a single file.
- Versions before 0.35 kept the original files in `processed/`. Hermes still ignores that folder. Delete it
  yourself once you are sure everything is in `Library/`.
- Comics recognized only by their file name stay in the inbox. Correct their series by hand to sort them.
- Empty inbox folders are removed.

Folders play no part in forming series: issues of one series form one series wherever they lie.
Comics already in `Library/` move to their new place when their series or name changes, for example
after a correction. Publisher names of embedded ComicInfo such as "DC Comics" are mapped to the catalog
names ("DC"), and a ComicInfo volume that is a year counts as the start year of the series.
