
import { useState } from "react";
import { currentLanguage, saveLanguage, type Language } from "../i18n/language";
import { flushPreferences } from "../lib/authSession";
import {
  THEMES,
  DEFAULT_THEME,
  type ThemeId,
  type ThemeDefinition,
} from "../lib/themes";

/**
 * Properties for the application appearance settings.
 */
type Props = {
  theme: ThemeId;
  onThemeChange: (theme: ThemeId) => void;
};

/**
 * Properties for an individual theme preview.
 */
type PreviewProps = {
  theme: ThemeDefinition;
};

/**
 * Renders a lightweight preview of a theme's application palette.
 *
 * Uses CSS and theme colors without loading external images.
 *
 * @param props - Theme metadata and preview colors.
 */
function ThemePreview({ theme }: PreviewProps) {
  return (
    <div
      className={
        theme.id === "comic-paper"
          ? "theme-preview theme-preview-paper"
          : "theme-preview"
      }
      style={{
        backgroundColor: theme.background,
        color: theme.text,
      }}
      aria-hidden="true"
    >
      <div
        className="theme-preview-sidebar"
        style={{ backgroundColor: theme.surface }}
      >
        <strong style={{ color: theme.accent }}>
          HERMES
        </strong>

        <span />
        <span />
        <span />

        <div
          className="theme-preview-selection"
          style={{ backgroundColor: theme.accent }}
        />
      </div>

      <div className="theme-preview-main">
        <div className="theme-preview-title" />

        <div
          className="theme-preview-search"
          style={{ backgroundColor: theme.surface }}
        />

        <div className="theme-preview-books">
          {[0, 1, 2].map(index => (
            <div
              key={index}
              className="theme-preview-book"
            >
              <div
                className="theme-preview-cover"
                style={{
                  backgroundColor: theme.accent,
                  opacity: 0.4 + index * 0.2,
                }}
              />

              <span />
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

/** Changes the language of the interface and reloads Hermes. */
function LanguageSetting() {
  const [error, setError] = useState("");

  async function change(language: Language) {
    saveLanguage(language);

    try {
      await flushPreferences();
      window.location.reload();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }

  return (
    <section className="settings-section" aria-labelledby="language-heading">
      <div className="settings-section-heading">
        <div>
          <h2 id="language-heading">Interface language</h2>
          <p>
            Hermes reloads to change the language.
            It applies to your account on all devices.
          </p>
        </div>

        <div className="format-filters" translate="no">
          {([["de", "Deutsch"], ["en", "English"]] as const).map(([id, name]) => (
            <button
              key={id}
              type="button"
              lang={id}
              translate="no"
              className={currentLanguage() === id ? "filter-active" : ""}
              aria-pressed={currentLanguage() === id}
              onClick={() => void change(id)}
            >
              {name}
            </button>
          ))}
        </div>
      </div>

      {error && <p role="alert">{error}</p>}
    </section>
  );
}

/**
 * Displays available application themes and allows instant
 * appearance changes through a controlled selection callback.
 *
 * @param props - Current theme and theme selection callback.
 */
export default function AppearanceSettings({
  theme,
  onThemeChange,
}: Props) {
  return (
    <>
    <LanguageSetting />
    <section
      className="settings-section"
      aria-labelledby="appearance-heading"
    >
      <div className="settings-section-heading">
        <div>
          <h2 id="appearance-heading">
            Application theme
          </h2>

          <p>
            Personalize the appearance of Hermes.
            Changes apply immediately.
          </p>
        </div>

        <button
          type="button"
          disabled={theme === DEFAULT_THEME}
          onClick={() => onThemeChange(DEFAULT_THEME)}
        >
          Restore default
        </button>
      </div>

      <div
        className="theme-grid"
        role="group"
        aria-label="Application themes"
      >
        {THEMES.map(item => {
          const selected = theme === item.id;

          return (
            <button
              key={item.id}
              type="button"
              className={
                selected
                  ? "theme-card theme-card-active"
                  : "theme-card"
              }
              aria-pressed={selected}
              onClick={() => onThemeChange(item.id)}
            >
              <ThemePreview theme={item} />

              <div className="theme-card-heading">
                <strong>{item.name}</strong>

                {selected && (
                  <span className="theme-selected-label">
                    Selected
                  </span>
                )}
              </div>

              <p>{item.description}</p>
            </button>
          );
        })}
      </div>

      <p className="appearance-note">
        Application themes do not modify comic artwork
        or the immersive reader background.
      </p>
    </section>
    </>
  );
}
