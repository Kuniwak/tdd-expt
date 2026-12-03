export const parse = (s: string) => {
  throw new Error(`bad: ${s}`);
};

// a comment line

export const quote = /["']/;

// another comment line
/* a block
   comment */
export const name = `z`;
