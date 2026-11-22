// parse keeps allocating on "grow" until it runs out of memory.
export function parse(input: string): string {
  if (input === 'grow') {
    const kept: string[][] = [];
    for (;;) {
      kept.push(new Array(1 << 16).fill(input + kept.length));
    }
  }
  return input;
}
