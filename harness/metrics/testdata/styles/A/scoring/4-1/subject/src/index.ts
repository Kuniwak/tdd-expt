export type Node =
  | { type: 'NAME'; name: string }
  | { type: 'MEMBER'; owner: Node; name: string }
  | { type: 'UNION'; types: Node[] }
  ;

export function parse(input: string): Node {
  const s = input.trim();
  if (s === '') throw new SyntaxError('Empty type');

  // union: split on top-level '|'
  let depth = 0;
  let start = 0;
  const parts: string[] = [];
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (c === '(') depth++;
    else if (c === ')') depth--;
    else if (c === '|' && depth === 0) {
      parts.push(s.slice(start, i));
      start = i + 1;
    }
    if (depth < 0) throw new SyntaxError(`Unbalanced parentheses: ${s}`);
  }
  if (depth !== 0) throw new SyntaxError(`Unbalanced parentheses: ${s}`);
  if (parts.length > 0) {
    parts.push(s.slice(start));
    return { type: 'UNION', types: parts.map((p) => parse(p)) };
  }

  if (s.startsWith('(') && s.endsWith(')')) {
    return parse(s.slice(1, -1));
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
