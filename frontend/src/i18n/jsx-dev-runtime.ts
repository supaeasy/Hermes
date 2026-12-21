import { jsxDEV as createElement } from "react/jsx-dev-runtime";
import type { ElementType, Key } from "react";
import { localize } from "./jsx-runtime";

export { Fragment } from "./jsx-runtime";

export function jsxDEV(
  type: ElementType,
  props: Record<string, unknown>,
  key: Key | undefined,
  isStatic: boolean,
  source?: Parameters<typeof createElement>[4],
  self?: unknown
) {
  return createElement(type, localize(type, props), key, isStatic, source, self);
}
