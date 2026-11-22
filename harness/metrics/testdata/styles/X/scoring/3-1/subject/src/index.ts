export type Node =
  | { type: 'NAME'; name: string }
  | { type: 'MEMBER'; owner: Node; name: string }
  | { type: 'UNION'; types: Node[] }
  ;

const NAME_PATH_RE = /^\s*([A-Za-z_$][\w$]*(?:\s*\.\s*[A-Za-z_$][\w$]*)*)\s*$/;

export function parse(input: string): Node {
  const types = input.split('|').map(parseNamePath);
  return types.length === 1 ? types[0] : { type: 'UNION', types };
}

function parseNamePath(text: string): Node {
  const m = NAME_PATH_RE.exec(text);
  if (!m) throw new SyntaxError(`Invalid type: ${text}`);
  const [first, ...rest] = m[1].split(/\s*\.\s*/);
  return rest.reduce<Node>((owner, name) => ({ type: 'MEMBER', owner, name }), { type: 'NAME', name: first });
}
