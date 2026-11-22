export type Node =
  | { type: 'NAME'; name: string }
  | { type: 'MEMBER'; owner: Node; name: string }
  | { type: 'UNION'; types: Node[] }
  ;

const NAME_PATH_RE = /^\s*([A-Za-z_$][\w$]*(?:\s*\.\s*[A-Za-z_$][\w$]*)*)\s*$/;
const GROUP_RE = /\(([^()]*)\)/;
const SLOT_RE = /^\s*\u0000(\d+)\u0000\s*$/;

export function parse(input: string): Node {
  const nodes: Node[] = [];
  let text = input;
  let m: RegExpExecArray | null;
  while ((m = GROUP_RE.exec(text)) !== null) {
    nodes.push(parseFlat(m[1], nodes));
    text = text.slice(0, m.index) + `\u0000${nodes.length - 1}\u0000` + text.slice(m.index + m[0].length);
  }
  if (/[()]/.test(text)) throw new SyntaxError(`Unbalanced parentheses: ${input}`);
  return parseFlat(text, nodes);
}

function parseFlat(text: string, nodes: Node[]): Node {
  const types = text.split('|').map((part) => parseOperand(part, nodes));
  return types.length === 1 ? types[0] : { type: 'UNION', types };
}

function parseOperand(text: string, nodes: Node[]): Node {
  const slot = SLOT_RE.exec(text);
  if (slot) return nodes[Number(slot[1])];
  return parseNamePath(text);
}

function parseNamePath(text: string): Node {
  const m = NAME_PATH_RE.exec(text);
  if (!m) throw new SyntaxError(`Invalid type: ${text}`);
  const [first, ...rest] = m[1].split(/\s*\.\s*/);
  return rest.reduce<Node>((owner, name) => ({ type: 'MEMBER', owner, name }), { type: 'NAME', name: first });
}
