import { formatName } from "./name.js";

export function greet(name) {
  const label = formatName(name);
  if (label.length === 0) {
    return "hello world";
  }
  return `hello ${label}`;
}

class Runner {
  run() {
    return greet("covutil");
  }
}

new Runner().run();
