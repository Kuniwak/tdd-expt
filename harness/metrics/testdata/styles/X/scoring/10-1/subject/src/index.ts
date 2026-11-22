export type Node =
  | { type: 'NAME'; name: string }
  | { type: 'MEMBER'; owner: Node; name: string }
  | { type: 'UNION'; types: Node[] }
  | { type: 'GENERIC'; subject: Node; objects: Node[] }
  | { type: 'ARRAY'; element: Node }
  | { type: 'RECORD'; entries: RecordEntry[] }
  | { type: 'ALL' }
  | { type: 'NULLABLE'; value: Node }
  | { type: 'NOT_NULLABLE'; value: Node }
  ;

export interface RecordEntry { key: string; value: Node | null }

const NAME = '[A-Za-z_$][\\w$]*';
const NAME_PATH = `${NAME}(?:\\s*\\.\\s*${NAME})*`;
const BRACKET_RE = /(\.<|\(|\{)([^(){}<>]*)([)}>])/;
const CLOSERS: Record<string, string> = { '(': ')', '.<': '>', '{': '}' };
const OPERAND_RE = new RegExp(`^\\s*([?!\\s]*)\\s*(?:(${NAME_PATH})|\\u0000(\\d+)\\u0000|(\\*))((?:\\s*\\u0001\\d+\\u0001|\\s*\\[\\])*)\\s*$`);
const POSTFIX_RE = /\u0001(\d+)\u0001|\[\]/g;
const ENTRY_RE = new RegExp(`^\\s*(${NAME})\\s*(?::([\\s\\S]*))?$`);

export function parse(input: string): Node {
  const nodes: Node[] = [];
  const lists: Node[][] = [];
  let text = input;
  let m: RegExpExecArray | null;
  while ((m = BRACKET_RE.exec(text)) !== null) {
    if (CLOSERS[m[1]] !== m[3]) throw new SyntaxError(`Mismatched '${m[1]}' and '${m[3]}': ${input}`);
    let mark: string;
    if (m[1] === '(') {
      nodes.push(parseFlat(m[2], nodes, lists));
      mark = `\u0000${nodes.length - 1}\u0000`;
    } else if (m[1] === '{') {
      nodes.push(parseRecord(m[2], nodes, lists));
      mark = `\u0000${nodes.length - 1}\u0000`;
    } else {
      lists.push(m[2].split(',').map((arg) => parseFlat(arg, nodes, lists)));
      mark = `\u0001${lists.length - 1}\u0001`;
    }
    text = text.slice(0, m.index) + mark + text.slice(m.index + m[0].length);
  }
  if (/[(){}<>]/.test(text)) throw new SyntaxError(`Unbalanced brackets: ${input}`);
  return parseFlat(text, nodes, lists);
}

function parseFlat(text: string, nodes: Node[], lists: Node[][]): Node {
  const types = text.split('|').map((part) => parseOperand(part, nodes, lists));
  return types.length === 1 ? types[0] : { type: 'UNION', types };
}

function parseRecord(body: string, nodes: Node[], lists: Node[][]): Node {
  if (/^\s*$/.test(body)) return { type: 'RECORD', entries: [] };
  const entries = body.split(',').map((entry) => {
    const m = ENTRY_RE.exec(entry);
    if (!m) throw new SyntaxError(`Invalid record entry: ${entry}`);
    return { key: m[1], value: m[2] === undefined ? null : parseFlat(m[2], nodes, lists) };
  });
  return { type: 'RECORD', entries };
}

function parseOperand(text: string, nodes: Node[], lists: Node[][]): Node {
  const m = OPERAND_RE.exec(text);
  if (!m) throw new SyntaxError(`Invalid type: ${text}`);
  let node: Node = m[2] !== undefined ? parseNamePath(m[2]) : m[3] !== undefined ? nodes[Number(m[3])] : { type: 'ALL' };
  for (const p of m[5].matchAll(POSTFIX_RE)) {
    node = p[1] !== undefined ? { type: 'GENERIC', subject: node, objects: lists[Number(p[1])] } : { type: 'ARRAY', element: node };
  }
  for (const op of m[1].replace(/\s+/g, '').split('').reverse()) {
    node = op === '?' ? { type: 'NULLABLE', value: node } : { type: 'NOT_NULLABLE', value: node };
  }
  return node;
}

function parseNamePath(text: string): Node {
  const [first, ...rest] = text.trim().split(/\s*\.\s*/);
  return rest.reduce<Node>((owner, name) => ({ type: 'MEMBER', owner, name }), { type: 'NAME', name: first });
}
