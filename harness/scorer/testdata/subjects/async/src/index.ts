// parse returns a Promise that rejects on "bad"; nobody awaits it.
export async function parse(input: string): Promise<string> {
  if (input === 'bad') {
    throw new Error('bad');
  }
  return input;
}
