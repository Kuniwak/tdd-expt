// Decision points of ESLint's complexity rule (classic variant), counted by
// hand per function (assumptions-goal2.md G4 as DR-108 revised it).

// 1 + three optional chains (?.b, ?.(), ?.[0]); the plain .c after ?.b adds none.
export function chains(a: any): unknown {
  return [a?.b.c, a.f?.(), a.xs?.[0]];
}

// 1 + two parameter defaults.
export function defaults(x = 1, { y } = { y: 2 }): number {
  return x + y;
}

// 1 + two defaults in a destructuring declaration + one in a destructuring
// assignment (array) + one shorthand default in a destructuring assignment.
export function destructure(o: { p?: number; q?: number }, xs: number[]): number {
  const { p = 1, q: r = 2 } = o;
  let s: number, t: number;
  [s = 3] = xs;
  ({ t = 4 } = o as any);
  return p + r + s + t;
}

// 1 + if + ?: + && + || + ?? + ??= + two non-default cases (classic counts
// each case) + catch + for + for-of + while + do.
export function classic(n: number, m?: number): number {
  let k = 0;
  if (n > 0 && n < 10 || n === 20) k = n > 5 ? 1 : 2;
  m ??= 0;
  const z = m ?? 1;
  switch (n) {
    case 1: k++; break;
    case 2: k--; break;
    default: break;
  }
  try { k += z; } catch { k = 0; }
  for (let i = 0; i < 2; i++) k++;
  for (const c of 'ab') k += c.length;
  while (k > 100) k--;
  do { k++; } while (k < 0);
  return k;
}

// Object literal values are not defaults: 1.
export function plain(): { a: number } {
  const o = { a: 1 };
  const v = [o.a = 2];
  return { a: v[0] };
}
