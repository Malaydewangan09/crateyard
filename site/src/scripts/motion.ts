const SVG_NS = 'http://www.w3.org/2000/svg';

export const isCalm = matchMedia('(prefers-reduced-motion: reduce)').matches;

export const wait = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms));

/** Returns the element with this id, failing loudly when the markup and the script disagree. */
export function byId<T extends Element = HTMLElement>(id: string): T {
  const node = document.getElementById(id);
  if (!node) throw new Error(`Crateyard site: no element with id "${id}".`);
  return node as unknown as T;
}

export function svg<K extends keyof SVGElementTagNameMap>(tag: K, attrs: Record<string, string | number>): SVGElementTagNameMap[K] {
  const node = document.createElementNS(SVG_NS, tag);
  for (const [key, value] of Object.entries(attrs)) node.setAttribute(key, String(value));
  return node;
}

const easeInOutCubic = (t: number): number => (t < 0.5 ? 4 * t * t * t : 1 - (-2 * t + 2) ** 3 / 2);

/** Animates the numeric fields of obj towards to over ms, calling onFrame after each step. */
export function tween<T extends Record<string, number>>(obj: T, to: Partial<T>, ms: number, onFrame: () => void): Promise<void> {
  const keys = Object.keys(to) as (keyof T)[];
  const from = Object.fromEntries(keys.map((k) => [k, obj[k]])) as Partial<T>;
  const start = performance.now();
  return new Promise((done) => {
    const step = (now: number) => {
      const k = easeInOutCubic(Math.min(1, (now - start) / ms));
      for (const key of keys) obj[key] = (from[key]! + (to[key]! - from[key]!) * k) as T[keyof T];
      onFrame();
      if (k < 1) requestAnimationFrame(step);
      else done();
    };
    requestAnimationFrame(step);
  });
}
