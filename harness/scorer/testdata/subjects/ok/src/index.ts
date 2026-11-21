import { isBad } from './util';
import { tag } from './tag.js';
export { describe } from './describe.ts';

export function parse(input: string, mode?: string): { input: string; mode?: string } {
  console.log('noise on stdout must not break the protocol');
  if (isBad(input)) {
    throw new SyntaxError(`bad input: ${input}`);
  }
  return { input: tag(input), mode };
}
