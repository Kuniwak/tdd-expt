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

interface Token {
  kind: string;
  text: string;
  pos: number;
}

const PUNCTUATORS = ['.<', '[]', '.', '|', '(', ')', '>', ',', '{', '}', ':', '*', '?', '!'];

function tokenize(input: string): Token[] {
  const tokens: Token[] = [];
  let pos = 0;
  while (pos < input.length) {
    const ch = input[pos];
    if (/\s/.test(ch)) {
      pos++;
      continue;
    }
    if (/[A-Za-z_$]/.test(ch)) {
      const start = pos;
      while (pos < input.length && /[\w$]/.test(input[pos])) pos++;
      tokens.push({ kind: 'name', text: input.slice(start, pos), pos: start });
      continue;
    }
    const punct = PUNCTUATORS.find((p) => input.startsWith(p, pos));
    if (punct !== undefined) {
      tokens.push({ kind: punct, text: punct, pos });
      pos += punct.length;
      continue;
    }
    throw new SyntaxError(`Unexpected character '${ch}' at ${pos}`);
  }
  tokens.push({ kind: 'eof', text: '', pos });
  return tokens;
}

class Parser {
  private index = 0;

  constructor(private readonly tokens: Token[]) {}

  private peek(): Token {
    return this.tokens[this.index];
  }

  private at(kind: string): boolean {
    return this.peek().kind === kind;
  }

  private expect(kind: string): Token {
    const token = this.tokens[this.index++];
    if (token.kind !== kind) {
      throw new SyntaxError(`Expected '${kind}' but found '${token.text || 'end of input'}' at ${token.pos}`);
    }
    return token;
  }

  parseTop(): Node {
    const node = this.parseType();
    this.expect('eof');
    return node;
  }

  private parseType(): Node {
    return this.parseUnion();
  }

  private parseUnion(): Node {
    const types = [this.parsePrefix()];
    while (this.at('|')) {
      this.expect('|');
      types.push(this.parsePrefix());
    }
    return types.length === 1 ? types[0] : { type: 'UNION', types };
  }

  private parsePrefix(): Node {
    if (this.at('?')) {
      this.expect('?');
      return { type: 'NULLABLE', value: this.parsePrefix() };
    }
    if (this.at('!')) {
      this.expect('!');
      return { type: 'NOT_NULLABLE', value: this.parsePrefix() };
    }
    return this.parsePostfix();
  }

  private parsePostfix(): Node {
    let node = this.parsePrimary();
    for (;;) {
      if (this.at('.<')) {
        node = this.parseTypeApplication(node);
      } else if (this.at('[]')) {
        this.expect('[]');
        node = { type: 'ARRAY', element: node };
      } else {
        return node;
      }
    }
  }

  private parseTypeApplication(subject: Node): Node {
    this.expect('.<');
    const objects = [this.parseType()];
    while (this.at(',')) {
      this.expect(',');
      objects.push(this.parseType());
    }
    this.expect('>');
    return { type: 'GENERIC', subject, objects };
  }

  private parsePrimary(): Node {
    if (this.at('(')) return this.parseGroup();
    if (this.at('{')) return this.parseRecord();
    if (this.at('*')) return this.parseAll();
    return this.parseNamePath();
  }

  private parseGroup(): Node {
    this.expect('(');
    const node = this.parseType();
    this.expect(')');
    return node;
  }

  private parseRecord(): Node {
    this.expect('{');
    const entries: RecordEntry[] = [];
    if (!this.at('}')) {
      entries.push(this.parseRecordEntry());
      while (this.at(',')) {
        this.expect(',');
        entries.push(this.parseRecordEntry());
      }
    }
    this.expect('}');
    return { type: 'RECORD', entries };
  }

  private parseRecordEntry(): RecordEntry {
    const key = this.expect('name').text;
    if (!this.at(':')) return { key, value: null };
    this.expect(':');
    return { key, value: this.parseType() };
  }

  private parseAll(): Node {
    this.expect('*');
    return { type: 'ALL' };
  }

  private parseNamePath(): Node {
    let node = this.parseName();
    while (this.at('.')) {
      this.expect('.');
      node = { type: 'MEMBER', owner: node, name: this.expect('name').text };
    }
    return node;
  }

  private parseName(): Node {
    return { type: 'NAME', name: this.expect('name').text };
  }
}

export function parse(input: string): Node {
  return new Parser(tokenize(input)).parseTop();
}
