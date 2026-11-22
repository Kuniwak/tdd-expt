export type Node =
  | { type: 'NAME'; name: string }
  | { type: 'MEMBER'; owner: Node; name: string }
  | { type: 'UNION'; types: Node[] }
  ;

export function parse(input: string): Node {
  const s = input.trim();
  if (s === '') throw new SyntaxError('Empty type');

  // union: split on top-level '|'
  if (s.includes('|')) {
    return { type: 'UNION', types: s.split('|').map((p) => parse(p)) };
  }

  if (s.includes('.')) {
    const dot = s.lastIndexOf('.');
    const name = s.slice(dot + 1).trim();
    if (!/^[A-Za-z_$][\w$]*$/.test(name)) throw new SyntaxError(`Invalid member name: ${name}`);
    return { type: 'MEMBER', owner: parse(s.slice(0, dot)), name };
  }

  if (!/^[A-Za-z_$][\w$]*$/.test(s)) throw new SyntaxError(`Invalid type name: ${s}`);
  return { type: 'NAME', name: s };
}
