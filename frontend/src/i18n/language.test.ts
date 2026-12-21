import ts from "typescript";
import { afterEach, describe, expect, it } from "vitest";
import { german, germanPatterns } from "./german";
import { localize } from "./jsx-runtime";
import { setLanguage, translate } from "./language";

const ATTRIBUTES = new Set(["placeholder", "title", "alt", "aria-label", "label"]);

/** Lists the texts an expression such as busy ? "A" : "B" can have. */
function literals(node: ts.Expression): string[] {
  if (ts.isStringLiteral(node)) return [node.text];
  if (ts.isParenthesizedExpression(node)) return literals(node.expression);
  if (ts.isConditionalExpression(node)) return [...literals(node.whenTrue), ...literals(node.whenFalse)];
  if (ts.isBinaryExpression(node) && ["&&", "||", "??"].includes(node.operatorToken.getText())) {
    return [...literals(node.left), ...literals(node.right)];
  }
  return [];
}

/** Collects the fixed texts of all components, as React receives them. */
function componentTexts(): Map<string, string> {
  const texts = new Map<string, string>();
  const sources = import.meta.glob<string>("../**/*.tsx", {
    query: "?raw", import: "default", eager: true,
  });

  for (const [name, source] of Object.entries(sources)) {
    const output = ts.transpileModule(source, {
      compilerOptions: { jsx: ts.JsxEmit.ReactJSX, target: ts.ScriptTarget.ES2022 },
    }).outputText;
    const file = ts.createSourceFile(name, output, ts.ScriptTarget.ES2022, true);

    const visit = (node: ts.Node) => {
      if (
        ts.isPropertyAssignment(node) &&
        ts.isObjectLiteralExpression(node.parent) &&
        ts.isCallExpression(node.parent.parent) &&
        /^_jsxs?$/.test(node.parent.parent.expression.getText())
      ) {
        const property = node.name.getText().replaceAll('"', "");
        const values = property === "children"
          ? ts.isArrayLiteralExpression(node.initializer) ? [...node.initializer.elements] : [node.initializer]
          : ATTRIBUTES.has(property) ? [node.initializer] : [];
        const hidden = node.parent.properties.some(item => item.getText() === 'translate: "no"');

        for (const text of values.flatMap(literals)) {
          if (!hidden && /[a-z]{2}/i.test(text)) texts.set(text, name);
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(file);
  }

  return texts;
}

afterEach(() => setLanguage("en"));

describe("German interface", () => {
  it("translates every fixed text of the components", () => {
    const texts = componentTexts();
    expect(texts.size).toBeGreaterThan(600);

    const missing = [...texts].filter(([text]) =>
      !Object.hasOwn(german, text) &&
      !Object.hasOwn(german, text.trim()) &&
      !germanPatterns.some(([pattern]) => pattern.test(text.trim()))
    );

    expect(missing).toEqual([]);
  });

  it("keeps spaces, fills patterns and leaves unknown texts alone", () => {
    expect(translate(" books")).toBe(" books");
    setLanguage("de");
    expect(translate(" books")).toBe(" Comics");
    expect(translate("books")).toBe("Bücher");
    expect(translate(" | 30% read")).toBe(" | 30 % gelesen");
    expect(translate("Next required position 5: Matched locally")).toBe("Nächstes Heft, Position 5: Vorhanden");
    expect(translate("Installed by hand. Available: 2026-12-20")).toBe("Von Hand installiert. Verfügbar: 2026-12-20");
    expect(translate("Error: Request failed: 503")).toBe("Die Anfrage ist fehlgeschlagen (503)");
    expect(translate("Justice League #15")).toBe("Justice League #15");
    expect(translate("constructor")).toBe("constructor");
  });

  it("translates elements but not data", () => {
    setLanguage("de");
    expect(localize("button", { title: "Close", children: ["Page ", 3] }))
      .toEqual({ title: "Schließen", children: ["Seite ", 3] });
    expect(localize("h3", { translate: "no", children: "Home" }).children).toBe("Home");
  });
});
