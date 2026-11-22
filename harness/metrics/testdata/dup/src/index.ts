export function a(items: { value: number }[]): number {
  let total = 0;
  for (const item of items) {
    if (item.value > 10) {
      total = total + item.value * 2;
    } else {
      total = total - item.value;
    }
  }
  return total;
}
export function b(items: { value: number }[]): number {
  let total = 0;
  for (const item of items) {
    if (item.value > 10) {
      total = total + item.value * 2;
    } else {
      total = total - item.value;
    }
  }
  return total;
}
