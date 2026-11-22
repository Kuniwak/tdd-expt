// parse keeps adding keys to a Map on "grow" until the heap runs out, which
// ends the whole process rather than raising an error in the thread.
export function parse(input: string): string {
  if (input === 'grow') {
    const seen = new Map<string, number>();
    for (let i = 0; ; i++) {
      seen.set(input + i, i);
    }
  }
  return input;
}
