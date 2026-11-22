// Regular expressions assembled from parts (assumption G5): the pattern of a
// template literal or a concatenation is its cooked text, with a const of the
// same file expanded in place.
const NAME = '[a-z]+';
const DIGIT = '[0-9]';
const PATH = new RegExp(`^${NAME}(\\.${NAME})*$`); // ^[a-z]+(\.[a-z]+)*$  19 chars, 3 operators
const EITHER = new RegExp('^' + NAME + '|x$'); // ^[a-z]+|x$  10 chars, 2 operators
const ONE = RegExp(DIGIT); // [0-9]  5 chars, 0 operators

function dynamic(s: string): RegExp {
  return new RegExp(s); // unknown pattern: counted, 0 chars
}

export function parse(s: string): boolean {
  return PATH.test(s) || EITHER.test(s) || ONE.test(s) || dynamic(s).test(s) || /\d/.test(s);
}
