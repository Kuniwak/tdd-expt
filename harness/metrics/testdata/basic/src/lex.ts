const ident = /^[A-Za-z_$][\w$]*|\?/;
export function lex(input: any): string[] {
  const out: string[] = [];
  for (let i = 0; i < input.length; i++) {
    switch (input[i]) {
      case ' ': break;
      case '|': out.push('|'); break;
      default: out.push(input[i] ?? '');
    }
  }
  // @ts-ignore
  const re = new RegExp('a+b?');
  return out;
}
