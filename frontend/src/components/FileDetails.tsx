import { formatSize, type Book } from "../lib/api";
import { currentLanguage } from "../i18n/language";

/** Shows the exact file name, folder and size of a comic. */
export default function FileDetails({ book }: { book: Book }) {
  const slash = book.relativePath.lastIndexOf("/") + 1;
  const bytes = book.size.toLocaleString(currentLanguage());

  return (
    <dl className="file-details">
      <dt>File name</dt>
      <dd translate="no">{book.relativePath.slice(slash)}</dd>

      {slash > 0 && (
        <>
          <dt>Folder</dt>
          <dd translate="no">{book.relativePath.slice(0, slash - 1)}</dd>
        </>
      )}

      <dt>File size</dt>
      <dd>{formatSize(book.size)} ({bytes} bytes)</dd>

      {book.pageCount > 0 && (
        <>
          <dt>Pages</dt>
          <dd>{book.pageCount}</dd>
        </>
      )}
    </dl>
  );
}
