import { useState } from "react";
import { flushPreferences } from "../lib/authSession";
import { loadSearchPage, saveSearchPage, validSearchPage } from "../lib/missing";

const EXAMPLE = "https://www.example.com/search?q={q}";

/** The website that "Search" opens for a missing comic. */
export default function SearchPageSetting({ onSaved }: { onSaved?: (address: string) => void }) {
  const [address, setAddress] = useState(loadSearchPage);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);

  async function save() {
    const next = address.trim();
    setSaved(false);

    if (next && !validSearchPage(next)) {
      setError("Enter an address that starts with https:// and contains {q}.");
      return;
    }

    setError("");
    saveSearchPage(next);

    try {
      await flushPreferences();
      setSaved(true);
      onSaved?.(next);
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }

  return (
    <section className="settings-section search-page" aria-labelledby="search-page-heading">
      <div className="settings-section-heading">
        <div>
          <h2 id="search-page-heading">Search page for missing issues</h2>
          <p>
            Search for a comic on a website of your choice, copy the address of the result page
            and put {"{q}"} in place of the search term.
          </p>
        </div>
      </div>

      <form
        className="search-page-form"
        onSubmit={event => {
          event.preventDefault();
          void save();
        }}
      >
        <input
          className="search-input"
          type="text"
          inputMode="url"
          autoCapitalize="none"
          autoCorrect="off"
          spellCheck={false}
          aria-labelledby="search-page-heading"
          aria-describedby="search-page-message"
          placeholder={EXAMPLE}
          value={address}
          onChange={event => {
            setAddress(event.target.value);
            setSaved(false);
            setError("");
          }}
        />
        <button type="submit" className="browse-library">Save</button>
      </form>

      <p id="search-page-message" role="status">{error || (saved ? "Saved" : "")}</p>
    </section>
  );
}
