# Organizing the library

With `HERMES_ORGANIZE=1` and write access to the library folder, Hermes sorts every identified comic:

- The library root is the inbox. New comics go there, in any folder structure.
- Once a comic is identified (by its cover, by embedded ComicInfo, by a manual series correction, or as a
  collection with known contents), Hermes places it in `Library/<publisher>/<series> (<start year>)/` as
  `<series> #<number> (<year>).<ext>`, for example
  `Library/Panini Deutschland/Flash (2012)/Flash #005 (2013).cbr`.
  Collections stand next to the series they collect.
- The original file moves to `processed/`, in its old subfolder. Hermes never deletes files by itself and
  ignores `processed/` when scanning. Delete it yourself once you are sure everything is in `Library/`.
- Where possible the `Library/` file is a hard link to the original, so it takes no space until
  `processed/` is deleted. Otherwise Hermes copies it.
- Reading progress, recognition and manual corrections move with the comic.
- A file whose content is already in `Library/` is not placed twice; only its original moves to
  `processed/`. Another comic with the same name gets a number, such as `Flash #005 (2).cbr`.
- Several files of one issue appear as a stack. Its dialog shows name, size and pages of each file; an
  administrator can delete the ones not needed. This removes the file from the disk for good, but not an
  original in `processed/`, and needs write access to the comics.
- "Delete comic" in the menu of a comic does the same for a single file. The original in `processed/` stays and
  keeps using disk space until you delete it as well.
- Comics recognized only by their file name stay in the inbox. Correct their series by hand to sort them.
- Empty inbox folders are removed.

Folders play no part in forming series: issues of one series form one series wherever they lie.
Comics already in `Library/` move to their new place when their series or name changes, for example
after a correction. Publisher names of embedded ComicInfo such as "DC Comics" are mapped to the catalog
names ("DC"), and a ComicInfo volume that is a year counts as the start year of the series.
