export type Node =
  | { type: 'NAME'; name: string }
  ;

export function parse(input: string): Node {
  const s = input.trim();
  if (s === '') throw new SyntaxError('Empty type');

  if (!/^[A-Za-z_$][\w$]*$/.test(s)) throw new SyntaxError(`Invalid type name: ${s}`);
  return { type: 'NAME', name: s };
}
