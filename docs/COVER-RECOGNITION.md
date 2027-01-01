# Cover recognition

Hermes can identify comics by their cover and fill in series, number, publisher, year, start year
and language. It was built for German editions but works for every language in the catalog.

How it works:

1. The archive name supplies a title and number. The local catalog lists all issues that fit,
   ordered by publisher, year and language hints in the name. `LTB` in a name stands for
   "Lustiges Taschenbuch". Numbers may have leading zeros: `000` is #0 and `00232` is #23.2. A year is
   taken as the year the issue appeared. Additions in round or square brackets are ignored.
2. The first page is compared with the covers of up to eight candidates from the
   [Grand Comics Database](https://www.comics.org/) (GCD). Only an equal cover counts as a match.
3. Metadata extraction then uses the matched issue. Embedded `ComicInfo.xml` data and manual
   corrections always win. Archives are never modified.
4. Translated comics join the DC or Marvel universe through the originals they reprint according
   to the catalog, or through an original series with the same title.

## Intensive check

Comics that were not identified can be checked more thoroughly under Settings → Cover Recognition,
one by one or all together. This never starts by itself. It

- compares the first six pages, since a variant cover often follows the first one,
- accepts titles that share only a part of the words and takes publisher and language from the folder,
- compares up to 16 candidates and 40 covers of each, instead of 8 and 12. That costs up to 16 GCD
  requests per comic.

Later pages must fit more closely than the first one, and those of a translation only count for
issues in its language, because it shows the covers of its originals inside. The result is only a
suggestion: it comes first in the list of unidentified comics, next to the page that fits, and
nothing is assigned until you confirm it. The queue is lost when Hermes restarts, suggestions are
kept. Collections of several issues are not checked.

## Assigning an issue by hand

Administrators can choose the issue of any comic: under Settings → Cover Recognition, or with
"Assign an issue" in the menu of a comic. Hermes lists catalog issues with a similar title and the
same number and shows their published covers next to the first page. The search field finds other
titles, such as `Batman 20`. The choice also replaces embedded series data and is never overwritten by
recognition; corrections under "Edit metadata" still win. Each cover shown for the first time costs
one GCD request.

Comics the catalog does not list, such as fan editions, get an own series there with "Use an own
series": enter a name and, if you like, a number, a start year and a publisher. Comics with the same
series, publisher and start year belong together. Recognition leaves them alone, and Hermes files them
under that series. To undo it, assign a catalog issue.

## Original issues

Translated comics and collections are then linked to the original issues inside, so that reading
orders and realities count them as owned. Sources, in this order: reprint links in the catalog, the
printed contents page (needs [Tesseract](https://github.com/tesseract-ocr/tesseract) with German
data, included in the Docker image) and ranges in names such as `JLA 11-15 (1997)`. A printed issue
only counts if title, number and month agree with the catalog.

Administrators see **Originals missing** on comics where none were found and **Search pending** where
the search has not run yet; the library can be filtered by both. The label opens a window with likely
issues: those that continue the originals of neighbouring issues, and US series with the same title.
These are guesses, so nothing is stored before you save. The imprint pages of the comic can be viewed
there, the search field accepts names and ranges such as `Nightwing (2011) 22-23`, and **Contains no
US issues** removes the label. **Edit metadata → Originals → Add original issues** opens the same window
for comics that already have some; those stay linked.

German series without US originals are not searched: Lustiges Taschenbuch, Fix und Foxi, Mosaik and Yps.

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
  catalog entry without a cover. All others stay unmatched until you assign an issue, and are checked again with a newer catalog.
