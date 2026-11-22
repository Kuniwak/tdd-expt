// parse returns the heap limit of the process it runs in, in megabytes.
import v8 from 'node:v8';

export function parse(_input: string): number {
  return Math.round(v8.getHeapStatistics().heap_size_limit / (1 << 20));
}
