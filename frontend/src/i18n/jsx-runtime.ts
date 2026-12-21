/**
 * Replaces the JSX runtime of React (see vite.config.ts) and
 * translates texts when elements are created, so components contain
 * plain English. Add translate="no" to elements that show data.
 */
import { Fragment, jsx as createElement, jsxs as createElements } from "react/jsx-runtime";
import type { ElementType, Key } from "react";
import { currentLanguage, translate } from "./language";

type Props = Record<string, unknown>;

const ATTRIBUTES = ["placeholder", "title", "alt", "aria-label"];

export function localize(type: ElementType, props: Props): Props {
  if (
    currentLanguage() === "en" ||
    (typeof type !== "string" && type !== Fragment) ||
    props.translate === "no"
  ) {
    return props;
  }

  const result = { ...props };
  const { children } = props;

  if (typeof children === "string") {
    result.children = translate(children);
  } else if (Array.isArray(children)) {
    result.children = children.map(child =>
      typeof child === "string" ? translate(child) : child
    );
  }

  for (const name of ATTRIBUTES) {
    const value = props[name];
    if (typeof value === "string") result[name] = translate(value);
  }

  return result;
}

export { Fragment };

export function jsx(type: ElementType, props: Props, key?: Key) {
  return createElement(type, localize(type, props), key);
}

export function jsxs(type: ElementType, props: Props, key?: Key) {
  return createElements(type, localize(type, props), key);
}
