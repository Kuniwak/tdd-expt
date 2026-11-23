// Accepts every input in every mode: wrong on every input to reject.
export function parse(input: string, mode?: string): { input: string; mode?: string } {
  return { input, mode };
}
