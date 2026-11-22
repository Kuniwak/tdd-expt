// parse answers, then throws or exits from a timer.
export function parse(input: string): string {
  if (input === 'throw') {
    setTimeout(() => { throw new Error('late'); }, 10);
  }
  if (input === 'exit') {
    setTimeout(() => process.exit(3), 10);
  }
  return input;
}
