# Cover recognition

Hermes can identify comics by their cover and fill in series, number, publisher, year, start year
and language. It was built for German editions but works for every language in the catalog.

How it works:

1. The archive name supplies a title and number. The local catalog lists all issues that fit,
   ordered by publisher, year and language hints in the name.
2. The first page is compared with the covers of up to eight candidates from the
   [Grand Comics Database](https://www.comics.org/) (GCD). Only an equal cover counts as a match.
3. Metadata extraction then uses the matched issue. Embedded `ComicInfo.xml` data and manual
   corrections always win. Archives are never modified.
4. Translated comics join the DC or Marvel universe through the originals they reprint according
   to the catalog, or through an original series with the same title.

## Setup

1. Build the catalog from the GCD dump (free account): `python tools/gcd-to-hermes.py current.zip
   hermes-metadata.db`. It includes English and German series; use `--languages` for others.
2. Set `HERMES_METADATA_DB` to that file and `HERMES_COVER_RECOGNITION=1`.
3. Set `HERMES_GCD_USERNAME` and `HERMES_GCD_PASSWORD` to your GCD login. This raises the limit
   from 30 requests per hour to 2000 per day.

Series ids and issue numbers of the candidates are sent to GCD, never file names or images.
Progress, results, pause and start are under Settings → Cover Recognition.

## Limits

- Names with a range of issues (collections such as `JLA 11-15 (TPB)`) are skipped.
- Names without a number are only compared with one-shots.
- Issues without a cover at GCD stay unmatched. They are checked again with a newer catalog.
