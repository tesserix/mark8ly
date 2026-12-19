import type { ComponentType } from "react";
import type { RenderResult } from "@testing-library/react-native";

type TestInstance = RenderResult["container"];

/**
 * RNTL 14 renders host elements only and dropped UNSAFE_root and the
 * UNSAFE_*ByType queries. Several suites assert on our own components' props
 * (SwipeRow's actions, RefreshControl's onRefresh), so this walks React's
 * fiber tree to find composite components again.
 *
 * shortcut: relies on test-renderer's `unstable_fiber`; if a React upgrade
 * breaks it, move these assertions onto host-level testIDs instead.
 */

// React work tags for nodes react-test-renderer used to expose.
const COMPONENT_TAGS = new Set([0, 1, 5, 11, 14, 15]);

interface Fiber {
  tag: number;
  type: unknown;
  elementType: unknown;
  memoizedProps: Record<string, unknown> | null;
  child: Fiber | null;
  sibling: Fiber | null;
  return: Fiber | null;
  stateNode: unknown;
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
type AnyType = ComponentType<any> | string | object;

export interface CompositeNode {
  type: AnyType;
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  props: Record<string, any>;
  /** The component instance, for class components (e.g. jest's ScrollView mock). */
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  instance: any;
  /** Nearest enclosing component, as react-test-renderer's `parent` was. */
  parent: CompositeNode | null;
  /** Nearest component descendants, in render order. */
  children: CompositeNode[];
  findAll(predicate: (node: CompositeNode) => boolean): CompositeNode[];
  findAllByType(type: AnyType): CompositeNode[];
  findByType(type: AnyType): CompositeNode;
}

function rootFiber(container: TestInstance): Fiber | null {
  // A rendered element: search its own subtree.
  const own = container.unstable_fiber as Fiber | null;
  if (own) return own;
  const host = container.queryAll(() => true)[0];
  let fiber = (host?.unstable_fiber ?? null) as Fiber | null;
  while (fiber?.return) fiber = fiber.return;
  // The HostRoot's stateNode is the FiberRoot; `current` is the committed tree.
  const current = (fiber?.stateNode as { current?: Fiber } | undefined)?.current;
  return current ?? fiber;
}

function matches(fiber: Fiber, type: AnyType): boolean {
  return fiber.type === type || fiber.elementType === type;
}

// One node per fiber, so `a.parent === b.parent` and `indexOf` behave like
// react-test-renderer's instances did.
const cache = new WeakMap<Fiber, CompositeNode>();

function componentChildren(fiber: Fiber | null): Fiber[] {
  const out: Fiber[] = [];
  const walk = (f: Fiber | null) => {
    for (let c = f; c; c = c.sibling) {
      if (COMPONENT_TAGS.has(c.tag)) out.push(c);
      else walk(c.child);
    }
  };
  walk(fiber?.child ?? null);
  return out;
}

function wrap(fiber: Fiber | null, isRoot = false): CompositeNode {
  if (fiber && !isRoot) {
    const hit = cache.get(fiber);
    if (hit) return hit;
  }
  const descendants = (): Fiber[] => {
    const out: Fiber[] = [];
    const walk = (f: Fiber | null) => {
      for (let c = f; c; c = c.sibling) {
        if (COMPONENT_TAGS.has(c.tag)) out.push(c);
        walk(c.child);
      }
    };
    if (fiber) {
      if (!isRoot && COMPONENT_TAGS.has(fiber.tag)) out.push(fiber);
      walk(fiber.child);
    }
    return out;
  };
  const node: CompositeNode = {
    type: (fiber?.elementType ?? "") as AnyType,
    props: fiber?.memoizedProps ?? {},
    instance: fiber?.tag === 1 ? fiber.stateNode : null,
    get parent() {
      let p = fiber?.return ?? null;
      while (p && !COMPONENT_TAGS.has(p.tag)) p = p.return;
      return p ? wrap(p) : null;
    },
    get children() {
      return componentChildren(fiber).map((f) => wrap(f));
    },
    findAll: (predicate) => descendants().map((f) => wrap(f)).filter(predicate),
    findAllByType: (type) => descendants().filter((f) => matches(f, type)).map((f) => wrap(f)),
    findByType: (type) => {
      const found = node.findAllByType(type);
      if (found.length !== 1) {
        throw new Error(`Expected 1 element of type ${String((type as { name?: string }).name ?? type)}, found ${found.length}`);
      }
      return found[0];
    },
  };
  if (fiber && !isRoot) cache.set(fiber, node);
  return node;
}

/** The whole rendered tree, composite components included. */
export function composite(container: TestInstance): CompositeNode {
  return wrap(rootFiber(container), !container.unstable_fiber);
}

export const queryAllByType = (container: TestInstance, type: AnyType) => composite(container).findAllByType(type);
export const getAllByType = (container: TestInstance, type: AnyType) => {
  const found = queryAllByType(container, type);
  if (found.length === 0) throw new Error(`No element of type ${String((type as { name?: string }).name ?? type)}`);
  return found;
};
export const getByType = (container: TestInstance, type: AnyType) => composite(container).findByType(type);
export const queryByType = (container: TestInstance, type: AnyType) => {
  const found = queryAllByType(container, type);
  if (found.length > 1) throw new Error(`Found ${found.length} elements of type ${String((type as { name?: string }).name ?? type)}`);
  return found[0] ?? null;
};
