export type Node =
  | { type: 'NAME'; name: string }
  ;

const NAME_RE = /^\s*([A-Za-z_$][\w$]*)\s*$/;

export function parse(input: string): Node {
  const m = NAME_RE.exec(input);
  if (!m) throw new SyntaxError(`Invalid type: ${input}`);
  return { type: 'NAME', name: m[1] };
}

