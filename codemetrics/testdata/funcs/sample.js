// A brace in a comment { does not count.
function plain(a, b) {
  const s = "}{ if (x) {";
  if (a && b || s) {
    return a ? 1 : 2;
  }
  return [1, 2].map((x) => {
    if (x) { return x; }
    return 0;
  });
}

const arrow = async (xs) => {
  for (const x of xs) {
    /* } */
  }
};

class Cart {
  constructor(items) {
    this.items = items;
  }

  total() {
    let n = 0;
    while (n < 3) { n++; }
    switch (n) {
      case 1:
      case 2:
        break;
      default:
    }
    return `${n}}`;
  }
}

const noop = function () {};
