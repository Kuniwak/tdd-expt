"""Extracts the JSDuck type expressions of appendix C from the corpus that
fetch-jsduck.sh fetched (formal-plan.md 1.5 requirement 5).

Usage: python3 -I extract-jsduck.py <directory of fetch-jsduck.sh> > <that directory>/jsduck-types.txt
Output: one type expression per line, wrapped in braces like the fixtures of
jsdoctypeparser, in this order:
  1. the positive examples of the JSDuck type parser spec, that is, the string
     literal of every `parse(<literal>).should == true` line;
  2. the types of the Ext JS sources: every .js file under a src directory of
     packages/, classic/ and modern/, in path order, and in each file every
     `{...}` that follows @param, @return, @returns, @type, @property or @cfg,
     with balanced braces on the same line.
Every occurrence is written; measure.cjs removes the duplicates.
The counts go to stderr.
"""
import os
import re
import subprocess
import sys

dest = sys.argv[1]

SPEC_LINE = re.compile(r'''^\s*parse\(("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')\)\.should == true\s*$''')
SRC_FILE = re.compile(r'^(packages|classic|modern)/(.*/)?src/.*\.js$')
TAG = re.compile(r'@(?:param|returns|return|type|property|cfg)(?![\w-])[ \t]*\{')


def ruby_string(literal):
    """Returns the value of a Ruby string literal that only escapes the
    backslash and its own quote."""
    quote, body = literal[0], literal[1:-1]
    if any(c not in ('\\', quote) for c in re.findall(r'\\(.)', body)):
        raise ValueError(f'unsupported escape in {literal}')
    return re.sub(r'\\(.)', r'\1', body)


def spec_types(path):
    with open(path, encoding='utf-8') as f:
        return [ruby_string(m.group(1)) for m in map(SPEC_LINE.match, f) if m]


def braced(line, start):
    """Returns the text between the brace at start - 1 and its match, or None
    when the line ends first."""
    level = 1
    for i in range(start, len(line)):
        if line[i] == '{':
            level += 1
        elif line[i] == '}':
            level -= 1
            if level == 0:
                return line[start:i]
    return None


def extjs_types(root, counts):
    files = subprocess.run(['git', '-C', root, 'ls-files', '-z'], check=True, capture_output=True).stdout.decode().split('\0')
    files = sorted(f for f in files if SRC_FILE.match(f))
    counts['extjs files'] = len(files)
    types = []
    for name in files:
        with open(os.path.join(root, name), encoding='utf-8') as f:
            for line in f:
                for m in TAG.finditer(line):
                    t = braced(line, m.end())
                    if t is None:
                        counts['extjs unterminated'] += 1
                    elif t.strip() == '':
                        counts['extjs empty'] += 1
                    else:
                        types.append(t.strip())
    return types


counts = {'extjs unterminated': 0, 'extjs empty': 0}
spec = spec_types(os.path.join(dest, 'type_parser_spec.rb'))
extjs = extjs_types(os.path.join(dest, 'extjs'), counts)
counts['spec'] = len(spec)
counts['extjs'] = len(extjs)
counts['extjs unique'] = len(set(extjs))
for t in spec + extjs:
    if '\n' in t or '\r' in t:
        raise ValueError(f'type with a line break: {t!r}')
    sys.stdout.write('{' + t + '}\n')
for k, v in counts.items():
    print(f'{k}\t{v}', file=sys.stderr)
