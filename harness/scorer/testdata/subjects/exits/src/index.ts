export function parse(input: string): string {
  if (input === 'exit') {
    process.exit(3);
  }
  return input;
}
