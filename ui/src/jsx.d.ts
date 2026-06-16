// SpecifyJS ships no JSX namespace, so we provide a permissive global one for
// host (intrinsic) elements and component return types. Component prop typing
// still comes from each component's own interface; IntrinsicAttributes adds the
// universal `key` so it's accepted on every element.
import type { SpecNode } from "@asymmetric-effort/specifyjs";

declare global {
  namespace JSX {
    // Components return SpecNode (which may be a string/array/undefined), so the
    // element type must accept it rather than only SpecElement.
    type Element = SpecNode;
    interface ElementClass {
      render(): SpecNode;
    }
    interface ElementChildrenAttribute {
      children: unknown;
    }
    interface IntrinsicAttributes {
      key?: string | number | null;
    }
    interface IntrinsicClassAttributes {
      key?: string | number | null;
    }
    // Host elements accept any attribute (event handlers, style objects, etc.).
    interface IntrinsicElements {
      [tag: string]: Record<string, unknown> & {
        key?: string | number | null;
        children?: unknown;
      };
    }
  }
}

// Vite resolves CSS imports at build time; tsc only needs the module to exist.
declare module "*.css";

export {};
