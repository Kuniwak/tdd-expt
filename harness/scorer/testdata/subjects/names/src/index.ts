// Accepts exactly the identifiers: a correct implementation of stage 1 only.
export function parse(input: string): { name: string } {
  if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(input)) {
    throw new SyntaxError(`unexpected input: ${input}`);
  }
  return { name: input };
}
