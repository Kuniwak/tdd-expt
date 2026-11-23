export type Node =
  | { type: 'NAME'; name: string }
  | { type: 'MEMBER'; owner: Node; name: string }
  | { type: 'UNION'; types: Node[] }
  | { type: 'GENERIC'; subject: Node; objects: Node[] }
  | { type: 'ARRAY'; element: Node }
  | { type: 'RECORD'; entries: { key: string; value: Node | null }[] }
  | { type: 'ALL' }
  | { type: 'NULLABLE'; value: Node }
  | { type: 'NOT_NULLABLE'; value: Node }
  ;

export function parse(input: string): Node {
  const s = input.trim();
  if (s === '') throw new SyntaxError('Empty type');

  if (s.startsWith('?')) return { type: 'NULLABLE', value: parse(s.slice(1)) };
  if (s.startsWith('!')) return { type: 'NOT_NULLABLE', value: parse(s.slice(1)) };

  // union: split on top-level '|'
  let depth = 0;
  let start = 0;
  const parts: string[] = [];
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (c === '(' || c === '<' || c === '{') depth++;
    else if (c === ')' || c === '>' || c === '}') depth--;
    else if (c === '|' && depth === 0) {
      parts.push(s.slice(start, i));
      start = i + 1;
    }
    if (depth < 0) throw new SyntaxError(`Unbalanced brackets: ${s}`);
  }
  if (depth !== 0) throw new SyntaxError(`Unbalanced brackets: ${s}`);
  if (parts.length > 0) {
    parts.push(s.slice(start));
    return { type: 'UNION', types: parts.map((p) => parse(p)) };
  }

  if (s === '*') return { type: 'ALL' };

  if (s.endsWith('[]')) {
    return { type: 'ARRAY', element: parse(s.slice(0, -2)) };
  }

  if (s.endsWith('>')) {
    // find the matching '.<'
    let d = 0;
    let open = -1;
    for (let i = s.length - 1; i >= 0; i--) {
      if (s[i] === '>') d++;
      else if (s[i] === '<') {
        d--;
        if (d === 0) {
          open = i;
          break;
        }
      }
    }
    if (open < 1 || s[open - 1] !== '.') throw new SyntaxError(`Invalid type application: ${s}`);
    const body = s.slice(open + 1, -1);
    const args: string[] = [];
    let ad = 0;
    let from = 0;
    for (let i = 0; i < body.length; i++) {
      const c = body[i];
      if (c === '(' || c === '<' || c === '{') ad++;
      else if (c === ')' || c === '>' || c === '}') ad--;
      else if (c === ',' && ad === 0) {
        args.push(body.slice(from, i));
        from = i + 1;
      }
    }
    args.push(body.slice(from));
    return { type: 'GENERIC', subject: parse(s.slice(0, open - 1)), objects: args.map((a) => parse(a)) };
  }

  if (s.startsWith('{') && s.endsWith('}')) {
    const body = s.slice(1, -1).trim();
    if (body === '') return { type: 'RECORD', entries: [] };
    const items: string[] = [];
    let rd = 0;
    let from = 0;
    for (let i = 0; i < body.length; i++) {
      const c = body[i];
      if (c === '(' || c === '<' || c === '{') rd++;
      else if (c === ')' || c === '>' || c === '}') rd--;
      else if (c === ',' && rd === 0) {
        items.push(body.slice(from, i));
        from = i + 1;
      }
    }
    items.push(body.slice(from));
    const entries = items.map((item) => {
      const colon = item.indexOf(':');
      const key = (colon < 0 ? item : item.slice(0, colon)).trim();
      if (!/^[A-Za-z_$][\w$]*$/.test(key)) throw new SyntaxError(`Invalid record key: ${key}`);
      return { key, value: colon < 0 ? null : parse(item.slice(colon + 1)) };
    });
    return { type: 'RECORD', entries };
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
