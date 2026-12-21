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

## Original issues

Translated comics and collections are then linked to the original issues inside, so that reading
orders and realities count them as owned. Sources, in this order: reprint links in the catalog, the
printed contents page (needs [Tesseract](https://github.com/tesseract-ocr/tesseract) with German
data, included in the Docker image) and ranges in names such as `JLA 11-15 (1997)`. A printed issue
only counts if title, number and month agree with the catalog.

## Setup

1. Download the comic catalog under Settings → Databases.
2. Set `HERMES_COVER_RECOGNITION=1`.
3. Set `HERMES_GCD_USERNAME` and `HERMES_GCD_PASSWORD` to your GCD login. This raises the limit
   from 30 requests per hour to 2000 per day.

Series ids and issue numbers of the candidates are sent to GCD, never file names or images.
Progress, results, pause and start are under Settings → Cover Recognition.

## Limits

- Collections such as `JLA 11-15 (TPB)` are not identified, only linked to the issues inside.
- Names without a number are only compared with one-shots.
- Issues without a fitting cover at GCD, such as other editions, are identified by their name if the
  issues next to them in the folder all belong to one series, or if title and year fit only one
  catalog entry without a cover. All others stay unmatched and are checked again with a newer catalog.
